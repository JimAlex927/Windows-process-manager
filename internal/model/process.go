package model

import "time"

type ProcessStatus string

const (
	StatusRunning ProcessStatus = "running"
	StatusStopped ProcessStatus = "stopped"
	StatusError   ProcessStatus = "error"
)

type StartRequest struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Cwd     string            `json:"cwd,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

type ProcessInfo struct {
	Name      string            `json:"name"`
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	Cwd       string            `json:"cwd,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Status    ProcessStatus     `json:"status"`
	PID       int               `json:"pid,omitempty"`
	StartTime *time.Time        `json:"start_time,omitempty"`
	StopTime  *time.Time        `json:"stop_time,omitempty"`
	ExitCode  *int              `json:"exit_code,omitempty"`
	LogFile   string            `json:"log_file"`
}

type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}
