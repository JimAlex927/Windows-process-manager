package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"wpm/internal/model"
	"wpm/internal/process"
	"wpm/internal/store"
)

type Handler struct {
	mgr      *process.Manager
	store    *store.Store
	shutdown func()
}

func NewHandler(mgr *process.Manager, st *store.Store, shutdown func()) *Handler {
	return &Handler{mgr: mgr, store: st, shutdown: shutdown}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, data interface{}) {
	writeJSON(w, http.StatusOK, model.APIResponse{Success: true, Data: data})
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, model.APIResponse{Success: false, Message: msg})
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]string{"status": "ok"})
}

func (h *Handler) Shutdown(w http.ResponseWriter, r *http.Request) {
	if h.shutdown == nil {
		fail(w, http.StatusServiceUnavailable, "shutdown is not available")
		return
	}
	ok(w, map[string]string{"status": "shutting down"})
	go h.shutdown()
}

func (h *Handler) StartProcess(w http.ResponseWriter, r *http.Request) {
	var req model.StartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}
	if req.Name == "" || req.Command == "" {
		fail(w, http.StatusBadRequest, "name and command are required")
		return
	}

	if err := h.mgr.Start(req); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}

	p, _ := h.mgr.Get(req.Name)
	ok(w, p)
}

func (h *Handler) ListProcesses(w http.ResponseWriter, r *http.Request) {
	ok(w, h.mgr.List())
}

func (h *Handler) GetProcess(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p, found := h.mgr.Get(name)
	if !found {
		fail(w, http.StatusNotFound, fmt.Sprintf("process %q not found", name))
		return
	}
	ok(w, p)
}

func (h *Handler) StopProcess(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := h.mgr.Stop(name); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ok(w, nil)
}

func (h *Handler) RestartProcess(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := h.mgr.Restart(name); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	p, _ := h.mgr.Get(name)
	ok(w, p)
}

func (h *Handler) RemoveProcess(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := h.mgr.Remove(name); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ok(w, nil)
}

func (h *Handler) GetLogs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
	if tail <= 0 {
		tail = 200
	}

	p, ok2 := h.mgr.Get(name)
	if !ok2 {
		fail(w, http.StatusNotFound, fmt.Sprintf("process %q not found", name))
		return
	}

	lines, err := tailLines(p.LogFile, tail)
	if err != nil {
		fail(w, http.StatusInternalServerError, "read log: "+err.Error())
		return
	}

	ok(w, map[string]interface{}{
		"name":  name,
		"lines": lines,
	})
}

func (h *Handler) StreamLogs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
	if tail <= 0 {
		tail = 50
	}

	p, ok2 := h.mgr.Get(name)
	if !ok2 {
		fail(w, http.StatusNotFound, fmt.Sprintf("process %q not found", name))
		return
	}

	flusher, ok2 := w.(http.Flusher)
	if !ok2 {
		fail(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Send tail lines first.
	lines, _ := tailLines(p.LogFile, tail)
	for _, line := range lines {
		fmt.Fprintf(w, "data: %s\n\n", line)
	}
	flusher.Flush()

	// Open file for polling new content.
	f, err := os.Open(p.LogFile)
	if err != nil {
		// File might not exist yet; wait for it.
		f = nil
	}

	var offset int64
	if f != nil {
		offset, _ = f.Seek(0, io.SeekEnd)
	}

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	if f != nil {
		defer f.Close()
	}

	ctx := r.Context()
	buf := make([]byte, 32*1024)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if f == nil {
				f2, err := os.Open(p.LogFile)
				if err != nil {
					continue
				}
				f = f2
				offset = 0
			}

			f.Seek(offset, io.SeekStart)
			n, _ := f.Read(buf)
			if n == 0 {
				continue
			}
			offset += int64(n)

			chunk := string(buf[:n])
			// Split on newlines and send each line as SSE event.
			remaining := ""
			for _, part := range strings.SplitAfter(chunk, "\n") {
				remaining += part
				if strings.HasSuffix(remaining, "\n") {
					line := strings.TrimRight(remaining, "\r\n")
					fmt.Fprintf(w, "data: %s\n\n", line)
					remaining = ""
				}
			}
			flusher.Flush()
		}
	}
}

// tailLines reads the last n lines from a file efficiently.
func tailLines(filename string, n int) ([]string, error) {
	f, err := os.Open(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return nil, err
	}

	size := stat.Size()
	if size == 0 {
		return nil, nil
	}

	const chunkSize = 4096
	var buf []byte
	offset := size

	for offset > 0 && bytes.Count(buf, []byte("\n")) <= n {
		readSize := int64(chunkSize)
		if offset < readSize {
			readSize = offset
		}
		offset -= readSize

		chunk := make([]byte, readSize)
		if _, err := f.ReadAt(chunk, offset); err != nil && err != io.EOF {
			return nil, err
		}
		buf = append(chunk, buf...)
	}

	all := strings.Split(string(buf), "\n")
	// Drop empty trailing element from trailing newline.
	if len(all) > 0 && all[len(all)-1] == "" {
		all = all[:len(all)-1]
	}
	if len(all) > n {
		all = all[len(all)-n:]
	}
	return all, nil
}
