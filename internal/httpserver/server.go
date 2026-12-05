package httpserver

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"dateme/internal/service"
)

type PingFunc func(context.Context) error

func New(ping PingFunc, backend *service.Service, frontend fs.FS) (http.Handler, error) {
	mux := http.NewServeMux()
	if err := registerFrontend(mux, frontend); err != nil {
		return nil, err
	}
	registerAPI(mux, backend)
	registerAssistant(mux, backend)
	bundle, err := buildSkillBundle()
	if err != nil {
		return nil, err
	}
	registerAISettings(mux, backend, bundle)
	agent := http.NewServeMux()
	registerAgentAPI(agent, backend)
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
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("Cache-Control", "no-store")
		if lang, ok := service.NormalizeLanguage(r.Header.Get("X-DateMe-Language")); ok {
			r = r.WithContext(service.WithLanguage(r.Context(), lang))
		}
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
