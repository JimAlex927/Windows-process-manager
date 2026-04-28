//go:build windows

package config

import (
	"os"
	"path/filepath"
)

func AppDataDir() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		local = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
	}
	return filepath.Join(local, "wpm")
}
