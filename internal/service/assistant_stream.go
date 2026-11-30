package service

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

// readAssistantStream assembles fragmented tool arguments without executing any
// tool until the provider sends both a valid finish reason and [DONE].
func readAssistantStream(body io.Reader, emit func(string) error) (assistantMessage, error) {
	invalid := &Error{"assistant_invalid_response", 502}
	m := assistantMessage{Role: "assistant"}
	finish := ""
	scanner := bufio.NewScanner(io.LimitReader(body, 256*1024+1))
	scanner.Buffer(make([]byte, 4096), 64*1024)
	total := 0
	var data []string
	consume := func() (bool, error) {
		if len(data) == 0 {
			return false, nil
		}
		raw := strings.Join(data, "\n")
		data = nil
		if raw == "[DONE]" {
			return true, nil
		}
		var chunk struct {
			Choices []struct {
				Index int `json:"index"`
				Delta struct {
					Role      string `json:"role"`
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int               `json:"index"`
						ID       string            `json:"id"`
						Type     string            `json:"type"`
						Function assistantFunction `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(raw), &chunk) != nil || len(chunk.Choices) > 1 {
			return false, invalid
		}
		// Providers may send a final usage-only chunk with an empty choices array.
		if len(chunk.Choices) == 0 {
			var usage struct {
				Usage json.RawMessage `json:"usage"`
			}
			if json.Unmarshal([]byte(raw), &usage) != nil || len(usage.Usage) == 0 {
				return false, invalid
			}
			return false, nil
		}
		choice := chunk.Choices[0]
		if choice.Index != 0 || finish != "" || (choice.Delta.Role != "" && choice.Delta.Role != "assistant") {
			return false, invalid
		}
		for _, part := range choice.Delta.ToolCalls {
			if part.Index < 0 || part.Index >= 4 || part.Index > len(m.ToolCalls) {
				return false, invalid
			}
			if part.Index == len(m.ToolCalls) {
				m.ToolCalls = append(m.ToolCalls, assistantToolCall{})
			}
			call := &m.ToolCalls[part.Index]
			if part.ID != "" {
				call.ID += part.ID
			}
			if part.Type != "" {
				if part.Type != "function" {
					return false, invalid
				}
				call.Type = part.Type
			}
			call.Function.Name += part.Function.Name
			call.Function.Arguments += part.Function.Arguments
			if len(call.Function.Arguments) > 16000 || len(call.ID) > 256 || len(call.Function.Name) > 128 {
				return false, invalid
			}
		}
		text := choice.Delta.Content
		m.Content += text
		if !utf8.ValidString(m.Content) || utf8.RuneCountInString(m.Content) > 4000 {
			return false, invalid
		}
		if text != "" {
			if err := emit(text); err != nil {
				return false, err
			}
		}
		finish = choice.FinishReason
		return false, nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		total += len(line) + 1
		if total > 256*1024 {
			return assistantMessage{}, invalid
		}
		if line == "" {
			done, err := consume()
			if err != nil {
				return assistantMessage{}, err
			}
			if done {
				return validateAssistantAnswer(m, finish)
			}
		} else if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	// EOF, network failures and timeouts are not a completed response, even when
	// some text or complete-looking arguments have already arrived.
	return assistantMessage{}, &Error{"assistant_stream_interrupted", 502}
}
