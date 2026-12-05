package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"dateme/internal/config"
	"dateme/web"
)

func TestNormalizeLanguageAndContext(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
		ok    bool
	}{
		{"zh-CN", "zh-CN", true},
		{"en", "en", true},
		{"", "", false},
		{"zh", "", false},
		{"en-US", "", false},
		{"EN", "", false},
		{"fr", "", false},
	} {
		got, ok := NormalizeLanguage(tc.input)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeLanguage(%q) = (%q, %v), want (%q, %v)", tc.input, got, ok, tc.want, tc.ok)
		}
	}
	if LanguageFromContext(context.Background()) != DefaultLanguage {
		t.Fatal("empty context did not default to zh-CN")
	}
	if LanguageFromContext(WithLanguage(context.Background(), EnglishLanguage)) != EnglishLanguage {
		t.Fatal("context did not preserve en language")
	}
	if LanguageFromContext(WithLanguage(context.Background(), "fr")) != DefaultLanguage {
		t.Fatal("invalid context language did not fall back to zh-CN")
	}
}

func TestMessageCatalogSelection(t *testing.T) {
	catalogs, err := web.Catalogs()
	must(t, err)
	s := New(nil, config.Config{}, catalogs[DefaultLanguage])
	s.SetCatalogs(catalogs)

	zhBusy := s.textFor(DefaultLanguage, "busy")
	enBusy := s.textFor(EnglishLanguage, "busy")
	if zhBusy != "忙碌" || enBusy != "Busy" {
		t.Fatalf("unexpected busy labels: zh=%q en=%q", zhBusy, enBusy)
	}
	enOTP := s.messageFor(EnglishLanguage, "auth_body", map[string]any{"Code": "654321"})
	if !strings.Contains(enOTP, "654321") || !strings.Contains(enOTP, "verification code") {
		t.Fatalf("unexpected en auth_body: %q", enOTP)
	}
	enInvite := s.messageFor(EnglishLanguage, "invite_body", map[string]any{"Name": "Alice", "URL": "http://127.0.0.1/#friends"})
	if !strings.Contains(enInvite, "Alice invited you") {
		t.Fatalf("unexpected en invite_body: %q", enInvite)
	}
}

func TestAssistantEnglishPromptAndReview(t *testing.T) {
	catalogs, err := web.Catalogs()
	must(t, err)
	s := New(nil, config.Config{
		AppSecret:       strings.Repeat("public-test-secret-", 3),
		AssistantAPIKey: "public-test-key",
		AssistantModel:  "tool-test",
	}, catalogs[DefaultLanguage])
	s.SetCatalogs(catalogs)
	s.Now = func() time.Time { return time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC) }

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Messages []assistantMessage `json:"messages"`
			Tools    []any              `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if len(input.Messages) == 0 || !strings.Contains(input.Messages[0].Content, "DateMe System Knowledge") ||
			!strings.Contains(input.Messages[0].Content, `"language":"en"`) {
			t.Errorf("expected English system knowledge and language metadata, got: %q", input.Messages[0].Content)
		}
		rawTools, _ := json.Marshal(input.Tools)
		if !strings.Contains(string(rawTools), "List the user's friends") {
			t.Errorf("expected English tool descriptions, got: %s", rawTools)
		}
		message := assistantMessage{
			Role: "assistant",
			ToolCalls: []assistantToolCall{{
				ID:   "call-en",
				Type: "function",
				Function: assistantFunction{
					Name:      "prepare_schedule",
					Arguments: `{"kind":"activity","title":"Read","day":"2026-12-01","time":"09:30","hours":1}`,
				},
			}},
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": message, "finish_reason": "tool_calls"}},
		})
	}))
	defer upstream.Close()
	s.Config.AssistantBaseURL = upstream.URL + "/v1"

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	reply, err := s.assistantConversationStreamForLang(
		ctx,
		AgentProfile{ID: "alice", Timezone: "Asia/Shanghai"},
		EnglishLanguage,
		[]AssistantMessage{{Role: "user", Content: "Schedule Read tomorrow 09:30 for 1 hour"}},
		nil,
	)
	must(t, err)
	if reply.Action == nil || reply.Message != catalogs[EnglishLanguage]["assistant_review"] {
		t.Fatalf("unexpected English action reply: %+v", reply)
	}
}
