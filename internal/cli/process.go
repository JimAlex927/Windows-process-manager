package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"wpm/internal/config"
	"wpm/internal/model"
)

// ── wpm start ──────────────────────────────────────────────────────────────

var startCmd = &cobra.Command{
	Use:   "start <name> [--cwd <dir>] [--env KEY=VALUE]... [-- <command> [args...]]",
	Short: "Start a process (name only = reuse saved config)",
	Args:  cobra.MinimumNArgs(1),
	RunE:  runStart,
}

var startCwd string
var startEnv []string
var startAttach bool
var startTail int

func init() {
	startCmd.Flags().StringVar(&startCwd, "cwd", "", "working directory")
	startCmd.Flags().StringArrayVar(&startEnv, "env", nil, "environment variable KEY=VALUE (repeatable)")
	startCmd.Flags().BoolVarP(&startAttach, "attach", "a", false, "stream logs immediately after starting")
	startCmd.Flags().IntVar(&startTail, "tail", 20, "lines of existing log to show when --attach is used")
}

func runStart(cmd *cobra.Command, args []string) error {
	name := args[0]

	// Name-only mode: reuse the saved config for this process.
	if len(args) == 1 {
		return startSaved(name)
	}

	// Full mode: args[1] is the command, args[2:] are its arguments.
	command := args[1]
	cmdArgs := args[2:]

	env := map[string]string{}
	for _, e := range startEnv {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid --env value %q, expected KEY=VALUE", e)
		}
		env[parts[0]] = parts[1]
	}

	// Default cwd to the CLI's current directory so relative paths resolve
	// correctly on the daemon side.
	cwd := startCwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}

	req := model.StartRequest{
		Name:    name,
		Command: command,
		Args:    cmdArgs,
		Cwd:     cwd,
		Env:     env,
	}

	return doStart(name, req)
}

// startSaved fetches the process's saved config from the daemon and starts it.
func startSaved(name string) error {
	resp, err := doRequest("GET", "/api/processes/"+name, nil)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("%s", resp.Message)
	}

	data, _ := json.Marshal(resp.Data)
	var p model.ProcessInfo
	if err := json.Unmarshal(data, &p); err != nil {
		return fmt.Errorf("parse process info: %w", err)
	}
	if p.Status == model.StatusRunning {
		return fmt.Errorf("process %q is already running", name)
	}

	req := model.StartRequest{
		Name:    p.Name,
		Command: p.Command,
		Args:    p.Args,
		Cwd:     p.Cwd,
		Env:     p.Env,
	}
	return doStart(name, req)
}

func doStart(name string, req model.StartRequest) error {
	body, _ := json.Marshal(req)
	resp, err := doRequest("POST", "/api/processes/start", bytes.NewReader(body))
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("start failed: %s", resp.Message)
	}

	fmt.Printf("started: %s\n", name)

	if startAttach {
		return streamLogs(name, startTail)
	}
	return nil
}

// ── wpm ls ─────────────────────────────────────────────────────────────────

var lsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List running processes (use -a to show all)",
	RunE:  runLs,
}

var lsAll bool

func init() {
	lsCmd.Flags().BoolVarP(&lsAll, "all", "a", false, "show all processes including stopped and errored")
}

