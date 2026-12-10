package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestReadiness(t *testing.T) {
	for _, tc := range []struct {
		name string
		ping PingFunc
		want int
		code string
	}{
		{"preview is not ready", nil, 503, "database_disabled"},
		{"healthy database", func(context.Context) error { return nil }, 200, "ready"},
		{"database outage", func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("database probe must have a deadline")
			}
			return errors.New("private connection details")
		}, 503, "database_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := New(tc.ping, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
			if w.Code != tc.want || !strings.Contains(w.Body.String(), tc.code) {
				t.Fatalf("got %d %s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "private") {
				t.Fatal("probe leaked database details")
			}
		})
	}
}

func TestFrontendBuild(t *testing.T) {
	h, err := New(nil, nil, fstest.MapFS{
		"index.html":          {Data: []byte("<!doctype html><title>DateMe</title>")},
		"assets/index-abc.js": {Data: []byte("console.log('DateMe')")},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		want         int
		body         string
	}{
		{"GET", "/", http.StatusOK, "DateMe"},
		{"GET", "/settings", http.StatusOK, "DateMe"},
		{"GET", "/assets/index-abc.js", http.StatusOK, "console.log"},
		{"GET", "/assets/", http.StatusNotFound, ""},
		{"GET", "/assets/missing.js", http.StatusNotFound, ""},
		{"GET", "/api/home", http.StatusUnauthorized, "unauthenticated"},
		{"GET", "/api/calendars/member", http.StatusUnauthorized, "unauthenticated"},
		{"GET", "/api/bookings", http.StatusUnauthorized, "unauthenticated"},
		{"GET", "/api/bookings/booking", http.StatusUnauthorized, "unauthenticated"},
		{"GET", "/api/friends", http.StatusUnauthorized, "unauthenticated"},
		{"GET", "/api/notifications", http.StatusUnauthorized, "unauthenticated"},
		{"GET", "/api/settings", http.StatusUnauthorized, "unauthenticated"},
		{"GET", "/api/auth/methods", http.StatusOK, `"oidc":null`},
		{"GET", "/api/auth/oidc/start", http.StatusSeeOther, ""},
		{"GET", "/api/auth/oidc/callback", http.StatusSeeOther, ""},
		{"GET", "/api/state", http.StatusMethodNotAllowed, ""},
		{"GET", "/healthz", http.StatusOK, "alive"},
		{"GET", "/not-found", http.StatusNotFound, ""},
		{"POST", "/", http.StatusMethodNotAllowed, ""},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.want || !strings.Contains(w.Body.String(), tc.body) {
			t.Errorf("%s %s: got %d %s", tc.method, tc.path, w.Code, w.Body.String())
		}
		if w.Header().Get("Content-Security-Policy") == "" {
			t.Error("missing content policy")
		}
	}
}

func TestFrontendServesRebuiltAssets(t *testing.T) {
	frontend := fstest.MapFS{
		"index.html":    {Data: []byte(`<script src="/assets/old.js"></script>`)},
		"assets/old.js": {Data: []byte("console.log('old')")},
	}
	h, err := New(nil, nil, frontend)
	if err != nil {
		t.Fatal(err)
	}

	delete(frontend, "index.html")
	delete(frontend, "assets/old.js")
	duringBuild := httptest.NewRecorder()
	h.ServeHTTP(duringBuild, httptest.NewRequest(http.MethodGet, "/", nil))
	if duringBuild.Code != http.StatusServiceUnavailable {
		t.Fatalf("during build: got %d %s", duringBuild.Code, duringBuild.Body.String())
	}

	frontend["assets/new.js"] = &fstest.MapFile{Data: []byte("console.log('new')")}
	frontend["assets/new.css"] = &fstest.MapFile{Data: []byte("body { color: black }")}
	frontend["index.html"] = &fstest.MapFile{Data: []byte(`<script src="/assets/new.js"></script><link rel="stylesheet" href="/assets/new.css">`)}

	for _, path := range []string{"/", "/settings"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "/assets/new.js") ||
			!strings.Contains(w.Body.String(), "/assets/new.css") || strings.Contains(w.Body.String(), "/assets/old.js") {
			t.Errorf("%s: got %d %s", path, w.Code, w.Body.String())
		}
	}
	for _, asset := range []struct {
		path string
		mime string
	}{
		{"/assets/new.js", "javascript"},
		{"/assets/new.css", "text/css"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, asset.path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), asset.mime) {
			t.Errorf("%s: got %d with Content-Type %q", asset.path, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

func TestFrontendDisabled(t *testing.T) {
	h, err := New(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "frontend_not_configured") {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	if _, err := New(nil, nil, fstest.MapFS{}); err == nil {
		t.Fatal("accepted frontend build missing index.html")
	}
}

func TestNativeOIDCRoutesAndHeaders(t *testing.T) {
	h, err := New(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Native OIDC start without backend redirects to custom scheme with oauth_unavailable.
	startReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/start?client=app&app_challenge="+strings.Repeat("a", 64), nil)
	startReq.Header.Set("Sec-Fetch-Site", "cross-site")
	startReq.Header.Set("Sec-Fetch-Mode", "navigate")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, startReq)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "dateme://auth/callback?auth_error=oauth_unavailable" {
		t.Fatalf("app oidc start without backend: got %d Location=%q", w.Code, w.Header().Get("Location"))
	}

	// Native OIDC callback carrying app client cookie redirects back to custom scheme on unavailability.
	cbReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/callback?state=abc&code=123", nil)
	cbReq.AddCookie(&http.Cookie{Name: oauthClientCookie, Value: "app"})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, cbReq)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "dateme://auth/callback?auth_error=oauth_unavailable" {
		t.Fatalf("app oidc callback without backend: got %d Location=%q", w.Code, w.Header().Get("Location"))
	}

	// Exchange endpoint without backend returns 503.
	exReq := httptest.NewRequest(http.MethodPost, "/api/auth/oidc/exchange", strings.NewReader(`{"ticket":"a","verifier":"b"}`))
	exReq.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, exReq)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("POST /api/auth/oidc/exchange without backend: got %d", w.Code)
	}

	// validAppOAuthStart permits Chrome Custom Tabs cross-site top-level navigation, rejects XHR/cross-origin.
	cct := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/start?client=app", nil)
	cct.Header.Set("Sec-Fetch-Site", "cross-site")
	cct.Header.Set("Sec-Fetch-Mode", "navigate")
	if !validAppOAuthStart(cct, nil) {
		t.Fatal("expected Chrome Custom Tabs navigation to be permitted")
	}
	xhr := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/start?client=app", nil)
	xhr.Header.Set("Sec-Fetch-Mode", "cors")
	if validAppOAuthStart(xhr, nil) {
		t.Fatal("expected non-navigate Sec-Fetch-Mode to be rejected")
	}
}
