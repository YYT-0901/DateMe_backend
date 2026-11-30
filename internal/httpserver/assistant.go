package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"dateme/internal/service"
)

func registerAssistant(mux *http.ServeMux, s *service.Service) {
	browser := func(chat bool, fn func(http.ResponseWriter, *http.Request, service.Session)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s == nil {
				apiError(w, agentFailure("backend_unavailable", 503))
				return
			}
			if !agentTransport(r, s.Config) {
				apiError(w, agentFailure("secure_transport_required", 403))
				return
			}
			timeout := 15 * time.Second
			if chat {
				timeout = time.Duration(s.Config.AssistantTimeoutSeconds) * time.Second
			}
			// Only the model endpoint needs a longer deadline than normal API requests.
			if chat {
				_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout + 5*time.Second))
			}
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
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
	mux.HandleFunc("GET /api/assistant", browser(false, func(w http.ResponseWriter, r *http.Request, session service.Session) {
		jsonReply(w, 200, map[string]bool{"enabled": s.AssistantEnabled()})
	}))
	mux.HandleFunc("POST /api/assistant/chat", browser(true, func(w http.ResponseWriter, r *http.Request, session service.Session) {
		var in struct {
			Messages []service.AssistantMessage `json:"messages"`
		}
		if err := decodeAgentJSON(w, r, &in); err != nil {
			apiError(w, err)
			return
		}
		if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			streamAssistant(w, r, s, session.UserID, in.Messages)
			return
		}
		reply, err := s.AssistantChat(r.Context(), session.UserID, in.Messages)
		if err != nil {
			apiError(w, err)
			return
		}
		jsonReply(w, 200, reply)
	}))
	mux.HandleFunc("POST /api/assistant/confirm", browser(false, func(w http.ResponseWriter, r *http.Request, session service.Session) {
		var in struct {
			Token string `json:"token"`
		}
		if err := decodeAgentJSON(w, r, &in); err != nil {
			apiError(w, err)
			return
		}
		result, replay, err := s.ConfirmAssistantAction(r.Context(), session.UserID, in.Token)
		if err != nil {
			apiError(w, err)
			return
		}
		jsonReply(w, 200, map[string]any{"result": result, "replayed": replay})
	}))
}

func streamAssistant(w http.ResponseWriter, r *http.Request, s *service.Service, user string, messages []service.AssistantMessage) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	send := func(event any) error {
		body, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", body); err != nil {
			return err
		}
		return controller.Flush()
	}
	if send(map[string]string{"type": "start"}) != nil {
		return
	}
	reply, err := s.AssistantChatStream(r.Context(), user, messages, func(text string) error {
		typeName := "delta"
		if text == "" {
			typeName = "reset"
		}
		return send(map[string]string{"type": typeName, "text": text})
	})
	if err != nil {
		code, status := "assistant_unavailable", 503
		var business *service.Error
		if errors.As(err, &business) {
			code, status = business.Code, business.Status
		}
		_ = send(map[string]any{"type": "error", "code": code, "status": status})
		return
	}
	_ = send(map[string]any{"type": "done", "reply": reply})
}
