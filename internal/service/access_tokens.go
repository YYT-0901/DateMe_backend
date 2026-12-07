package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
)

const (
	AgentVersion = "v1"
	tokenPrefix  = "dm_live_"
	tokenOTP     = "ai-token"
)

func AccessScopes() []string {
	return []string{"profile:read", "friends:read", "calendar:read", "bookings:read",
		"notifications:read", "notifications:write", "activities:write", "availability:write",
		"bookings:write", "bookings:respond"}
}

type AccessToken struct {
	ID, OwnerID, Name, Scopes, Verifier string
	CreatedAt, ExpiresAt                time.Time
	RevokedAt, LastUsedAt               *time.Time
	LastVersion                         string
}

func (t AccessToken) HasScope(scope string) bool {
	return scope == "" || slices.Contains(strings.Split(t.Scopes, ","), scope)
}

type TokenInfo struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Prefix      string     `json:"prefix"`
	Scopes      []string   `json:"scopes"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	LastVersion string     `json:"last_version,omitempty"`
}

func (t AccessToken) Info(now time.Time) TokenInfo {
	status := "active"
	if t.RevokedAt != nil {
		status = "revoked"
	} else if !now.Before(t.ExpiresAt) {
		status = "expired"
	}
	return TokenInfo{t.ID, t.Name, tokenPrefix + t.ID[:8], strings.Split(t.Scopes, ","),
		status, t.CreatedAt, t.ExpiresAt, t.RevokedAt, t.LastUsedAt, t.LastVersion}
}

type AccessTokenEvent struct {
	ID         string    `json:"-"`
	TokenID    string    `json:"-"`
	OwnerID    string    `json:"-"`
	CreatedAt  time.Time `json:"at"`
	Method     string    `json:"method"`
	Route      string    `json:"route"`
	Scope      string    `json:"scope"`
	Result     string    `json:"result"`
	RequestID  string    `json:"request_id"`
	DurationMS int64     `json:"duration_ms"`
}

type CreateTokenInput struct {
	Name          string   `json:"name"`
	Scopes        []string `json:"scopes"`
	ExpiresInDays int      `json:"expires_in_days"`
	Challenge     string   `json:"challenge"`
	Code          string   `json:"code"`
	Acknowledged  bool     `json:"acknowledged"`
}

func (s *Service) RequestTokenCode(ctx context.Context, session Session, ip string) (string, error) {
	var u User
	if err := s.DB.WithContext(ctx).Take(&u, &User{ID: session.UserID}).Error; err != nil {
		return "", notFound(err)
	}
	return s.sendCode(ctx, Command{Email: u.Email, Purpose: tokenOTP}, ip, session.ID)
}

func (s *Service) tokenVerifier(secret string) string {
	key := []byte(s.Config.AITokenSecret)
	if len(key) == 0 {
		derived := hmac.New(sha256.New, []byte(s.Config.AppSecret))
		derived.Write([]byte("dateme:ai-token-verifier:v1"))
		key = derived.Sum(nil)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(secret))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) CreateAccessToken(ctx context.Context, session Session, in CreateTokenInput) (TokenInfo, string, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 || strings.IndexFunc(in.Name, unicode.IsControl) != -1 ||
		in.ExpiresInDays < 1 || in.ExpiresInDays > 365 || !in.Acknowledged {
		return TokenInfo{}, "", bad("invalid_token_settings")
	}
	slices.Sort(in.Scopes)
	in.Scopes = slices.Compact(in.Scopes)
	if len(in.Scopes) == 0 {
		return TokenInfo{}, "", bad("invalid_scope")
	}
	for _, scope := range in.Scopes {
		if !slices.Contains(AccessScopes(), scope) {
			return TokenInfo{}, "", bad("invalid_scope")
		}
	}
	var u User
	if err := s.DB.WithContext(ctx).Take(&u, &User{ID: session.UserID}).Error; err != nil {
		return TokenInfo{}, "", notFound(err)
	}
	var token AccessToken
	var secret string
	err := s.consumeBoundCode(ctx, Command{Email: u.Email, Challenge: in.Challenge, Code: in.Code}, tokenOTP, session.ID, func(tx *gorm.DB) error {
		if err := lockUsers(tx, session.UserID); err != nil {
			return err
		}
		now := s.Now()
		var count int64
		if err := tx.Model(&AccessToken{}).Where("owner_id = ? AND revoked_at IS NULL AND expires_at > ?", u.ID, now).Count(&count).Error; err != nil {
			return err
		}
		if count >= 10 {
			return &Error{"token_limit", 409}
		}
		token = AccessToken{ID: id(), OwnerID: u.ID, Name: in.Name, Scopes: strings.Join(in.Scopes, ","),
			CreatedAt: now, ExpiresAt: now.Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour)}
		secret = tokenPrefix + token.ID + "." + randomToken(32)
		token.Verifier = s.tokenVerifier(secret)
		if err := tx.Create(&token).Error; err != nil {
			return err
		}
		return s.emitTokenEvent(tx, u, token, "created")
	})
	if err != nil {
		return TokenInfo{}, "", err
	}
	return token.Info(s.Now()), secret, nil
}

func (s *Service) AccessTokens(ctx context.Context, user string) ([]TokenInfo, error) {
	var rows []AccessToken
	if err := s.DB.WithContext(ctx).Omit("verifier").Where("owner_id = ?", user).Order("created_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	results := make([]TokenInfo, 0, len(rows))
	for _, row := range rows {
		results = append(results, row.Info(s.Now()))
	}
	return results, nil
}

func (s *Service) RevokeAccessToken(ctx context.Context, user, tokenID string) error {
	return s.transaction(ctx, func(tx *gorm.DB) error {
		now := s.Now()
		result := tx.Model(&AccessToken{}).Where("id = ? AND owner_id = ? AND revoked_at IS NULL", tokenID, user).
			Update("revoked_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			var token AccessToken
			return notFound(tx.Select("id").Take(&token, &AccessToken{ID: tokenID, OwnerID: user}).Error)
		}
		var u User
		if err := tx.Take(&u, &User{ID: user}).Error; err != nil {
			return err
		}
		return s.emitTokenEvent(tx, u, AccessToken{ID: tokenID, OwnerID: user}, "revoked")
	})
}

func (s *Service) emitTokenEvent(tx *gorm.DB, user User, token AccessToken, action string) error {
	event := AccessTokenEvent{ID: id(), TokenID: token.ID, OwnerID: user.ID, CreatedAt: s.Now(),
		Method: "POST", Route: "/api/ai/tokens", Result: action, RequestID: id()}
	if err := tx.Create(&event).Error; err != nil {
		return err
	}
	title := s.message("token_"+action, nil)
	body := s.message("token_security_body", nil)
	now := s.Now()
	task := MailTask{ID: id(), ToEmail: user.Email, Subject: title, Body: body, Kind: "token",
		RefID: token.ID, State: "pending", NextAt: now, CreatedAt: now}
	if err := tx.Create(&task).Error; err != nil {
		return err
	}
	mailID := task.ID
	notice := Notice{ID: id(), ToID: user.ID, Title: title, Body: body, MailID: &mailID, CreatedAt: now}
	if err := tx.Create(&notice).Error; err != nil {
		return err
	}
	ev := RealtimeEvent{
		Type:   "sync",
		Event:  "token_" + action,
		ID:     notice.ID,
		Route:  "messages",
		Notify: user.SystemNotifications,
		Scopes: []string{"home", "messages"},
		At:     instant(now),
	}
	if user.SystemNotifications {
		ev.Type = "notification"
		ev.Title = title
		ev.Body = body
		if err := s.queuePush(tx, user.ID, "token_"+action, title, body, "messages", nil, nil, &notice.ID); err != nil {
			return err
		}
	}
	s.queueEvent(tx, user.ID, ev)
	return nil
}

func (s *Service) TokenEvents(ctx context.Context, user, tokenID string) ([]AccessTokenEvent, error) {
	var token AccessToken
	db := s.DB.WithContext(ctx)
	if err := db.Select("id").Take(&token, &AccessToken{ID: tokenID, OwnerID: user}).Error; err != nil {
		return nil, notFound(err)
	}
	events := []AccessTokenEvent{}
	err := db.Where("token_id = ? AND owner_id = ?", tokenID, user).
		Order("created_at DESC, id DESC").Limit(100).Find(&events).Error
	return events, err
}

func (s *Service) AuthenticateAccess(ctx context.Context, secret string) (AccessToken, error) {
	invalid := &Error{"invalid_token", 401}
	parts := strings.Split(strings.TrimPrefix(secret, tokenPrefix), ".")
	if !strings.HasPrefix(secret, tokenPrefix) || len(parts) != 2 || !validHex(parts[0], 32) || !validHex(parts[1], 64) {
		return AccessToken{}, invalid
	}
	var token AccessToken
	err := s.DB.WithContext(ctx).Take(&token, &AccessToken{ID: parts[0]}).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return AccessToken{}, err
	}
	verifier := token.Verifier
	if verifier == "" {
		verifier = strings.Repeat("0", 64)
	}
	if !hmac.Equal([]byte(verifier), []byte(s.tokenVerifier(secret))) || token.RevokedAt != nil ||
		!s.Now().Before(token.ExpiresAt) {
		return AccessToken{}, invalid
	}
	return token, nil
}

func validHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

type AgentLimits struct {
	TokenRead      int `json:"token_read"`
	TokenWrite     int `json:"token_write"`
	OwnerRead      int `json:"owner_read"`
	OwnerWrite     int `json:"owner_write"`
	InvalidNetwork int `json:"invalid_network"`
	WindowSeconds  int `json:"window_seconds"`
}

func (s *Service) AgentLimits() AgentLimits {
	c := s.Config
	return AgentLimits{limit(c.AIReadLimit, 120), limit(c.AIWriteLimit, 30),
		limit(c.AIOwnerReadLimit, 240), limit(c.AIOwnerWriteLimit, 60),
		limit(c.AIInvalidLimit, 60), 60}
}

func limit(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

func (s *Service) LimitInvalidAccess(ctx context.Context, network string) error {
	return s.rateLimit(ctx, "agent:invalid:"+network, s.AgentLimits().InvalidNetwork, time.Minute, 0)
}

func (s *Service) LimitAgent(ctx context.Context, token AccessToken, write bool) error {
	limits := s.AgentLimits()
	mode, tokenLimit, ownerLimit := "read:", limits.TokenRead, limits.OwnerRead
	if write {
		mode, tokenLimit, ownerLimit = "write:", limits.TokenWrite, limits.OwnerWrite
	}
	if err := s.rateLimit(ctx, "agent:token:"+mode+token.ID, tokenLimit, time.Minute, 0); err != nil {
		return err
	}
	return s.rateLimit(ctx, "agent:owner:"+mode+token.OwnerID, ownerLimit, time.Minute, 0)
}

func (s *Service) RecordAccess(ctx context.Context, token AccessToken, event AccessTokenEvent) error {
	return s.transaction(ctx, func(tx *gorm.DB) error {
		event.ID, event.TokenID, event.OwnerID, event.CreatedAt = id(), token.ID, token.OwnerID, s.Now()
		if err := tx.Model(&AccessToken{ID: token.ID}).
			Where("last_used_at IS NULL OR last_used_at < ?", event.CreatedAt).
			Updates(map[string]any{"last_used_at": event.CreatedAt, "last_version": AgentVersion}).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
}
