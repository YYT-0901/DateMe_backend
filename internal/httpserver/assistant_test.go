package httpserver

import (
	"net/http/httptest"
	"strings"
	"testing"

	"dateme/internal/config"
	"dateme/internal/service"
)

func TestAssistantSSEErrorEnvelope(t *testing.T) {
	s := service.New(nil, config.Config{}, nil)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/assistant/chat", nil)
	streamAssistant(w, r, s, "alice", []service.AssistantMessage{{Role: "user", Content: "Hi"}})
	if !w.Flushed || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") || w.Header().Get("X-Accel-Buffering") != "no" {
		t.Fatal("response was buffered")
	}
	if !strings.Contains(w.Body.String(), `"type":"start"`) || !strings.Contains(w.Body.String(), `"code":"assistant_not_configured"`) || strings.Contains(w.Body.String(), `"type":"done"`) {
		t.Fatal("invalid stream terminal error")
	}
}
