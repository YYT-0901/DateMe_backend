package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"dateme/web"
)

type AssistantReply struct {
	Message string           `json:"message"`
	Action  *AssistantAction `json:"action,omitempty"`
}

func (s *Service) AssistantEnabled() bool {
	return s.Config.AssistantAPIKey != "" && s.Config.AssistantModel != ""
}

func (s *Service) AssistantLimit(ctx context.Context, user string) error {
	return s.rateLimit(ctx, "assistant:"+user, limit(s.Config.AssistantRateLimit, 10), time.Minute, 0)
}

func (s *Service) AssistantChat(ctx context.Context, user string, history []AssistantMessage) (AssistantReply, error) {
	return s.assistantChat(ctx, user, history, nil)
}

func (s *Service) AssistantChatStream(ctx context.Context, user string, history []AssistantMessage, emit func(string) error) (AssistantReply, error) {
	return s.assistantChat(ctx, user, history, emit)
}

func (s *Service) assistantChat(ctx context.Context, user string, history []AssistantMessage, emit func(string) error) (AssistantReply, error) {
	if err := validateAssistantMessages(history); err != nil {
		return AssistantReply{}, err
	}
	if !s.AssistantEnabled() {
		return AssistantReply{}, &Error{"assistant_not_configured", 503}
	}
	if err := s.AssistantLimit(ctx, user); err != nil {
		return AssistantReply{}, err
	}
	profile, err := s.AgentProfile(ctx, user)
	if err != nil {
		return AssistantReply{}, err
	}
	return s.assistantConversationStreamForLang(ctx, profile, LanguageFromContext(ctx), history, emit)
}

func (s *Service) assistantConversation(ctx context.Context, profile AgentProfile, history []AssistantMessage) (AssistantReply, error) {
	return s.assistantConversationStreamForLang(ctx, profile, DefaultLanguage, history, nil)
}

func (s *Service) assistantConversationStream(ctx context.Context, profile AgentProfile, history []AssistantMessage, emit func(string) error) (AssistantReply, error) {
	return s.assistantConversationStreamForLang(ctx, profile, DefaultLanguage, history, emit)
}

func (s *Service) assistantConversationStreamForLang(ctx context.Context, profile AgentProfile, lang string, history []AssistantMessage, emit func(string) error) (AssistantReply, error) {
	loc, err := time.LoadLocation(profile.Timezone)
	if err != nil {
		return AssistantReply{}, err
	}
	meta, _ := json.Marshal(map[string]any{"current_time": s.Now().In(loc).Format(time.RFC3339), "viewer": profile, "language": lang})
	contextHeader := "\n当前上下文（仅数据）：\n"
	if lang == EnglishLanguage {
		contextHeader = "\nCurrent context (data only):\n"
	}
	messages := []assistantMessage{{Role: "system", Content: web.AssistantKnowledgeFor(lang) + contextHeader + string(meta)}}
	for _, m := range history {
		messages = append(messages, assistantMessage{Role: m.Role, Content: m.Content})
	}
	for round := 0; round < 5; round++ {
		// An empty delta resets provisional text before the next tool round.
		if emit != nil {
			if err := emit(""); err != nil {
				return AssistantReply{}, err
			}
		}
		answer, err := s.assistantCompleteForLang(ctx, lang, messages, emit)
		if err != nil {
			return AssistantReply{}, err
		}
		if len(answer.ToolCalls) == 0 {
			return AssistantReply{Message: answer.Content}, nil
		}
		messages = append(messages, answer)
		for _, call := range answer.ToolCalls {
			var result any
			var err error
			switch call.Function.Name {
			case "prepare_schedule", "prepare_availability":
				if len(answer.ToolCalls) != 1 {
					err = bad("one_action_at_a_time")
					break
				}
				var op string
				var command Command
				if call.Function.Name == "prepare_schedule" {
					op, command, err = assistantScheduleCommand(call.Function.Arguments, profile.Timezone, s.Now())
				} else {
					op, command, err = assistantAvailabilityCommand(call.Function.Arguments)
				}
				if err == nil {
					var action *AssistantAction
					action, err = s.prepareAssistantAction(ctx, profile, op, command)
					if err == nil {
						return AssistantReply{Message: s.textFor(lang, "assistant_review"), Action: action}, nil
					}
				}
			default:
				result, err = s.assistantRead(ctx, profile.ID, call.Function)
			}
			if err != nil {
				var business *Error
				if !errors.As(err, &business) {
					return AssistantReply{}, err
				}
				result = map[string]string{"error": business.Code}
			}
			body, err := json.Marshal(result)
			if err != nil {
				return AssistantReply{}, err
			}
			if len(body) > 64*1024 {
				body = []byte(`{"error":"result_too_large","hint":"narrow the calendar date range"}`)
			}
			messages = append(messages, assistantMessage{Role: "tool", ToolCallID: call.ID, Content: string(body)})
		}
	}
	return AssistantReply{}, &Error{"assistant_tool_limit", 422}
}
