package httpserver

import (
	"context"
	"net/http"
	"strings"
	"time"

	"dateme/internal/service"
)

func registerAISettings(mux *http.ServeMux, s *service.Service, bundle skillBundle) {
	browser := func(fn func(http.ResponseWriter, *http.Request, service.Session)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s == nil {
				apiError(w, agentFailure("backend_unavailable", 503))
				return
			}
			if !agentTransport(r, s.Config) {
				apiError(w, agentFailure("secure_transport_required", 403))
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			defer cancel()
			r = r.WithContext(ctx)
			session, err := s.Authenticate(ctx, cookieToken(r))
			if err != nil {
				apiError(w, err)
				return
			}
			if r.Method == "POST" && (!sameOrigin(r, s) || !validCSRF(session, r)) {
				apiError(w, agentFailure("csrf_failed", 403))
				return
			}
			fn(w, r, session)
		}
	}
	mux.HandleFunc("GET /api/ai/tokens", browser(func(w http.ResponseWriter, r *http.Request, session service.Session) {
		tokens, err := s.AccessTokens(r.Context(), session.UserID)
		if err != nil {
			apiError(w, err)
			return
		}
		jsonReply(w, 200, map[string]any{"tokens": tokens, "scopes": service.AccessScopes(),
			"api_base": strings.TrimRight(s.Config.PublicURL, "/") + agentBase,
			"skill":    map[string]string{"filename": skillFilename, "version": productVersion, "sha256": bundle.checksum}})
	}))
	mux.HandleFunc("POST /api/ai/tokens/code", browser(func(w http.ResponseWriter, r *http.Request, session service.Session) {
		if err := decodeAgentJSON(w, r, &struct{}{}); err != nil {
			apiError(w, err)
			return
		}
		challenge, err := s.RequestTokenCode(r.Context(), session, ipAddress(r))
		if err != nil {
			apiError(w, err)
			return
		}
		jsonReply(w, 200, map[string]any{"challenge": challenge, "retryAfter": 60})
	}))
	mux.HandleFunc("POST /api/ai/tokens", browser(func(w http.ResponseWriter, r *http.Request, session service.Session) {
		var in service.CreateTokenInput
		if err := decodeAgentJSON(w, r, &in); err != nil {
			apiError(w, err)
			return
		}
		token, secret, err := s.CreateAccessToken(r.Context(), session, in)
		if err != nil {
			apiError(w, err)
			return
		}
		jsonReply(w, 201, map[string]any{"token": token, "secret": secret})
	}))
	mux.HandleFunc("POST /api/ai/tokens/{id}/revoke", browser(func(w http.ResponseWriter, r *http.Request, session service.Session) {
		if err := decodeAgentJSON(w, r, &struct{}{}); err != nil {
			apiError(w, err)
			return
		}
		if err := s.RevokeAccessToken(r.Context(), session.UserID, r.PathValue("id")); err != nil {
			apiError(w, err)
			return
		}
		jsonReply(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /api/ai/tokens/{id}/events", browser(func(w http.ResponseWriter, r *http.Request, session service.Session) {
		events, err := s.TokenEvents(r.Context(), session.UserID, r.PathValue("id"))
		if err != nil {
			apiError(w, err)
			return
		}
		jsonReply(w, 200, map[string]any{"events": events})
	}))
	mux.HandleFunc("GET /api/ai/skill", browser(func(w http.ResponseWriter, _ *http.Request, _ service.Session) {
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+skillFilename+`"`)
		w.Write(bundle.archive)
	}))
}
