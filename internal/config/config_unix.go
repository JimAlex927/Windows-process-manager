//go:build !windows

package config

import (
	"os"
	"path/filepath"
)

func AppDataDir() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "wpm")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "wpm")
}
