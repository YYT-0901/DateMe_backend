package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func streamFrame(delta any, finish string) string {
	body, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}})
	return "data: " + string(body) + "\n\n"
}

func TestAssistantStreamTextAndToolFragments(t *testing.T) {
	text := ": heartbeat\r\n\r\n" + streamFrame(map[string]string{"role": "assistant", "content": "**你好"}, "") +
		streamFrame(map[string]string{"content": "，小历** 🌟"}, "stop") + "data: [DONE]\n\n"
	var received []string
	answer, err := readAssistantStream(iotest.OneByteReader(strings.NewReader(text)), func(delta string) error { received = append(received, delta); return nil })
	must(t, err)
	if answer.Content != "**你好，小历** 🌟" || len(received) != 2 {
		t.Fatal("incremental UTF-8 content was corrupted")
	}
	first := map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "call-1", "type": "function", "function": assistantFunction{Name: "prepare_schedule", Arguments: `{"kind":"activity",`}}}}
	second := map[string]any{"tool_calls": []any{map[string]any{"index": 0, "function": assistantFunction{Arguments: `"title":"Read"}`}}}}
	tool := streamFrame(first, "") + streamFrame(second, "tool_calls") + "data: [DONE]\n\n"
	answer, err = readAssistantStream(strings.NewReader(tool), func(string) error { t.Fatal("tool arguments leaked into user text"); return nil })
	must(t, err)
	if len(answer.ToolCalls) != 1 || answer.ToolCalls[0].Function.Arguments != `{"kind":"activity","title":"Read"}` {
		t.Fatal("tool fragments were not assembled")
	}
}

func TestAssistantStreamRejectsIncompleteOrMalformedData(t *testing.T) {
	valid := streamFrame(map[string]string{"content": "partial"}, "stop")
	for _, raw := range []string{
		streamFrame(map[string]string{"content": "partial"}, "") + "data: [DONE]\n\n",
		"data: not-json\n\n",
		"data: {\"error\":{\"message\":\"private provider diagnostic\"}}\n\n",
		streamFrame(map[string]string{"content": strings.Repeat("x", 4001)}, "stop") + "data: [DONE]\n\n",
		streamFrame(map[string]any{"tool_calls": []any{map[string]any{"index": 4}}}, "tool_calls") + "data: [DONE]\n\n",
		valid + streamFrame(map[string]string{"content": "after finish"}, "stop") + "data: [DONE]\n\n",
	} {
		_, err := readAssistantStream(strings.NewReader(raw), func(string) error { return nil })
		wantCode(t, err, "assistant_invalid_response")
	}
	_, err := readAssistantStream(strings.NewReader(valid), func(string) error { return nil })
	wantCode(t, err, "assistant_stream_interrupted")
}

func TestAssistantProviderReallyStreamsAndCancels(t *testing.T) {
	s := assistantTestService()
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Stream bool `json:"stream"`
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil || !input.Stream {
			t.Error("stream=true is required")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, streamFrame(map[string]string{"content": "first"}, ""))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, streamFrame(map[string]string{"content": " second"}, "stop"), "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	s.Config.AssistantBaseURL = upstream.URL
	delta := make(chan string, 4)
	finished := make(chan error, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() {
		_, err := s.assistantComplete(ctx, nil, func(text string) error { delta <- text; return nil })
		finished <- err
	}()
	select {
	case got := <-delta:
		if got != "first" {
			t.Fatal("wrong first delta")
		}
	case <-ctx.Done():
		t.Fatal("first text was buffered until completion")
	}
	close(release)
	must(t, <-finished)
	// Cancelling a client context must stop the provider request as well.
	stopped := make(chan struct{})
	cancelling := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(stopped)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, streamFrame(map[string]string{"content": "first"}, ""))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer cancelling.Close()
	s.Config.AssistantBaseURL = cancelling.URL
	cancelCtx, stop := context.WithCancel(context.Background())
	_, err := s.assistantComplete(cancelCtx, nil, func(string) error { stop(); return io.ErrClosedPipe })
	if err == nil {
		t.Fatal("cancelled stream returned success")
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("provider request was not cancelled")
	}
}

func TestAssistantStreamingDraftNeedsCompleteResponse(t *testing.T) {
	for _, complete := range []bool{true, false} {
		s := assistantTestService()
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			args := `{"kind":"activity","title":"Read","day":"2026-12-01","time":"09:30","hours":1}`
			for index, part := range []string{args[:30], args[30:]} {
				fragment := map[string]any{"index": 0, "function": assistantFunction{Arguments: part}}
				if index == 0 {
					fragment["id"], fragment["type"] = "call-1", "function"
					fragment["function"] = assistantFunction{Name: "prepare_schedule", Arguments: part}
				}
				fmt.Fprint(w, streamFrame(map[string]any{"tool_calls": []any{fragment}}, ""))
			}
			fmt.Fprint(w, streamFrame(map[string]any{}, "tool_calls"))
			if complete {
				fmt.Fprint(w, "data: [DONE]\n\n")
			}
		}))
		s.Config.AssistantBaseURL = upstream.URL
		reply, err := s.assistantConversationStream(context.Background(), AgentProfile{ID: "alice", Timezone: "Asia/Shanghai"}, nil, func(string) error { return nil })
		upstream.Close()
		if complete {
			must(t, err)
			if reply.Action == nil || reply.Message != "review" {
				t.Fatal("missing confirmation draft")
			}
		} else {
			wantCode(t, err, "assistant_stream_interrupted")
			if reply.Action != nil {
				t.Fatal("incomplete tool call created an executable card")
			}
		}
	}
}
