package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

type assistantDraft struct {
	User      string  `json:"user"`
	Operation string  `json:"operation"`
	Command   Command `json:"command"`
	Timezone  string  `json:"timezone"`
	Nonce     string  `json:"nonce"`
	Expires   int64   `json:"expires"`
}

type AssistantAction struct {
	Token     string  `json:"token"`
	Operation string  `json:"operation"`
	Command   Command `json:"command"`
	Timezone  string  `json:"timezone"`
	Friend    string  `json:"friend,omitempty"`
	Expires   string  `json:"expires"`
}

func (s *Service) assistantSignature(body string) []byte {
	h := hmac.New(sha256.New, []byte(s.Config.AppSecret))
	h.Write([]byte("dateme:assistant-action:v1\x00" + body))
	return h.Sum(nil)
}

func (s *Service) prepareAssistantAction(ctx context.Context, profile AgentProfile, op string, c Command) (*AssistantAction, error) {
	friend := ""
	if op == "bookings" {
		ok, err := isFriend(s.DB.WithContext(ctx), profile.ID, c.Owner)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, missing()
		}
		p, err := s.AgentProfile(ctx, c.Owner)
		if err != nil {
			return nil, err
		}
		friend = p.Name
	}
	draft := assistantDraft{User: profile.ID, Operation: op, Command: c, Timezone: profile.Timezone,
		Nonce: randomToken(16), Expires: s.Now().Add(15 * time.Minute).Unix()}
	body, err := json.Marshal(draft)
	if err != nil {
		return nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(body)
	token := encoded + "." + base64.RawURLEncoding.EncodeToString(s.assistantSignature(encoded))
	return &AssistantAction{Token: token, Operation: op, Command: c, Timezone: profile.Timezone,
		Friend: friend, Expires: time.Unix(draft.Expires, 0).UTC().Format(time.RFC3339)}, nil
}

func (s *Service) decodeAssistantAction(user, token string) (assistantDraft, error) {
	invalid := &Error{"assistant_action_expired", 409}
	if len(token) > 24000 {
		return assistantDraft{}, invalid
	}
	body, signature, ok := strings.Cut(token, ".")
	sig, err := base64.RawURLEncoding.DecodeString(signature)
	if !ok || err != nil || !hmac.Equal(sig, s.assistantSignature(body)) {
		return assistantDraft{}, invalid
	}
	decoded, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return assistantDraft{}, invalid
	}
	var draft assistantDraft
	if json.Unmarshal(decoded, &draft) != nil || draft.User != user || draft.Nonce == "" || s.Now().Unix() >= draft.Expires {
		return assistantDraft{}, invalid
	}
	switch draft.Operation {
	case "activities", "bookings", "availability/default", "availability":
	default:
		return assistantDraft{}, invalid
	}
	return draft, nil
}

func (s *Service) ConfirmAssistantAction(ctx context.Context, user, token string) (AgentWriteResult, bool, error) {
	draft, err := s.decodeAssistantAction(user, token)
	if err != nil {
		return AgentWriteResult{}, false, err
	}
	if err := s.AssistantLimit(ctx, user); err != nil {
		return AgentWriteResult{}, false, err
	}
	profile, err := s.AgentProfile(ctx, user)
	if err != nil {
		return AgentWriteResult{}, false, err
	}
	if profile.Timezone != draft.Timezone {
		return AgentWriteResult{}, false, stateChanged()
	}
	return s.ApplyAgentWrite(ctx, user, draft.Operation, "assistant:"+draft.Nonce, draft.Command)
}
