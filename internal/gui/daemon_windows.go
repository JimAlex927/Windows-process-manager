//go:build windows

package gui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const daemonBinary = "wpmd.exe"

func ensureDaemon() error {
	if daemonHealthy() {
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
	return "", fmt.Errorf("%s not found next to wpm-gui.exe or in the current directory", daemonBinary)
}

func openBrowser(rawurl string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", rawurl).Start()
}
