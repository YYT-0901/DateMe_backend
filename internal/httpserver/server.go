package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"dateme/internal/service"
	"dateme/web"
)

type PingFunc func(context.Context) error

func New(ping PingFunc, application ...*service.Service) (http.Handler, error) {
	tmpl, err := template.ParseFS(web.Files, "templates/app.html")
	if err != nil {
		return nil, err
	}
	data, err := web.Files.ReadFile("messages/zh-CN.json")
	if err != nil {
		return nil, err
	}
	var copy map[string]string
	if err := json.Unmarshal(data, &copy); err != nil {
		return nil, err
	}
	static, err := fs.Sub(web.Files, "static")
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	var backend *service.Service
	if len(application) > 0 {
		backend = application[0]
	}
	registerAPI(mux, backend)
	bundle, err := buildSkillBundle()
	if err != nil {
		return nil, err
	}
	registerAISettings(mux, backend, bundle)
	agent := http.NewServeMux()
	registerAgentAPI(agent, backend)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		var body bytes.Buffer
		if err := tmpl.Execute(&body, copy); err != nil {
			slog.Error("render home failed")
			writeJSON(w, http.StatusInternalServerError, "render_failed")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(body.Bytes())
	})
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(static))))
	messages, err := fs.Sub(web.Files, "messages")
	if err != nil {
		return nil, err
	}
	for _, path := range []string{"/messages/ui-zh-CN.js", "/messages/ai-settings-zh-CN.js"} {
		mux.Handle("GET "+path, http.StripPrefix("/messages/", http.FileServer(http.FS(messages))))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, "alive")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if ping == nil {
			writeJSON(w, http.StatusServiceUnavailable, "database_disabled")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, "database_unavailable")
			return
		}
		writeJSON(w, http.StatusOK, "ready")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == agentBase || strings.HasPrefix(r.URL.Path, agentBase+"/") {
			agent.ServeHTTP(w, r)
		} else {
			mux.ServeHTTP(w, r)
		}
	}), nil
}

func writeJSON(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(struct {
		Status string `json:"status"`
	}{Status: code})
}