func runLs(_ *cobra.Command, _ []string) error {
	resp, err := doRequest("GET", "/api/processes", nil)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("%s", resp.Message)
	}

	data, _ := json.Marshal(resp.Data)
	var all []*model.ProcessInfo
	if err := json.Unmarshal(data, &all); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}

	// Default: running only. -a: everything.
	var procs []*model.ProcessInfo
	for _, p := range all {
		if lsAll || p.Status == model.StatusRunning {
			procs = append(procs, p)
		}
	}

	if len(procs) == 0 {
		if lsAll {
			fmt.Println("no managed processes")
		} else {
			fmt.Println("no running processes  (use 'wpm ls -a' to show all)")
		}
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tSTATUS\tPID\tUPTIME\tCOMMAND")
	fmt.Fprintln(w, "----\t------\t---\t------\t-------")
	for _, p := range procs {
		uptime := "-"
		if p.Status == model.StatusRunning && p.StartTime != nil {
			uptime = formatDuration(time.Since(*p.StartTime))
		}
		pid := "-"
		if p.PID != 0 {
			pid = fmt.Sprintf("%d", p.PID)
		}
		cmdLine := p.Command
		if len(p.Args) > 0 {
			cmdLine += " " + strings.Join(p.Args, " ")
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", p.Name, p.Status, pid, uptime, cmdLine)
	}
	w.Flush()
	return nil
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
}

// ── wpm attach ─────────────────────────────────────────────────────────────

var attachCmd = &cobra.Command{
	Use:   "attach <name>",
	Short: "Stream live stdout/stderr of a process",
	Args:  cobra.ExactArgs(1),
	RunE:  runAttach,
}

var attachTail int

func init() {
	attachCmd.Flags().IntVar(&attachTail, "tail", 50, "number of existing lines to show before streaming")
}

func runAttach(_ *cobra.Command, args []string) error {
	return streamLogs(args[0], attachTail)
}

// ── wpm logs ───────────────────────────────────────────────────────────────

var logsCmd = &cobra.Command{
	Use:   "logs <name>",
	Short: "Show process logs",
	Args:  cobra.ExactArgs(1),
	RunE:  runLogs,
}

var logsTail int
var logsFollow bool

func init() {
	logsCmd.Flags().IntVar(&logsTail, "tail", 200, "number of lines to show")
	logsCmd.Flags().BoolVarP(&logsFollow, "follow", "f", false, "follow log output")
}

func runLogs(_ *cobra.Command, args []string) error {
	name := args[0]

	if logsFollow {
		return streamLogs(name, logsTail)
	}

	resp, err := doRequest("GET", fmt.Sprintf("/api/processes/%s/logs?tail=%d", name, logsTail), nil)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("%s", resp.Message)
	}

	data, _ := json.Marshal(resp.Data)
	var result struct {
		Lines []string `json:"lines"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}

	for _, line := range result.Lines {
		fmt.Println(line)
	}
	return nil
}

func streamLogs(name string, tail int) error {
	url := fmt.Sprintf("http://%s/api/processes/%s/logs/stream?tail=%d",
		config.DaemonAddr, name, tail)

	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("cannot reach daemon: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var apiResp model.APIResponse
		json.NewDecoder(resp.Body).Decode(&apiResp)
		return fmt.Errorf("%s", apiResp.Message)
	}

	// Handle Ctrl+C gracefully.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})

	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				fmt.Println(line[6:])
			}
		}
		close(done)
	}()

	select {
	case <-sig:
	case <-done:
	}
	return nil
}

// ── wpm stop ───────────────────────────────────────────────────────────────

var stopCmd = &cobra.Command{
	Use:   "stop <name>",
	Short: "Stop a managed process",
	Args:  cobra.ExactArgs(1),
	RunE:  runStop,
}

func runStop(_ *cobra.Command, args []string) error {
	resp, err := doRequest("POST", fmt.Sprintf("/api/processes/%s/stop", args[0]), nil)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("stop failed: %s", resp.Message)
	}
	fmt.Printf("stopped: %s\n", args[0])
	return nil
}

// ── wpm restart ────────────────────────────────────────────────────────────

var restartCmd = &cobra.Command{
	Use:   "restart <name>",
	Short: "Restart a managed process",
	Args:  cobra.ExactArgs(1),
	RunE:  runRestart,
}

var restartAttach bool
var restartTail int

func init() {
	restartCmd.Flags().BoolVarP(&restartAttach, "attach", "a", false, "stream logs immediately after restarting")
	restartCmd.Flags().IntVar(&restartTail, "tail", 20, "lines of existing log to show when --attach is used")
}

func runRestart(_ *cobra.Command, args []string) error {
	name := args[0]
	resp, err := doRequest("POST", fmt.Sprintf("/api/processes/%s/restart", name), nil)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("restart failed: %s", resp.Message)
	}
	fmt.Printf("restarted: %s\n", name)

	if restartAttach {
		return streamLogs(name, restartTail)
	}
	return nil
}

// ── wpm rm / remove ────────────────────────────────────────────────────────

var removeCmd = &cobra.Command{
	Use:     "rm <name> [name2...]",
	Aliases: []string{"remove"},
	Short:   "Remove one or more stopped processes",
	Args:    cobra.MinimumNArgs(1),
	RunE:    runRemove,
}

func runRemove(_ *cobra.Command, args []string) error {
	var failed bool
	for _, name := range args {
		resp, err := doRequest("DELETE", fmt.Sprintf("/api/processes/%s", name), nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "rm %s: %v\n", name, err)
			failed = true
			continue
		}
		if !resp.Success {
			fmt.Fprintf(os.Stderr, "rm %s: %s\n", name, resp.Message)
			failed = true
			continue
		}
		fmt.Printf("removed: %s\n", name)
	}
	if failed {
		return fmt.Errorf("one or more removals failed")
	}
	return nil
}

// ── wpm prune ──────────────────────────────────────────────────────────────

var pruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Remove all stopped and errored processes",
	RunE:  runPrune,
}

var pruneForce bool

func init() {
	pruneCmd.Flags().BoolVarP(&pruneForce, "force", "f", false, "skip confirmation prompt")
}

func runPrune(_ *cobra.Command, _ []string) error {
	resp, err := doRequest("GET", "/api/processes", nil)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("%s", resp.Message)
	}

	data, _ := json.Marshal(resp.Data)
	var all []*model.ProcessInfo
	if err := json.Unmarshal(data, &all); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}

	var targets []string
	for _, p := range all {
		if p.Status != model.StatusRunning {
			targets = append(targets, p.Name)
		}
	}

	if len(targets) == 0 {
		fmt.Println("nothing to prune")
		return nil
	}

	if !pruneForce {
		fmt.Printf("will remove %d process(es):\n", len(targets))
		for _, name := range targets {
			fmt.Printf("  %s\n", name)
		}
		fmt.Print("continue? [y/N] ")
		var answer string
		fmt.Scanln(&answer)
		if answer != "y" && answer != "Y" {
			fmt.Println("cancelled")
			return nil
		}
	}

	var failed bool
	for _, name := range targets {
		r, err := doRequest("DELETE", fmt.Sprintf("/api/processes/%s", name), nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "rm %s: %v\n", name, err)
			failed = true
			continue
		}
		if !r.Success {
			fmt.Fprintf(os.Stderr, "rm %s: %s\n", name, r.Message)
			failed = true
			continue
		}
		fmt.Printf("removed: %s\n", name)
	}
	if failed {
		return fmt.Errorf("one or more removals failed")
	}
	return nil
}
