package httpserver

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"dateme/internal/config"
	"dateme/internal/service"
)

func TestAgentContractMatchesRegistry(t *testing.T) {
	a, err := buildSkillBundle()
	if err != nil {
		t.Fatal(err)
	}
	b, err := buildSkillBundle()
	if err != nil || a.checksum != b.checksum || !bytes.Equal(a.archive, b.archive) {
		t.Fatal("bundle is not reproducible")
	}
	z, err := zip.NewReader(bytes.NewReader(a.archive), int64(len(a.archive)))
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		OpenAPI string
		Paths   map[string]map[string]struct {
			Scope       string `json:"x-dateme-scope"`
			RequestBody json.RawMessage
			Responses   map[string]json.RawMessage
		}
	}
	for _, file := range z.File {
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(reader)
		reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(file.Name, "/references/openapi.json") {
			if err := json.Unmarshal(body, &contract); err != nil {
				t.Fatal(err)
			}
		}
	}
	if contract.OpenAPI != "3.1.1" || len(z.File) != 4 {
		t.Fatal("invalid Skill bundle")
	}
	mux := http.NewServeMux()
	registerAgentAPI(mux, nil)
	seen := map[string]bool{}
	usedScopes := []string{"profile:read"}
	for _, route := range agentRoutes() {
		op, ok := contract.Paths[route.path][strings.ToLower(route.method)]
		if !ok || op.Scope != route.scope || (len(op.RequestBody) != 0) != (route.input != nil) ||
			len(op.Responses["200"]) == 0 || len(op.Responses["401"]) == 0 {
			t.Fatalf("contract does not match %s %s", route.method, route.path)
		}
		target := agentBase + route.path
		for _, p := range strings.Split(route.path, "/") {
			if strings.HasPrefix(p, "{") {
				target = strings.ReplaceAll(target, p, "sample")
			}
		}
		_, pattern := mux.Handler(httptest.NewRequest(route.method, target, nil))
		if pattern != route.method+" "+agentBase+route.path || seen[pattern] {
			t.Fatalf("route mismatch or duplicate: %q", pattern)
		}
		seen[pattern] = true
		usedScopes = append(usedScopes, route.scope)
	}
	for _, scope := range service.AccessScopes() {
		if !slices.Contains(usedScopes, scope) {
			t.Fatalf("declared scope is unused: %s", scope)
		}
	}
	total := 0
	for _, methods := range contract.Paths {
		total += len(methods)
	}
	if total != len(seen) {
		t.Fatal("undispatched contract operations")
	}
}

func TestAgentTransport(t *testing.T) {
	req := httptest.NewRequest("GET", "http://127.0.0.1:8080/api/v1/me", nil)
	local := config.Config{HTTPAddr: "127.0.0.1:8080", PublicURL: "http://127.0.0.1:8080"}
	req.RemoteAddr = "127.0.0.1:1234"
	if !agentTransport(req, local) {
		t.Fatal("loopback HTTP should be accepted")
	}
	req.RemoteAddr = "192.0.2.3:1234"
	req.Header.Set("X-Forwarded-Proto", "https")
	production := config.Config{HTTPAddr: "127.0.0.1:8080", PublicURL: "https://dateme.example", AITrustLoopbackProxy: true}
	req.Host = "dateme.example"
	if agentTransport(req, production) || agentTransport(req, local) {
		t.Fatal("remote peer cannot assert TLS")
	}
	req.RemoteAddr = "127.0.0.1:1234"
	if !agentTransport(req, production) {
		t.Fatal("trusted local proxy should be accepted")
	}
	production.AITrustLoopbackProxy = false
	if agentTransport(req, production) {
		t.Fatal("proxy trust requires explicit configuration")
	}
}

func TestNgrokAISettingsTransport(t *testing.T) {
	cfg := config.Config{PublicURL: "https://dateme.example", AITrustNgrokProxy: true}
	mux := http.NewServeMux()
	registerAISettings(mux, &service.Service{Config: cfg}, skillBundle{})
	for _, tc := range []struct {
		name, host, peer string
		proto            []string
		status           int
		code             string
	}{
		{"https", "dateme.example", "127.0.0.1:1234", []string{"https"}, 401, "unauthenticated"},
		{"appended HTTPS", "dateme.example", "127.0.0.1:1234", []string{"http, https"}, 401, "unauthenticated"},
		{"appended HTTP", "dateme.example", "127.0.0.1:1234", []string{"https", "http"}, 403, "secure_transport_required"},
		{"missing scheme", "dateme.example", "127.0.0.1:1234", nil, 403, "secure_transport_required"},
		{"wrong host", "other.example", "127.0.0.1:1234", []string{"https"}, 403, "secure_transport_required"},
		{"non-loopback peer", "dateme.example", "192.0.2.3:1234", []string{"https"}, 403, "secure_transport_required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://"+tc.host+"/api/ai/tokens", nil)
			r.RemoteAddr = tc.peer
			for _, value := range tc.proto {
				r.Header.Add("X-Forwarded-Proto", value)
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.code) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body.String(), tc.status, tc.code)
			}
		})
	}
}

func TestNgrokAgentRateLimitUsesAppendedClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "http://dateme.example/api/v1/me", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Real-IP", "203.0.113.5")
	r.Header.Set("X-Forwarded-For", "203.0.113.6")
	r.Header.Add("X-Forwarded-For", "203.0.113.7, 198.51.100.9")
	cfg := config.Config{AITrustNgrokProxy: true}
	if got := authNetwork(r, cfg); got != "198.51.100.0/24" {
		t.Fatalf("got network %s, want the ngrok client network", got)
	}
	r.Header.Del("X-Forwarded-For")
	if got := authNetwork(r, cfg); got != "127.0.0.0/24" {
		t.Fatalf("got network %s, want the peer network", got)
	}
}

func TestAgentInputRejectsAmbiguousOrUnknownFields(t *testing.T) {
	tests := []struct{ path, body string }{
		{"/bookings/sample/decision", "{}"},
		{"/bookings/sample/decision", `{"accept":true,"owner":"other"}`},
		{"/bookings/sample/decision", `{"accept":null}`},
		{"/notifications/read", `{"all":true,"id":"sample"}`},
		{"/availability/default", `{"start":"09:00","end":"21:00"}`},
	}
	for _, tt := range tests {
		var selected agentRoute
		for _, route := range agentRoutes() {
			if route.input != nil && agentPathMatches(route.path, tt.path) {
				selected = route
			}
		}
		req := httptest.NewRequest(selected.method, tt.path, strings.NewReader(tt.body))
		req.Header.Set("Content-Type", "application/json")
		if _, err := selected.decode(httptest.NewRecorder(), req); err == nil {
			t.Fatalf("accepted invalid input for %s", tt.path)
		}
	}
}
