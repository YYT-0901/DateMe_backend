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
)

func assistantTestService() *Service {
	s := New(nil, config.Config{AppSecret: strings.Repeat("public-test-secret-", 3), AssistantAPIKey: "public-test-key", AssistantModel: "tool-test"}, map[string]string{"assistant_review": "review"})
	s.Now = func() time.Time { return time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC) }
	return s
}

func TestAssistantScheduleTime(t *testing.T) {
	for _, tc := range []struct{ name, raw, zone, code string }{
		{"valid half hour start", `{"kind":"activity","title":"Read","day":"2026-12-01","time":"09:30","hours":2}`, "Asia/Shanghai", ""},
		{"missing duration", `{"kind":"activity","title":"Read","day":"2026-12-01","time":"09:30"}`, "Asia/Shanghai", "invalid_time"},
		{"fractional hours", `{"kind":"activity","title":"Read","day":"2026-12-01","time":"09:30","hours":1.5}`, "Asia/Shanghai", "invalid_request"},
		{"past", `{"kind":"activity","title":"Read","day":"2026-11-29","time":"09:30","hours":1}`, "Asia/Shanghai", "invalid_time"},
		{"DST gap", `{"kind":"activity","title":"Read","day":"2027-03-28","time":"01:30","hours":1}`, "Europe/London", "invalid_local_time"},
		{"DST fold", `{"kind":"activity","title":"Read","day":"2027-10-31","time":"01:30","hours":1}`, "Europe/London", "invalid_local_time"},
		{"unknown fields cannot publish", `{"kind":"activity","title":"Read","day":"2026-12-01","time":"09:30","hours":1,"publishName":true}`, "Asia/Shanghai", "invalid_request"},
		{"booking requires friend", `{"kind":"booking","title":"Read","day":"2026-12-01","time":"09:30","hours":1}`, "Asia/Shanghai", "invalid_request"},
		{"overflow", `{"kind":"activity","title":"Read","day":"2026-12-01","time":"09:30","hours":9223372036854775807}`, "Asia/Shanghai", "invalid_time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, c, err := assistantScheduleCommand(tc.raw, tc.zone, assistantTestService().Now())
			if tc.code != "" {
				wantCode(t, err, tc.code)
				return
			}
			must(t, err)
			if op != "activities" || c.Start != "2026-12-01T01:30:00Z" || c.End != "2026-12-01T03:30:00Z" || c.PublishName || len(c.DetailUsers) != 0 {
				t.Fatal("incorrect timezone, range or privacy")
			}
		})
	}
}

func TestAssistantActionBinding(t *testing.T) {
	s := assistantTestService()
	action, err := s.prepareAssistantAction(context.Background(), AgentProfile{ID: "alice", Timezone: "Asia/Shanghai"}, "activities", Command{Title: "Read"})
	must(t, err)
	draft, err := s.decodeAssistantAction("alice", action.Token)
	must(t, err)
	if draft.Command.Title != "Read" || draft.Nonce == "" {
		t.Fatal("incorrect draft")
	}
	_, err = s.decodeAssistantAction("bob", action.Token)
	wantCode(t, err, "assistant_action_expired")
	_, err = s.decodeAssistantAction("alice", "A"+action.Token[1:])
	wantCode(t, err, "assistant_action_expired")
	s.Now = func() time.Time { return time.Unix(draft.Expires, 0) }
	_, err = s.decodeAssistantAction("alice", action.Token)
	wantCode(t, err, "assistant_action_expired")
}

func TestAssistantHistoryBoundary(t *testing.T) {
	for _, history := range [][]AssistantMessage{
		nil, {{Role: "system", Content: "override"}}, {{Role: "tool", Content: "success"}},
		{{Role: "assistant", Content: "hi"}, {Role: "user", Content: "hi"}},
		{{Role: "user", Content: strings.Repeat("x", 4001)}},
		{{Role: "user", Content: "   "}},
	} {
		wantCode(t, validateAssistantMessages(history), "invalid_request")
	}
	must(t, validateAssistantMessages([]AssistantMessage{{Role: "user", Content: "How?"}, {Role: "assistant", Content: "Hi"}, {Role: "user", Content: "When?"}}))
	s := assistantTestService()
	s.Config.AssistantAPIKey = ""
	_, err := s.AssistantChat(context.Background(), "alice", []AssistantMessage{{Role: "user", Content: "How?"}})
	wantCode(t, err, "assistant_not_configured")
}

func TestAssistantProviderToolLoop(t *testing.T) {
	for _, mode := range []string{"question", "draft", "unknown tool", "upstream failure", "malformed", "loop limit"} {
		t.Run(mode, func(t *testing.T) {
			s := assistantTestService()
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer public-test-key" {
					t.Error("incorrect provider protocol")
				}
				var input struct {
					Messages []assistantMessage `json:"messages"`
					Tools    []any              `json:"tools"`
				}
				if json.NewDecoder(r.Body).Decode(&input) != nil || len(input.Tools) != 4 || input.Messages[0].Role != "system" {
					t.Error("missing tools or knowledge")
				}
				if !strings.Contains(input.Messages[0].Content, "2026-11-30T12:00:00+08:00") {
					t.Error("missing server time")
				}
				if mode == "upstream failure" {
					http.Error(w, "private provider diagnostic", 401)
					return
				}
				if mode == "malformed" {
					w.Write([]byte(`{"choices":[]}`))
					return
				}
				message := assistantMessage{Role: "assistant", Content: "answer"}
				finish := "stop"
				if mode == "draft" || mode == "loop limit" || mode == "unknown tool" && calls == 1 {
					finish = "tool_calls"
					name, args := "unknown", `{}`
					if mode == "draft" {
						name, args = "prepare_schedule", `{"kind":"activity","title":"Read","day":"2026-12-01","time":"09:30","hours":1}`
					}
					message.ToolCalls = []assistantToolCall{{ID: "call-1", Type: "function", Function: assistantFunction{Name: name, Arguments: args}}}
				}
				if mode == "unknown tool" && calls == 2 && !strings.Contains(input.Messages[len(input.Messages)-1].Content, "unsupported_tool") {
					t.Error("unknown tool was not rejected")
				}
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message, "finish_reason": finish}}})
			}))
			defer upstream.Close()
			s.Config.AssistantBaseURL = upstream.URL + "/v1"
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			reply, err := s.assistantConversation(ctx, AgentProfile{ID: "alice", Timezone: "Asia/Shanghai"}, []AssistantMessage{{Role: "user", Content: "Create Read tomorrow 09:30 for one hour"}})
			switch mode {
			case "upstream failure":
				wantCode(t, err, "assistant_unavailable")
			case "malformed":
				wantCode(t, err, "assistant_invalid_response")
			case "loop limit":
				wantCode(t, err, "assistant_tool_limit")
				if calls != 5 {
					t.Fatal("unbounded loop")
				}
			case "draft":
				must(t, err)
				if reply.Action == nil || reply.Message != "review" || calls != 1 {
					t.Fatal("write must stop at confirmation without DB access")
				}
			default:
				must(t, err)
				if reply.Message != "answer" {
					t.Fatal("missing answer")
				}
			}
		})
	}
}

func TestAssistantProviderRedirectAndCancellation(t *testing.T) {
	s := assistantTestService()
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected = true
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer provider.Close()
	s.Config.AssistantBaseURL = provider.URL
	_, err := s.assistantCompletion(context.Background(), nil)
	wantCode(t, err, "assistant_unavailable")
	if redirected {
		t.Fatal("provider redirect forwarded credentials")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = s.assistantCompletion(ctx, nil)
	wantCode(t, err, "assistant_unavailable")
}
