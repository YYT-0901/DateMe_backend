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
func oauthCookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}
func setOAuthBrowser(w http.ResponseWriter, s *service.Service, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: "dateme_oauth", Value: value, Path: "/api/auth/oidc/callback", HttpOnly: true,
		Secure: s.Config.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge,
	})
}

const (
	oauthRegistrationCookie = "dateme_oauth_registration"
	oauthClientCookie       = "dateme_oauth_client"
	nativeOAuthCallback     = "dateme://auth/callback"
)

func setOAuthClient(w http.ResponseWriter, s *service.Service, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: oauthClientCookie, Value: value, Path: "/api/auth/oidc/callback", HttpOnly: true,
		Secure: s.Config.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge,
	})
}

func setOAuthRegistration(w http.ResponseWriter, s *service.Service, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: oauthRegistrationCookie, Value: token, Path: "/api/auth/oidc/register", HttpOnly: true,
		Secure: s.Config.CookieSecure, SameSite: http.SameSiteStrictMode, MaxAge: maxAge,
	})
}
func validAppOAuthStart(r *http.Request, s *service.Service) bool {
	if r.Header.Get("Origin") != "" && !sameOrigin(r, s) {
		return false
	}
	if mode := r.Header.Get("Sec-Fetch-Mode"); mode != "" && mode != "navigate" {
		return false
	}
	return true
}
func oauthFailureCode(err error) string {
	var business *service.Error
	if errors.As(err, &business) {
		switch business.Code {
		case "oauth_cancelled", "oauth_email_unverified", "oauth_email_verification_required",
			"oauth_failed", "oauth_identity_conflict", "oauth_unavailable", "rate_limited":
			return business.Code
		}
	}
	slog.Error("OAuth callback failed", "error_type", errorClass(err))
	return "oauth_failed"
}
func redirectOAuthResult(w http.ResponseWriter, r *http.Request, code string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	target := "/"
	if code != "" {
		target += "?auth_error=" + url.QueryEscape(code)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}
func redirectAppOAuthResult(w http.ResponseWriter, r *http.Request, ticket, code string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	target := nativeOAuthCallback
	if ticket != "" {
		target += "?ticket=" + url.QueryEscape(ticket)
	} else if code != "" {
		target += "?auth_error=" + url.QueryEscape(code)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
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
		query := r.URL.Query()
		if month := strings.TrimSpace(query.Get("month")); month != "" {
			return s.CalendarMonth(ctx, session.UserID, r.PathValue("id"), month)
		}
		return s.Calendar(ctx, session.UserID, r.PathValue("id"), query.Get("week"))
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
	mux.HandleFunc("GET /api/auth/methods", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var method *service.OIDCMethod
		if s != nil {
			method = s.OIDCMethod()
		}
		jsonReply(w, 200, map[string]any{"oidc": method})
	})
	mux.HandleFunc("GET /api/auth/oidc/start", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		clientMode := strings.TrimSpace(query.Get("client"))
		appChallenge := strings.TrimSpace(query.Get("app_challenge"))
		isApp := clientMode == service.OAuthClientApp
		failStart := func(code string) {
			if isApp {
				redirectAppOAuthResult(w, r, "", code)
				return
			}
			redirectOAuthResult(w, r, code)
		}
		if s == nil || s.OIDCMethod() == nil {
			failStart("oauth_unavailable")
			return
		}
		if isApp {
			if !validAppOAuthStart(r, s) {
				failStart("oauth_failed")
				return
			}
		} else {
			if clientMode != "" && clientMode != service.OAuthClientWeb {
				redirectOAuthResult(w, r, "oauth_failed")
				return
			}
			if !sameOrigin(r, s) {
				redirectOAuthResult(w, r, "oauth_failed")
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		location, browser, err := s.BeginOIDCForClient(ctx, clientMode, appChallenge, ipAddress(r))
		if err != nil {
			failStart(oauthFailureCode(err))
			return
		}
		setOAuthBrowser(w, s, browser, 10*60)
		if isApp {
			setOAuthClient(w, s, service.OAuthClientApp, 10*60)
		} else {
			setOAuthClient(w, s, "", -1)
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, location, http.StatusFound)
	})
	mux.HandleFunc("GET /api/auth/oidc/callback", func(w http.ResponseWriter, r *http.Request) {
		cookieAppClient := oauthCookie(r, oauthClientCookie) == service.OAuthClientApp
		if s == nil || s.OIDCMethod() == nil {
			if s != nil {
				setOAuthBrowser(w, s, "", -1)
				setOAuthClient(w, s, "", -1)
			}
			if cookieAppClient {
				redirectAppOAuthResult(w, r, "", "oauth_unavailable")
				return
			}
			redirectOAuthResult(w, r, "oauth_unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		query := r.URL.Query()
		result, err := s.CompleteOIDC(
			ctx, query.Get("state"), oauthCookie(r, "dateme_oauth"), query.Get("code"), query.Get("error"), ipAddress(r),
		)
		setOAuthBrowser(w, s, "", -1)
		setOAuthClient(w, s, "", -1)
		if err != nil {
			if result.AppClient || cookieAppClient {
				redirectAppOAuthResult(w, r, "", oauthFailureCode(err))
				return
			}
			redirectOAuthResult(w, r, oauthFailureCode(err))
			return
		}
		if result.AppClient {
			redirectAppOAuthResult(w, r, result.HandoffTicket, "")
			return
		}
		if result.RegistrationToken != "" {
			setOAuthRegistration(w, s, result.RegistrationToken, int(service.OIDCRegistrationTTL/time.Second))
			http.Redirect(w, r, "/?auth_step=oidc_registration", http.StatusSeeOther)
			return
		}
		setOAuthRegistration(w, s, "", -1)
		setSession(w, s, result.SessionToken)
		redirectOAuthResult(w, r, "")
	})
	mux.HandleFunc("GET /api/auth/oidc/register", func(w http.ResponseWriter, r *http.Request) {
		if s == nil || s.OIDCMethod() == nil {
			apiError(w, &service.Error{Code: "oauth_registration_expired", Status: 400})
			return
		}
		if !sameOrigin(r, s) {
			apiError(w, &service.Error{Code: "csrf_failed", Status: 403})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		email, err := s.OIDCRegistrationEmail(ctx, oauthCookie(r, oauthRegistrationCookie))
		if err != nil {
			apiError(w, err)
			return
		}
		jsonReply(w, http.StatusOK, map[string]string{"email": email})
	})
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
		case "auth/oidc/exchange":
			result, err := s.ExchangeOIDCHandoff(ctx, c.Ticket, c.Verifier, ipAddress(r))
			if err != nil {
				apiError(w, err)
				return
			}
			if result.RegistrationToken != "" {
				setOAuthRegistration(w, s, result.RegistrationToken, int(service.OIDCRegistrationTTL/time.Second))
				jsonReply(w, http.StatusOK, map[string]any{"ok": true, "step": "oidc_registration", "email": result.Email})
				return
			}
			setOAuthRegistration(w, s, "", -1)
			setSession(w, s, result.SessionToken)
			jsonReply(w, http.StatusOK, map[string]any{"ok": true, "step": "signed_in"})
			return
		case "auth/oidc/register":
			token, err := s.RegisterOIDC(ctx, oauthCookie(r, oauthRegistrationCookie), c.Name, c.Password, ipAddress(r))
			if err != nil {
				apiError(w, err)
				return
			}
			setOAuthRegistration(w, s, "", -1)
			setSession(w, s, token)
			jsonReply(w, http.StatusOK, map[string]bool{"ok": true})
			return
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
