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
