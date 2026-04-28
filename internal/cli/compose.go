package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"wpm/internal/compose"
	"wpm/internal/config"
	"wpm/internal/model"
)

// ANSI colors for multi-service log multiplexing.
var serviceColors = []string{
	"\033[36m", // cyan
	"\033[32m", // green
	"\033[33m", // yellow
	"\033[35m", // magenta
	"\033[34m", // blue
	"\033[31m", // red
}

const colorReset = "\033[0m"

// ── root compose command ───────────────────────────────────────────────────

var composeFile string

var composeCmd = &cobra.Command{
	Use:   "compose",
	Short: "Manage processes from a compose file",
}

func init() {
	composeCmd.PersistentFlags().StringVarP(&composeFile, "file", "f", "wpm-compose.yml", "compose file path")
	composeCmd.AddCommand(composeUpCmd)
	composeCmd.AddCommand(composeDownCmd)
	composeCmd.AddCommand(composePsCmd)
	composeCmd.AddCommand(composeLogsCmd)
	composeCmd.AddCommand(composeRestartCmd)
}

// ── helpers ────────────────────────────────────────────────────────────────

func loadCompose() (*compose.File, error) {
	return compose.Load(composeFile)
}

// orderedNames returns service names sorted alphabetically, optionally
// filtered to the names given in filter.
func orderedNames(f *compose.File, filter []string) ([]string, error) {
	all := make([]string, 0, len(f.Services))
	for name := range f.Services {
		all = append(all, name)
	}
	sort.Strings(all)

	if len(filter) == 0 {
		return all, nil
	}
	set := make(map[string]bool, len(filter))
	for _, n := range filter {
		set[n] = true
	}
	var result []string
	for _, n := range all {
		if set[n] {
			result = append(result, n)
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no matching services found")
	}
	return result, nil
}

// startService calls the daemon to start one compose service.
func startService(f *compose.File, svcName string) error {
	svc := f.Services[svcName]
	req := model.StartRequest{
		Name:    f.ProcName(svcName),
		Command: svc.Command,
		Args:    svc.Args,
		Cwd:     f.ResolveWorkingDir(svc),
		Env:     map[string]string(svc.Env),
	}
	body, _ := json.Marshal(req)
	resp, err := doRequest("POST", "/api/processes/start", bytes.NewReader(body))
	if err != nil {
		return err
	}
	if !resp.Success {
		if strings.Contains(resp.Message, "already running") {
			fmt.Printf("  %-20s already running\n", svcName)
			return nil
		}
		return fmt.Errorf("%s", resp.Message)
	}
	fmt.Printf("  started: %s\n", svcName)
	return nil
}

// ── compose up ─────────────────────────────────────────────────────────────

var composeUpCmd = &cobra.Command{
	Use:   "up [service...]",
	Short: "Start services defined in the compose file",
	RunE:  runComposeUp,
}

var composeUpDetach bool
var composeUpTail int

func init() {
	composeUpCmd.Flags().BoolVarP(&composeUpDetach, "detach", "d", false, "run services in background")
	composeUpCmd.Flags().IntVar(&composeUpTail, "tail", 20, "log lines to show in attached mode")
}

func runComposeUp(_ *cobra.Command, args []string) error {
	f, err := loadCompose()
	if err != nil {
		return err
	}
	names, err := orderedNames(f, args)
	if err != nil {
		return err
	}

	fmt.Printf("Starting %d service(s)...\n", len(names))
	var failed []string
	for _, svcName := range names {
		if err := startService(f, svcName); err != nil {
			fmt.Fprintf(os.Stderr, "  error  : %s — %v\n", svcName, err)
			failed = append(failed, svcName)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("failed to start: %s", strings.Join(failed, ", "))
	}

	if composeUpDetach {
		fmt.Println("Done.")
		return nil
	}

	fmt.Printf("\nAttaching to logs... (Ctrl+C to detach, services keep running)\n\n")
	return streamCombined(context.Background(), names, f, composeUpTail)
}

// ── compose down ───────────────────────────────────────────────────────────

var composeDownCmd = &cobra.Command{
	Use:   "down [service...]",
	Short: "Stop and remove services",
	RunE:  runComposeDown,
}

func runComposeDown(_ *cobra.Command, args []string) error {
	f, err := loadCompose()
	if err != nil {
		return err
	}
	names, err := orderedNames(f, args)
	if err != nil {
		return err
	}

	// Reverse order: last-started services stop first.
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}

	fmt.Printf("Stopping %d service(s)...\n", len(names))
	for _, svcName := range names {
		procName := f.ProcName(svcName)

		// Check existence; skip silently if never started.
		getResp, err := doRequest("GET", "/api/processes/"+procName, nil)
		if err != nil {
			continue
		}
		if !getResp.Success {
			fmt.Printf("  %-20s not registered, skipping\n", svcName)
			continue
		}

		// Stop (fire-and-forget; process might already be stopped).
		doRequest("POST", "/api/processes/"+procName+"/stop", nil) //nolint
		fmt.Printf("  stopped: %s\n", svcName)

		// Remove with retries (wait for monitor goroutine to update state).
		removed := false
		for i := 0; i < 15; i++ {
			time.Sleep(150 * time.Millisecond)
			r, err := doRequest("DELETE", "/api/processes/"+procName, nil)
			if err != nil {
				break
			}
			if r.Success {
				fmt.Printf("  removed: %s\n", svcName)
				removed = true
				break
			}
		}
		if !removed {
			fmt.Fprintf(os.Stderr, "  warn   : could not remove %s (stop it manually first)\n", svcName)
		}
	}
	return nil
}

// ── compose ps ─────────────────────────────────────────────────────────────

var composePsCmd = &cobra.Command{
	Use:   "ps",
	Short: "Show status of compose services",
	RunE:  runComposePs,
}

func runComposePs(_ *cobra.Command, _ []string) error {
	f, err := loadCompose()
	if err != nil {
		return err
	}
	names, _ := orderedNames(f, nil)

	resp, err := doRequest("GET", "/api/processes", nil)
	if err != nil {
		return err
	}
	data, _ := json.Marshal(resp.Data)
	var procs []*model.ProcessInfo
	json.Unmarshal(data, &procs) //nolint

	procMap := make(map[string]*model.ProcessInfo, len(procs))
	for _, p := range procs {
		procMap[p.Name] = p
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "SERVICE\tPROCESS\tSTATUS\tPID\tUPTIME")
	fmt.Fprintln(w, "-------\t-------\t------\t---\t------")
	for _, svcName := range names {
		procName := f.ProcName(svcName)
		p, ok := procMap[procName]
		status, pid, uptime := "not started", "-", "-"
		if ok {
			status = string(p.Status)
			if p.PID != 0 {
				pid = fmt.Sprintf("%d", p.PID)
			}
			if p.Status == model.StatusRunning && p.StartTime != nil {
				uptime = formatDuration(time.Since(*p.StartTime))
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", svcName, procName, status, pid, uptime)
	}
	w.Flush()
	return nil
}

// ── compose logs ───────────────────────────────────────────────────────────

var composeLogsCmd = &cobra.Command{
	Use:   "logs [service...]",
	Short: "View logs of compose services",
	RunE:  runComposeLogs,
}

var composeLogsFollow bool
var composeLogsTail int

func init() {
	composeLogsCmd.Flags().BoolVar(&composeLogsFollow, "follow", false, "follow log output")
	composeLogsCmd.Flags().IntVar(&composeLogsTail, "tail", 100, "number of lines to show")
}

func runComposeLogs(_ *cobra.Command, args []string) error {
	f, err := loadCompose()
	if err != nil {
		return err
	}
	names, err := orderedNames(f, args)
	if err != nil {
		return err
	}

	if composeLogsFollow || len(names) > 1 {
		return streamCombined(context.Background(), names, f, composeLogsTail)
	}

	// Single service, no follow: snapshot.
	procName := f.ProcName(names[0])
	resp, err := doRequest("GET", fmt.Sprintf("/api/processes/%s/logs?tail=%d", procName, composeLogsTail), nil)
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
	json.Unmarshal(data, &result) //nolint
	for _, line := range result.Lines {
		fmt.Println(line)
	}
	return nil
}

// ── compose restart ────────────────────────────────────────────────────────

var composeRestartCmd = &cobra.Command{
	Use:   "restart [service...]",
	Short: "Restart compose services",
	RunE:  runComposeRestart,
}

var composeRestartAttach bool
var composeRestartTail int

func init() {
	composeRestartCmd.Flags().BoolVarP(&composeRestartAttach, "attach", "a", false, "stream logs after restarting")
	composeRestartCmd.Flags().IntVar(&composeRestartTail, "tail", 20, "log lines to show when attached")
}

func runComposeRestart(_ *cobra.Command, args []string) error {
	f, err := loadCompose()
	if err != nil {
		return err
	}
	names, err := orderedNames(f, args)
	if err != nil {
		return err
	}

	fmt.Printf("Restarting %d service(s)...\n", len(names))
	for _, svcName := range names {
		procName := f.ProcName(svcName)
		resp, err := doRequest("POST", "/api/processes/"+procName+"/restart", nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  error  : %s — %v\n", svcName, err)
			continue
		}
		if !resp.Success {
			fmt.Fprintf(os.Stderr, "  error  : %s — %s\n", svcName, resp.Message)
			continue
		}
		fmt.Printf("  restarted: %s\n", svcName)
	}

	if composeRestartAttach {
		fmt.Printf("\nAttaching to logs... (Ctrl+C to detach)\n\n")
		return streamCombined(context.Background(), names, f, composeRestartTail)
	}
	return nil
}

// ── combined log streamer ──────────────────────────────────────────────────

// streamCombined multiplexes SSE log streams from multiple services,
// printing each line prefixed with a color-coded service name.
func streamCombined(parent context.Context, svcNames []string, f *compose.File, tail int) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	type logLine struct {
		svcIdx int
		svc    string
		text   string
	}
	ch := make(chan logLine, 512)

	// Compute max service name width for alignment.
	maxLen := 0
	for _, n := range svcNames {
		if len(n) > maxLen {
			maxLen = len(n)
		}
	}

	var wg sync.WaitGroup
	for i, svcName := range svcNames {
		wg.Add(1)
		go func(idx int, svc string) {
			defer wg.Done()
			procName := f.ProcName(svc)
			url := fmt.Sprintf("http://%s/api/processes/%s/logs/stream?tail=%d",
				config.DaemonAddr, procName, tail)

			req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
			if err != nil {
				return
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()

			scanner := bufio.NewScanner(resp.Body)
			for scanner.Scan() {
				line := scanner.Text()
				if strings.HasPrefix(line, "data: ") {
					select {
					case ch <- logLine{idx, svc, line[6:]}:
					case <-ctx.Done():
						return
					}
				}
			}
		}(i, svcName)
	}

	// Cancel when all goroutines finish.
	go func() {
		wg.Wait()
		cancel()
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)

	for {
		select {
		case l := <-ch:
			color := serviceColors[l.svcIdx%len(serviceColors)]
			fmt.Printf("%s%-*s%s | %s\n", color, maxLen, l.svc, colorReset, l.text)
		case <-ctx.Done():
			return nil
		case <-sig:
			return nil
		}
	}
}
