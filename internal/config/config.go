package config

import "path/filepath"

const DaemonAddr = "127.0.0.1:17631"

// AppDataDir is implemented per-platform in config_windows.go / config_unix.go.

func LogsDir() string {
	return filepath.Join(AppDataDir(), "logs")
}

func ProcessesFile() string {
	return filepath.Join(AppDataDir(), "processes.json")
}
