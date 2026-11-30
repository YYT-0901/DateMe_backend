package httpserver

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"dateme/internal/service"
)

func jsonReply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
func apiError(w http.ResponseWriter, err error) {
	var business *service.Error
	if errors.As(err, &business) {
		jsonReply(w, business.Status, map[string]any{"error": map[string]string{"code": business.Code}})
		return
	}
	slog.Error("API operation failed", "error_type", errorClass(err))
	jsonReply(w, 500, map[string]any{"error": map[string]string{"code": "internal_error"}})
}
func errorClass(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline_exceeded"
	}
	if errors.Is(err, context.Canceled) {
		return "request_cancelled"
	}
	return "internal_failure"
}
func decodeCommand(w http.ResponseWriter, r *http.Request) (service.Command, error) {
	var c service.Command
	if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		return c, &service.Error{Code: "invalid_request", Status: 400}
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return c, &service.Error{Code: "invalid_request", Status: 400}
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return c, &service.Error{Code: "invalid_request", Status: 400}
	}
	return c, nil
}
func cookieToken(r *http.Request) string {
	c, err := r.Cookie("dateme_session")
	if err != nil {
		return ""
	}
	return c.Value
}
func ipAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
func localHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
func sameOrigin(r *http.Request, s *service.Service) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if origin == strings.TrimRight(s.Config.PublicURL, "/") {
		return true
	}
	a, err := url.Parse(origin)
	if err != nil {
		return false
	}
	configured, _ := url.Parse(s.Config.PublicURL)
	return !s.Config.CookieSecure && a.Scheme == "http" && localHost(a.Hostname()) && localHost(configured.Hostname()) && a.Host == r.Host
}
func setSession(w http.ResponseWriter, s *service.Service, token string) {
	http.SetCookie(w, &http.Cookie{Name: "dateme_session", Value: token, Path: "/", HttpOnly: true, Secure: s.Config.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: 7 * 24 * 3600})
}
func validCSRF(session service.Session, r *http.Request) bool {
	return subtle.ConstantTimeCompare([]byte(session.CSRF), []byte(r.Header.Get("X-CSRF-Token"))) == 1
}
func registerAPI(mux *http.ServeMux, s *service.Service) {
	authenticatedRead := func(read func(context.Context, service.Session, *http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s == nil {
				apiError(w, &service.Error{Code: "unauthenticated", Status: 401})
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			defer cancel()
			session, err := s.Authenticate(ctx, cookieToken(r))
			if err != nil {
				apiError(w, err)
				return
			}
			data, err := read(ctx, session, r)
			if err != nil {
				apiError(w, err)
				return
			}
			jsonReply(w, 200, data)
		}
	}
	mux.HandleFunc("GET /api/home", authenticatedRead(func(ctx context.Context, session service.Session, _ *http.Request) (any, error) {
		return s.Home(ctx, session)
	}))
	mux.HandleFunc("GET /api/calendars/{id}", authenticatedRead(func(ctx context.Context, session service.Session, r *http.Request) (any, error) {
		return s.Calendar(ctx, session.UserID, r.PathValue("id"), r.URL.Query().Get("week"))
	}))
	mux.HandleFunc("GET /api/bookings", authenticatedRead(func(ctx context.Context, session service.Session, _ *http.Request) (any, error) {
		return s.Bookings(ctx, session.UserID)
	}))
	mux.HandleFunc("GET /api/bookings/{id}", authenticatedRead(func(ctx context.Context, session service.Session, r *http.Request) (any, error) {
		return s.BookingDetail(ctx, session.UserID, r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/friends", authenticatedRead(func(ctx context.Context, session service.Session, _ *http.Request) (any, error) {
		return s.Friends(ctx, session.UserID)
	}))
	mux.HandleFunc("GET /api/notifications", authenticatedRead(func(ctx context.Context, session service.Session, _ *http.Request) (any, error) {
		return s.Notifications(ctx, session.UserID)
	}))
	mux.HandleFunc("GET /api/settings", authenticatedRead(func(ctx context.Context, session service.Session, _ *http.Request) (any, error) {
		return s.Settings(ctx, session.UserID)
	}))
	mux.HandleFunc("POST /api/{action...}", func(w http.ResponseWriter, r *http.Request) {
		if s == nil {
			apiError(w, &service.Error{Code: "backend_unavailable", Status: 503})
			return
		}
		if !sameOrigin(r, s) {
			apiError(w, &service.Error{Code: "csrf_failed", Status: 403})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		c, err := decodeCommand(w, r)
		if err != nil {
			apiError(w, err)
			return
		}
		action := r.PathValue("action")
		switch action {
		case "auth/code":
			challenge, err := s.SendCode(ctx, c, ipAddress(r))
			if err != nil {
				apiError(w, err)
				return
			}
			jsonReply(w, 200, map[string]any{"ok": true, "challenge": challenge, "retryAfter": 60})
			return
		case "auth/register", "auth/password", "auth/verify":
			var token string
			var err error
			if action == "auth/register" {
				token, err = s.Register(ctx, c, ipAddress(r))
			} else if action == "auth/password" {
				token, err = s.LoginPassword(ctx, c, ipAddress(r))
			} else {
				token, err = s.LoginCode(ctx, c, ipAddress(r))
			}
			if err != nil {
				apiError(w, err)
				return
			}
			setSession(w, s, token)
			jsonReply(w, 200, map[string]bool{"ok": true})
			return
		}
		session, err := s.Authenticate(ctx, cookieToken(r))
		if err != nil {
			apiError(w, err)
			return
		}
		if !validCSRF(session, r) {
			apiError(w, &service.Error{Code: "csrf_failed", Status: 403})
			return
		}
		if action == "auth/logout" {
			if err := s.Logout(ctx, session); err != nil {
				apiError(w, err)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "dateme_session", Path: "/", HttpOnly: true, Secure: s.Config.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1})
		} else if err := s.Execute(ctx, session.UserID, action, c); err != nil {
			apiError(w, err)
			return
		}
		jsonReply(w, 200, map[string]bool{"ok": true})
	})
}
