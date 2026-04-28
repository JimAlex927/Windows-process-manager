package process

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"wpm/internal/config"
	"wpm/internal/model"
)

type managed struct {
	cmd        *exec.Cmd
	logFile    *os.File
	done       chan struct{}
	intentStop bool // true when killed intentionally by Stop/Restart
}

type Manager struct {
	mu       sync.RWMutex
	procs    map[string]*model.ProcessInfo
	running  map[string]*managed
	onChange func([]*model.ProcessInfo)
}

func New(onChange func([]*model.ProcessInfo)) *Manager {
	return &Manager{
		procs:    make(map[string]*model.ProcessInfo),
		running:  make(map[string]*managed),
		onChange: onChange,
	}
}

func (m *Manager) LoadState(processes []*model.ProcessInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range processes {
		if p.Status == model.StatusRunning {
			p.Status = model.StatusStopped
		}
		m.procs[p.Name] = p
	}
}

func (m *Manager) Start(req model.StartRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if mp, ok := m.running[req.Name]; ok {
		select {
		case <-mp.done:
		default:
			return fmt.Errorf("process %q is already running", req.Name)
		}
	}

	logFile, err := openLogFile(req.Name)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}

	resolvedCmd, resolvedArgs := resolveCommand(req.Command, req.Args, req.Cwd)
	cmd := exec.Command(resolvedCmd, resolvedArgs...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if req.Cwd != "" {
		cmd.Dir = req.Cwd
	}
	if len(req.Env) > 0 {
		env := os.Environ()
		for k, v := range req.Env {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
	}
	cmd.SysProcAttr = newSysProcAttr()

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return fmt.Errorf("start process: %w", err)
	}

	now := time.Now()
	info := &model.ProcessInfo{
		Name:      req.Name,
		Command:   req.Command,
		Args:      req.Args,
		Cwd:       req.Cwd,
		Env:       req.Env,
		Status:    model.StatusRunning,
		PID:       cmd.Process.Pid,
		StartTime: &now,
		LogFile:   filepath.Join(config.LogsDir(), req.Name+".log"),
	}
	m.procs[req.Name] = info

	mp := &managed{cmd: cmd, logFile: logFile, done: make(chan struct{})}
	m.running[req.Name] = mp

	go m.monitor(req.Name, mp)

	m.notifyChange()
	return nil
}

func (m *Manager) monitor(name string, mp *managed) {
	err := mp.cmd.Wait()
	mp.logFile.Close()
	close(mp.done)

	m.mu.Lock()
	defer m.mu.Unlock()

	intentional := mp.intentStop
	delete(m.running, name)

	if p, ok := m.procs[name]; ok {
		now := time.Now()
		p.StopTime = &now
		p.PID = 0
		if err != nil && !intentional {
			p.Status = model.StatusError
			code := -1
			if exitErr, ok := err.(*exec.ExitError); ok {
				code = exitErr.ExitCode()
			}
			p.ExitCode = &code
		} else {
			p.Status = model.StatusStopped
			code := 0
			if exitErr, ok := err.(*exec.ExitError); ok {
				code = exitErr.ExitCode()
			}
			p.ExitCode = &code
		}
	}

	m.notifyChange()
}

func (m *Manager) Stop(name string) error {
	m.mu.Lock()
	mp, ok := m.running[name]
	if ok {
		mp.intentStop = true
	}
	m.mu.Unlock()

	if !ok {
		return fmt.Errorf("process %q is not running", name)
	}

	if err := killTree(mp.cmd); err != nil {
		return fmt.Errorf("kill process: %w", err)
	}
	return nil
}

func (m *Manager) StopAndWait(name string, timeout time.Duration) error {
	m.mu.Lock()
	mp, ok := m.running[name]
	if ok {
		mp.intentStop = true
	}
	m.mu.Unlock()

	if !ok {
		return nil
	}

	_ = killTree(mp.cmd)

	select {
	case <-mp.done:
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("timed out waiting for %q to stop", name)
	}
}

func (m *Manager) StopAll(timeout time.Duration) error {
	m.mu.RLock()
	names := make([]string, 0, len(m.running))
	for name := range m.running {
		names = append(names, name)
	}
	m.mu.RUnlock()

	var errs []string
	for _, name := range names {
		if err := m.StopAndWait(name, timeout); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func (m *Manager) Restart(name string) error {
	m.mu.RLock()
	p, ok := m.procs[name]
	if !ok {
		m.mu.RUnlock()
		return fmt.Errorf("process %q not found", name)
	}
	req := model.StartRequest{
		Name:    p.Name,
		Command: p.Command,
		Args:    p.Args,
		Cwd:     p.Cwd,
		Env:     p.Env,
	}
	m.mu.RUnlock()

	if err := m.StopAndWait(name, 5*time.Second); err != nil {
		return fmt.Errorf("stop before restart: %w", err)
	}

	return m.Start(req)
}

func (m *Manager) Remove(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.running[name]; ok {
		return fmt.Errorf("process %q is still running, stop it first", name)
	}
	if _, ok := m.procs[name]; !ok {
		return fmt.Errorf("process %q not found", name)
	}

	delete(m.procs, name)
	m.notifyChange()
	return nil
}

func (m *Manager) List() []*model.ProcessInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	list := make([]*model.ProcessInfo, 0, len(m.procs))
	for _, p := range m.procs {
		cp := *p
		list = append(list, &cp)
	}
	return list
}

func (m *Manager) Get(name string) (*model.ProcessInfo, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.procs[name]
	if !ok {
		return nil, false
	}
	cp := *p
	return &cp, true
}

// notifyChange must be called with mu held or immediately after releasing it.
// We call it while holding mu here, which is fine since onChange doesn't lock.
func (m *Manager) notifyChange() {
	if m.onChange == nil {
		return
	}
	list := make([]*model.ProcessInfo, 0, len(m.procs))
	for _, p := range m.procs {
		cp := *p
		list = append(list, &cp)
	}
	go m.onChange(list)
}

func openLogFile(name string) (*os.File, error) {
	if err := os.MkdirAll(config.LogsDir(), 0755); err != nil {
		return nil, err
	}
	path := filepath.Join(config.LogsDir(), name+".log")
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
}
