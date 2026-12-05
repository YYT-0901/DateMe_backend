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

func TestRequestLanguageHeader(t *testing.T) {
	h, err := New(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, header := range []string{"", "zh-CN", "en", "fr"} {
		r := httptest.NewRequest("GET", "/healthz", nil)
		if header != "" {
			r.Header.Set("X-DateMe-Language", header)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("header %q returned %d", header, w.Code)
		}
	}
}
