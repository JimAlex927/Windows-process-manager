package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"wpm/internal/compose"
	"wpm/internal/model"
	"wpm/internal/process"
	"wpm/internal/store"
)

type Handler struct {
	mgr      *process.Manager
	store    *store.Store
	shutdown func()
}

func NewHandler(mgr *process.Manager, st *store.Store, shutdown func()) *Handler {
	return &Handler{mgr: mgr, store: st, shutdown: shutdown}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, data interface{}) {
	writeJSON(w, http.StatusOK, model.APIResponse{Success: true, Data: data})
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, model.APIResponse{Success: false, Message: msg})
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]string{"status": "ok"})
}

func (h *Handler) Shutdown(w http.ResponseWriter, r *http.Request) {
	if h.shutdown == nil {
		fail(w, http.StatusServiceUnavailable, "shutdown is not available")
		return
	}
	ok(w, map[string]string{"status": "shutting down"})
	go h.shutdown()
}

func (h *Handler) StartProcess(w http.ResponseWriter, r *http.Request) {
	var req model.StartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}
	if req.Name == "" || req.Command == "" {
		fail(w, http.StatusBadRequest, "name and command are required")
		return
	}

	if err := h.mgr.Start(req); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}

	p, _ := h.mgr.Get(req.Name)
	ok(w, p)
}

func (h *Handler) ListProcesses(w http.ResponseWriter, r *http.Request) {
	ok(w, h.mgr.List())
}

func (h *Handler) GetProcess(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p, found := h.mgr.Get(name)
	if !found {
		fail(w, http.StatusNotFound, fmt.Sprintf("process %q not found", name))
		return
	}
	ok(w, p)
}

func (h *Handler) StopProcess(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := h.mgr.Stop(name); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ok(w, nil)
}

func (h *Handler) RestartProcess(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := h.mgr.Restart(name); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	p, _ := h.mgr.Get(name)
	ok(w, p)
}

func (h *Handler) RemoveProcess(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := h.mgr.Remove(name); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ok(w, nil)
}

func (h *Handler) PickComposeFile(w http.ResponseWriter, r *http.Request) {
	path, err := pickComposeFile()
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w, map[string]string{"file": path})
}

type composeRequest struct {
	File     string   `json:"file"`
	Services []string `json:"services,omitempty"`
}

type composeServiceInfo struct {
	Name       string            `json:"name"`
	ProcName   string            `json:"proc_name"`
	Command    string            `json:"command"`
	Args       []string          `json:"args"`
	Cwd        string            `json:"cwd"`
	Env        map[string]string `json:"env,omitempty"`
	Status     string            `json:"status"`
	PID        int               `json:"pid,omitempty"`
	LogFile    string            `json:"log_file,omitempty"`
	Registered bool              `json:"registered"`
}

type composeInfo struct {
	File     string               `json:"file"`
	Name     string               `json:"name"`
	Version  string               `json:"version,omitempty"`
	Services []composeServiceInfo `json:"services"`
}

type composeActionResult struct {
	Compose composeInfo       `json:"compose"`
	Started []string          `json:"started,omitempty"`
	Stopped []string          `json:"stopped,omitempty"`
	Removed []string          `json:"removed,omitempty"`
	Skipped []string          `json:"skipped,omitempty"`
	Errors  map[string]string `json:"errors,omitempty"`
}

func (h *Handler) GetCompose(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("file")
	if strings.TrimSpace(path) == "" {
		fail(w, http.StatusBadRequest, "compose file is required")
		return
	}
	f, err := compose.Load(path)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ok(w, h.composeInfo(path, f))
}

func (h *Handler) ComposeUp(w http.ResponseWriter, r *http.Request) {
	req, f, names, okReq := h.readComposeRequest(w, r)
	if !okReq {
		return
	}

	result := composeActionResult{
		Errors: map[string]string{},
	}
	for _, name := range names {
		svc := f.Services[name]
		startReq := model.StartRequest{
			Name:    f.ProcName(name),
			Command: svc.Command,
			Args:    svc.Args,
			Cwd:     f.ResolveWorkingDir(svc),
			Env:     map[string]string(svc.Env),
		}
		if err := h.mgr.Start(startReq); err != nil {
			if strings.Contains(err.Error(), "already running") {
				result.Skipped = append(result.Skipped, name)
				continue
			}
			result.Errors[name] = err.Error()
			continue
		}
		result.Started = append(result.Started, name)
	}

	result.Compose = h.composeInfo(req.File, f)
	if len(result.Errors) == 0 {
		result.Errors = nil
	}
	ok(w, result)
}

func (h *Handler) ComposeDown(w http.ResponseWriter, r *http.Request) {
	req, f, names, okReq := h.readComposeRequest(w, r)
	if !okReq {
		return
	}

	result := composeActionResult{
		Errors: map[string]string{},
	}
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}

	for _, name := range names {
		procName := f.ProcName(name)
		if _, found := h.mgr.Get(procName); !found {
			result.Skipped = append(result.Skipped, name)
			continue
		}
		if err := h.mgr.Stop(procName); err != nil && !strings.Contains(err.Error(), "not running") {
			result.Errors[name] = err.Error()
			continue
		}
		result.Stopped = append(result.Stopped, name)

		removed := false
		for i := 0; i < 15; i++ {
			time.Sleep(150 * time.Millisecond)
			if err := h.mgr.Remove(procName); err == nil {
				result.Removed = append(result.Removed, name)
				removed = true
				break
			}
		}
		if !removed {
			result.Errors[name] = "stopped, but could not remove process record"
		}
	}

	result.Compose = h.composeInfo(req.File, f)
	if len(result.Errors) == 0 {
		result.Errors = nil
	}
	ok(w, result)
}

