package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
			h, err := New(tc.ping)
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

func TestEmbeddedWebsite(t *testing.T) {
	h, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		want         int
		body         string
	}{
		{"GET", "/", http.StatusOK, "DateMe"},
		{"GET", "/static/app.css", http.StatusOK, "@media"},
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
