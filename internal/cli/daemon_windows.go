//go:build windows

package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

const daemonBinary = "wpmd.exe"

func runDaemonStart(_ *cobra.Command, _ []string) error {
	if isDaemonRunning() {
		fmt.Println("daemon is already running")
		printDaemonGUI()
		return nil
	}

	daemonPath, err := findDaemonBinary()
	if err != nil {
		return err
	}

	cmd := exec.Command(daemonPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}

	for i := 0; i < 20; i++ {
		time.Sleep(200 * time.Millisecond)
		if isDaemonRunning() {
			fmt.Printf("daemon started (PID %d)\n", cmd.Process.Pid)
			printDaemonGUI()
			return nil
		}
	}
	return fmt.Errorf("daemon did not respond after startup — check logs")
}

func findDaemonBinary() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate executable: %w", err)
	}
	p := filepath.Join(filepath.Dir(exePath), daemonBinary)
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	cwd, _ := os.Getwd()
	p = filepath.Join(cwd, daemonBinary)
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("%s not found next to wpm.exe; build it with: go build ./cmd/wpmd", daemonBinary)
}