func (h *Handler) readComposeRequest(w http.ResponseWriter, r *http.Request) (composeRequest, *compose.File, []string, bool) {
	var req composeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "invalid request: "+err.Error())
		return req, nil, nil, false
	}
	if strings.TrimSpace(req.File) == "" {
		fail(w, http.StatusBadRequest, "compose file is required")
		return req, nil, nil, false
	}

	f, err := compose.Load(req.File)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return req, nil, nil, false
	}

	names, err := selectedComposeServices(f, req.Services)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return req, nil, nil, false
	}
	return req, f, names, true
}

func selectedComposeServices(f *compose.File, filter []string) ([]string, error) {
	all := make([]string, 0, len(f.Services))
	for name := range f.Services {
		all = append(all, name)
	}
	sort.Strings(all)
	if len(filter) == 0 {
		return all, nil
	}

	selected := map[string]bool{}
	for _, name := range filter {
		selected[name] = true
	}
	var names []string
	for _, name := range all {
		if selected[name] {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no matching services found")
	}
	return names, nil
}

func (h *Handler) composeInfo(path string, f *compose.File) composeInfo {
	names := make([]string, 0, len(f.Services))
	for name := range f.Services {
		names = append(names, name)
	}
	sort.Strings(names)

	info := composeInfo{
		File:    path,
		Name:    f.Name,
		Version: f.Version,
	}
	for _, name := range names {
		svc := f.Services[name]
		item := composeServiceInfo{
			Name:     name,
			ProcName: f.ProcName(name),
			Command:  svc.Command,
			Args:     svc.Args,
			Cwd:      f.ResolveWorkingDir(svc),
			Env:      map[string]string(svc.Env),
			Status:   string(model.StatusStopped),
		}
		if proc, found := h.mgr.Get(item.ProcName); found {
			item.Status = string(proc.Status)
			item.PID = proc.PID
			item.LogFile = proc.LogFile
			item.Registered = true
		}
		info.Services = append(info.Services, item)
	}
	return info
}

func (h *Handler) GetLogs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
	if tail <= 0 {
		tail = 200
	}

	p, ok2 := h.mgr.Get(name)
	if !ok2 {
		fail(w, http.StatusNotFound, fmt.Sprintf("process %q not found", name))
		return
	}

	lines, err := tailLines(p.LogFile, tail)
	if err != nil {
		fail(w, http.StatusInternalServerError, "read log: "+err.Error())
		return
	}

	ok(w, map[string]interface{}{
		"name":  name,
		"lines": lines,
	})
}

func (h *Handler) StreamLogs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
	if tail <= 0 {
		tail = 50
	}

	p, ok2 := h.mgr.Get(name)
	if !ok2 {
		fail(w, http.StatusNotFound, fmt.Sprintf("process %q not found", name))
		return
	}

	flusher, ok2 := w.(http.Flusher)
	if !ok2 {
		fail(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Send tail lines first.
	lines, _ := tailLines(p.LogFile, tail)
	for _, line := range lines {
		fmt.Fprintf(w, "data: %s\n\n", line)
	}
	flusher.Flush()

	// Open file for polling new content.
	f, err := os.Open(p.LogFile)
	if err != nil {
		// File might not exist yet; wait for it.
		f = nil
	}

	var offset int64
	if f != nil {
		offset, _ = f.Seek(0, io.SeekEnd)
	}

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	if f != nil {
		defer f.Close()
	}

	ctx := r.Context()
	buf := make([]byte, 32*1024)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if f == nil {
				f2, err := os.Open(p.LogFile)
				if err != nil {
					continue
				}
				f = f2
				offset = 0
			}

			f.Seek(offset, io.SeekStart)
			n, _ := f.Read(buf)
			if n == 0 {
				continue
			}
			offset += int64(n)

			chunk := string(buf[:n])
			// Split on newlines and send each line as SSE event.
			remaining := ""
			for _, part := range strings.SplitAfter(chunk, "\n") {
				remaining += part
				if strings.HasSuffix(remaining, "\n") {
					line := strings.TrimRight(remaining, "\r\n")
					fmt.Fprintf(w, "data: %s\n\n", line)
					remaining = ""
				}
			}
			flusher.Flush()
		}
	}
}

// tailLines reads the last n lines from a file efficiently.
func tailLines(filename string, n int) ([]string, error) {
	f, err := os.Open(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return nil, err
	}

	size := stat.Size()
	if size == 0 {
		return nil, nil
	}

	const chunkSize = 4096
	var buf []byte
	offset := size

	for offset > 0 && bytes.Count(buf, []byte("\n")) <= n {
		readSize := int64(chunkSize)
		if offset < readSize {
			readSize = offset
		}
		offset -= readSize

		chunk := make([]byte, readSize)
		if _, err := f.ReadAt(chunk, offset); err != nil && err != io.EOF {
			return nil, err
		}
		buf = append(chunk, buf...)
	}

	all := strings.Split(string(buf), "\n")
	// Drop empty trailing element from trailing newline.
	if len(all) > 0 && all[len(all)-1] == "" {
		all = all[:len(all)-1]
	}
	if len(all) > n {
		all = all[len(all)-n:]
	}
	return all, nil
}
