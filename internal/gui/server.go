package gui

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"wpm/internal/config"
)

//go:embed assets/*
var assets embed.FS

func Run(addr string, open bool) error {
	if err := ensureDaemon(); err != nil {
		log.Printf("daemon is not ready: %v", err)
	}

	mux := http.NewServeMux()
	proxy := daemonProxy()
	mux.Handle("GET /api/", proxy)
	mux.Handle("POST /api/", proxy)
	mux.Handle("DELETE /api/", proxy)
	MountAssets(mux)

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	if open {
		go func() {
			time.Sleep(250 * time.Millisecond)
			if err := openBrowser("http://" + addr); err != nil {
				log.Printf("open browser: %v", err)
			}
		}()
	}

	log.Printf("wpm gui listening on http://%s", addr)
	return srv.ListenAndServe()
}

func index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFileFS(w, r, assets, "assets/index.html")
}

func MountAssets(mux *http.ServeMux) {
	mux.HandleFunc("GET /", index)

	static, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(static))))
}

func daemonProxy() http.Handler {
	target, _ := url.Parse("http://" + config.DaemonAddr)
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprintf(w, `{"success":false,"message":"cannot reach daemon at %s"}`, config.DaemonAddr)
	}
	return proxy
}

func daemonHealthy() bool {
	client := http.Client{Timeout: 300 * time.Millisecond}
	resp, err := client.Get("http://" + config.DaemonAddr + "/api/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
