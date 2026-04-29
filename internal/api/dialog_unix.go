//go:build !windows

package api

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func pickComposeFile() (string, error) {
	if runtime.GOOS == "darwin" {
		return pickComposeFileDarwin()
	}
	return pickComposeFileLinux()
}

func pickComposeFileLinux() (string, error) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return "", fmt.Errorf("no graphical session found; enter the compose file path manually")
	}

	type picker struct {
		name string
		args []string
	}
	pickers := []picker{
		{
			name: "zenity",
			args: []string{
				"--file-selection",
				"--title=Select wpm compose file",
				"--file-filter=YAML files | *.yml *.yaml",
				"--file-filter=All files | *",
			},
		},
		{
			name: "kdialog",
			args: []string{
				"--title", "Select wpm compose file",
				"--getopenfilename", ".",
				"*.yml *.yaml|YAML files",
			},
		},
		{
			name: "yad",
			args: []string{
				"--file-selection",
				"--title=Select wpm compose file",
				"--file-filter=YAML files | *.yml *.yaml",
				"--file-filter=All files | *",
			},
		},
	}

	for _, p := range pickers {
		if _, err := exec.LookPath(p.name); err != nil {
			continue
		}
		out, err := exec.Command(p.name, p.args...).Output()
		if err != nil {
			return "", fmt.Errorf("open file dialog with %s: %w", p.name, err)
		}
		path := strings.TrimSpace(string(out))
		if path == "" {
			return "", fmt.Errorf("no file selected")
		}
		return path, nil
	}

	return "", fmt.Errorf("no Linux file picker found; install zenity, kdialog, or yad, or enter the compose file path manually")
}

func pickComposeFileDarwin() (string, error) {
	script := `POSIX path of (choose file with prompt "Select wpm compose file" of type {"yml", "yaml"})`
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return "", fmt.Errorf("open file dialog with osascript: %w", err)
	}
	path := strings.TrimSpace(string(out))
	if path == "" {
		return "", fmt.Errorf("no file selected")
	}
	return path, nil
}
