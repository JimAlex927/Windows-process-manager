//go:build !windows

package gui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

const daemonBinary = "wpmd"

func ensureDaemon() error {
	if daemonHealthy() {
		return nil
	}

	daemonPath, err := findDaemonBinary()
	if err != nil {
		return err
	}

	if err := exec.Command(daemonPath).Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}

	for i := 0; i < 30; i++ {
		time.Sleep(200 * time.Millisecond)
		if daemonHealthy() {
			return nil
		}
	}
	return fmt.Errorf("daemon did not respond after startup")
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
	return "", fmt.Errorf("%s not found next to wpm-gui or in the current directory", daemonBinary)
}

func openBrowser(rawurl string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", rawurl).Start()
	}
	return exec.Command("xdg-open", rawurl).Start()
}
