package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

type AssistantMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type assistantFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type assistantToolCall struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Function assistantFunction `json:"function"`
}

type assistantMessage struct {
	Role       string              `json:"role"`
	Content    string              `json:"content,omitempty"`
	ToolCalls  []assistantToolCall `json:"tool_calls,omitempty"`
	ToolCallID string              `json:"tool_call_id,omitempty"`
}

func validateAssistantMessages(messages []AssistantMessage) error {
	if len(messages) == 0 || len(messages) > 16 || messages[len(messages)-1].Role != "user" {
		return bad("invalid_request")
	}
	total := 0
	for i, m := range messages {
		expected := "user"
		if i%2 == 1 {
			expected = "assistant"
		}
		if m.Role != expected || strings.TrimSpace(m.Content) == "" || !utf8.ValidString(m.Content) || utf8.RuneCountInString(m.Content) > 4000 {
			return bad("invalid_request")
		}
		total += len(m.Content)
	}
	if total > 24000 {
		return bad("invalid_request")
	}
	return nil
}

func (s *Service) assistantCompletion(ctx context.Context, messages []assistantMessage) (assistantMessage, error) {
	return s.assistantCompleteForLang(ctx, DefaultLanguage, messages, nil)
}

func (s *Service) assistantComplete(ctx context.Context, messages []assistantMessage, emit func(string) error) (assistantMessage, error) {
	return s.assistantCompleteForLang(ctx, DefaultLanguage, messages, emit)
}

func (s *Service) assistantCompleteForLang(ctx context.Context, lang string, messages []assistantMessage, emit func(string) error) (assistantMessage, error) {
	payload, err := json.Marshal(map[string]any{
		"model": s.Config.AssistantModel, "messages": messages,
		"tools": assistantToolsFor(lang), "tool_choice": "auto", "parallel_tool_calls": false,
		"stream": emit != nil,
	})
	if err != nil {
		return assistantMessage{}, err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(s.Config.AssistantBaseURL, "/")+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return assistantMessage{}, &Error{"assistant_unavailable", 503}
	}
	r.Header.Set("Authorization", "Bearer "+s.Config.AssistantAPIKey)
	r.Header.Set("Content-Type", "application/json")
	response, err := s.assistantHTTP.Do(r)
	if err != nil {
		return assistantMessage{}, &Error{"assistant_unavailable", 503}
	}
	defer response.Body.Close()
	// Never forward provider bodies, credentials, or request URLs to logs or clients.
	if response.StatusCode != http.StatusOK {
		return assistantMessage{}, &Error{"assistant_unavailable", 503}
	}
	if emit != nil {
		if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
			return assistantMessage{}, &Error{"assistant_invalid_response", 502}
		}
		return readAssistantStream(response.Body, emit)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 256*1024+1))
	if err != nil || len(body) > 256*1024 {
		return assistantMessage{}, &Error{"assistant_invalid_response", 502}
	}
	var result struct {
		Choices []struct {
			Message      assistantMessage `json:"message"`
			FinishReason string           `json:"finish_reason"`
		} `json:"choices"`
	}
	if json.Unmarshal(body, &result) != nil || len(result.Choices) != 1 {
		return assistantMessage{}, &Error{"assistant_invalid_response", 502}
	}
	choice := result.Choices[0]
	return validateAssistantAnswer(choice.Message, choice.FinishReason)
}

func validateAssistantAnswer(m assistantMessage, finish string) (assistantMessage, error) {
	if m.Role != "assistant" || utf8.RuneCountInString(m.Content) > 4000 || len(m.ToolCalls) > 4 ||
		(finish != "stop" && finish != "tool_calls") ||
		(len(m.ToolCalls) > 0) != (finish == "tool_calls") ||
		(strings.TrimSpace(m.Content) == "" && len(m.ToolCalls) == 0) {
		return assistantMessage{}, &Error{"assistant_invalid_response", 502}
	}
	for _, call := range m.ToolCalls {
		if call.Type != "function" || call.ID == "" || len(call.Function.Arguments) > 16000 {
			return assistantMessage{}, &Error{"assistant_invalid_response", 502}
		}
	}
	return m, nil
}
