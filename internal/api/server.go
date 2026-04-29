package api

import (
	"net/http"

	"wpm/internal/gui"
	"wpm/internal/process"
	"wpm/internal/store"
)

func NewServer(mgr *process.Manager, st *store.Store, shutdown func()) http.Handler {
	h := NewHandler(mgr, st, shutdown)
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", h.Health)
	mux.HandleFunc("POST /api/shutdown", h.Shutdown)
	mux.HandleFunc("POST /api/processes/start", h.StartProcess)
	mux.HandleFunc("GET /api/processes", h.ListProcesses)
	mux.HandleFunc("GET /api/processes/{name}", h.GetProcess)
	mux.HandleFunc("POST /api/processes/{name}/stop", h.StopProcess)
	mux.HandleFunc("POST /api/processes/{name}/restart", h.RestartProcess)
	mux.HandleFunc("DELETE /api/processes/{name}", h.RemoveProcess)
	mux.HandleFunc("GET /api/processes/{name}/logs/stream", h.StreamLogs)
	mux.HandleFunc("GET /api/processes/{name}/logs", h.GetLogs)
	mux.HandleFunc("GET /api/compose", h.GetCompose)
	mux.HandleFunc("POST /api/compose/up", h.ComposeUp)
	mux.HandleFunc("POST /api/compose/down", h.ComposeDown)
	mux.HandleFunc("POST /api/dialog/compose-file", h.PickComposeFile)
	gui.MountAssets(mux)

	return mux
}
