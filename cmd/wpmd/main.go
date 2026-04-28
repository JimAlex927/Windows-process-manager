package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"wpm/internal/api"
	"wpm/internal/config"
	"wpm/internal/model"
	"wpm/internal/process"
	"wpm/internal/store"
)

func main() {
	if err := os.MkdirAll(config.AppDataDir(), 0755); err != nil {
		log.Fatalf("create app data dir: %v", err)
	}

	// Direct daemon logs to a file so nothing leaks to any console.
	lf, err := os.OpenFile(filepath.Join(config.AppDataDir(), "wpmd.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err == nil {
		log.SetOutput(lf)
		defer lf.Close()
	}
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	st := store.New(config.ProcessesFile())

	var mgr *process.Manager
	mgr = process.New(func(procs []*model.ProcessInfo) {
		if err := st.Save(procs); err != nil {
			log.Printf("persist state: %v", err)
		}
	})

	// Restore processes persisted from the previous daemon run.
	saved, err := st.Load()
	if err != nil {
		log.Printf("load state: %v", err)
	} else if len(saved) > 0 {
		mgr.LoadState(saved)
		log.Printf("restored %d processes from disk", len(saved))
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	shutdownRequested := make(chan struct{}, 1)

	requestShutdown := func() {
		select {
		case shutdownRequested <- struct{}{}:
		default:
		}
	}

	srv := &http.Server{
		Addr:    config.DaemonAddr,
		Handler: api.NewServer(mgr, st, requestShutdown),
	}

	go func() {
		log.Printf("wpmd listening on %s", config.DaemonAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	select {
	case sig := <-quit:
		log.Printf("shutting down after signal: %s", sig)
	case <-shutdownRequested:
		log.Println("shutting down after request")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("http shutdown: %v", err)
	}

	if err := mgr.StopAll(10 * time.Second); err != nil {
		log.Printf("stop managed processes: %v", err)
	}

	if err := st.Save(mgr.List()); err != nil {
		log.Printf("final state save: %v", err)
	}
}
