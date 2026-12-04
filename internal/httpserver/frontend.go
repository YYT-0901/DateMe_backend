package httpserver

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

func registerFrontend(mux *http.ServeMux, frontend fs.FS) error {
	serveIndex := func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusServiceUnavailable, "frontend_not_configured")
	}
	if frontend != nil {
		if _, err := fs.ReadFile(frontend, "index.html"); err != nil {
			return fmt.Errorf("read frontend index: %w", err)
		}
		serveIndex = func(w http.ResponseWriter, r *http.Request) {
			index, err := fs.ReadFile(frontend, "index.html")
			if err != nil {
				writeJSON(w, http.StatusServiceUnavailable, "frontend_unavailable")
				return
			}
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
		}
	}
	mux.HandleFunc("GET /{$}", serveIndex)
	mux.HandleFunc("GET /settings", serveIndex)
	if frontend == nil {
		return nil
	}
	mux.HandleFunc("GET /assets/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		info, err := fs.Stat(frontend, name)
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, frontend, name)
	})
	return nil
}
