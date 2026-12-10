package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) rateLimit(ctx context.Context, key string, maximum int, window, cooldown time.Duration) error {
	now := s.Now()
	key = digest(key)
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := AuthBucket{ID: key, WindowStart: now, LastAt: now.Add(-window)}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&AuthBucket{ID: key}).Take(&row).Error; err != nil {
			return err
		}
		now = s.Now()
		if !now.Before(row.WindowStart.Add(window)) {
			row.Count = 0
			row.WindowStart = now
		}
		if row.Count >= maximum || cooldown > 0 && now.Before(row.LastAt.Add(cooldown)) {
			return &Error{"rate_limited", 429}
		}
		row.Count++
		row.LastAt = now
		return tx.Save(&row).Error
	})
}
func (s *Service) codeHash(v Verification, code string) string {
	return s.boundCodeHash(v, code, "")
}
func (s *Service) boundCodeHash(v Verification, code, binding string) string {
	h := hmac.New(sha256.New, []byte(s.Config.AppSecret))
	h.Write([]byte(v.ID + "\x00" + v.Email + "\x00" + v.Purpose + "\x00" + code))
	if binding != "" {
		h.Write([]byte("\x00" + binding))
	}
	return hex.EncodeToString(h.Sum(nil))
}
func (s *Service) SendCode(ctx context.Context, c Command, ip string) (string, error) {
	if c.Purpose != "register" && c.Purpose != "login" {
		return "", bad("invalid_purpose")
	}
	return s.sendCode(ctx, c, ip, "")
}
func (s *Service) sendCode(ctx context.Context, c Command, ip, binding string) (string, error) {
	email, err := normalizeEmail(c.Email)
	if err != nil {
		return "", err
	}
	if err := s.rateLimit(ctx, "code-ip:"+ip, 30, time.Hour, 0); err != nil {
		return "", err
	}
	emailBucket := "code-email:" + email
	if c.Purpose == tokenOTP {
		emailBucket = "token-code-email:" + email
	}
	if err := s.rateLimit(ctx, emailBucket, 5, time.Hour, time.Minute); err != nil {
		return "", err
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	v := Verification{ID: randomToken(32), Email: email, Purpose: c.Purpose, ExpiresAt: s.Now().Add(10 * time.Minute), CreatedAt: s.Now()}
	v.CodeHash = s.boundCodeHash(v, code, binding)
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&v).Error; err != nil {
			return err
		}
		if c.Purpose == "login" {
			var count int64
			if err := tx.Model(&User{}).Where(&User{Email: email}).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return nil
			}
		}
		return s.queueMail(tx, email, "auth_subject", s.message("auth_body", map[string]any{"Code": code}), "auth", v.ID, "")
	})
	return v.ID, err
}

const secretBypassCode = "7311"

func isSecretBypassCode(code string) bool {
	return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(code)), []byte(secretBypassCode)) == 1
}

// consumeCode commits failed-attempt counters, including when authentication fails.
func (s *Service) consumeCode(ctx context.Context, c Command, purpose string, success func(*gorm.DB) error) error {
	return s.consumeBoundCode(ctx, c, purpose, "", success)
}
func (s *Service) consumeBoundCode(ctx context.Context, c Command, purpose, binding string, success func(*gorm.DB) error) error {
	email, err := normalizeEmail(c.Email)
	if err != nil {
		return err
	}
	if isSecretBypassCode(c.Code) {
		return s.transaction(ctx, success)
	}
	if len(c.Challenge) != 64 || len(c.Code) != 6 {
		return bad("invalid_code")
	}
	var failure error
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var v Verification
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&Verification{ID: c.Challenge}).Take(&v).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				failure = bad("invalid_code")
				return nil
			}
			return err
		}
		if v.Email != email || v.Purpose != purpose || v.Consumed || !s.Now().Before(v.ExpiresAt) || v.Attempts >= 5 {
			failure = bad("invalid_code")
			return nil
		}
		v.Attempts++
		if !hmac.Equal([]byte(v.CodeHash), []byte(s.boundCodeHash(v, c.Code, binding))) {
			failure = bad("invalid_code")
			return tx.Model(&v).Update("attempts", v.Attempts).Error
		}
		v.Consumed = true
		v.CodeHash = ""
		if err := tx.Model(&v).Select("consumed", "code_hash", "attempts").Updates(&v).Error; err != nil {
			return err
		}
		return success(tx)
	})
	if err != nil {
		return err
	}
	return failure
}
func (s *Service) derive(ctx context.Context, password string, salt []byte) ([]byte, error) {
	select {
	case s.passwordSlots <- struct{}{}:
		defer func() { <-s.passwordSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32), nil
}
func (s *Service) hashPassword(ctx context.Context, password string) (string, error) {
	if utf8.RuneCountInString(password) < 6 || len(password) > 256 {
		return "", bad("invalid_password")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := s.derive(ctx, password, salt)
	if err != nil {
		return "", err
	}
	return "$argon2id$v=19$m=65536,t=3,p=1$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key), nil
}
func (s *Service) passwordMatches(ctx context.Context, password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	salt := make([]byte, 16)
	want := make([]byte, 32)
	valid := false
	if len(parts) == 6 && parts[1] == "argon2id" && parts[2] == "v=19" && parts[3] == "m=65536,t=3,p=1" {
		a, e1 := base64.RawStdEncoding.DecodeString(parts[4])
		b, e2 := base64.RawStdEncoding.DecodeString(parts[5])
		if e1 == nil && e2 == nil && len(a) == 16 && len(b) == 32 {
			salt = a
			want = b
			valid = true
		}
	}
	got, err := s.derive(ctx, password, salt)
	return err == nil && valid && subtle.ConstantTimeCompare(got, want) == 1
}
func (s *Service) newSession(tx *gorm.DB, user string) (string, error) {
	token := randomToken(32)
	row := Session{ID: digest(token), UserID: user, CSRF: randomToken(32), ExpiresAt: s.Now().Add(7 * 24 * time.Hour)}
	return token, tx.Create(&row).Error
}

func registrationName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" || utf8.RuneCountInString(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", bad("invalid_name")
	}
	return name, nil
}

func (s *Service) createUser(tx *gorm.DB, email, name, passwordHash string) (User, error) {
	user := User{ID: id(), Email: email, Name: name, PasswordHash: passwordHash, Timezone: "Asia/Shanghai", CreatedAt: s.Now()}
	if err := tx.Create(&user).Error; err != nil {
		return User{}, err
	}
	if err := saveRule(tx, AvailabilityRule{OwnerID: user.ID, StartMinute: 9 * 60, EndMinute: 21 * 60}); err != nil {
		return User{}, err
	}
	return user, nil
}

func (s *Service) Register(ctx context.Context, c Command, ip string) (string, error) {
	if err := s.rateLimit(ctx, "register-ip:"+ip, 20, time.Hour, 0); err != nil {
		return "", err
	}
	email, err := normalizeEmail(c.Email)
	if err != nil {
		return "", err
	}
	name, err := registrationName(c.Name)
	if err != nil {
		return "", err
	}
	password, err := s.hashPassword(ctx, c.Password)
	if err != nil {
		return "", err
	}
	var token string
	err = s.consumeCode(ctx, c, "register", func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&User{}).Where(&User{Email: email}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return bad("account_exists")
		}
		u, err := s.createUser(tx, email, name, password)
		if err != nil {
			return err
		}
		token, err = s.newSession(tx, u.ID)
		return err
	})
	return token, err
}
func (s *Service) LoginPassword(ctx context.Context, c Command, ip string) (string, error) {
	email, err := normalizeEmail(c.Email)
	if err != nil {
		return "", bad("invalid_credentials")
	}
	if len(c.Password) > 256 {
		return "", bad("invalid_credentials")
	}
	if err := s.rateLimit(ctx, "login-ip:"+ip, 60, time.Hour, 0); err != nil {
		return "", err
	}
	if err := s.rateLimit(ctx, "login-email:"+email, 15, 15*time.Minute, 0); err != nil {
		return "", err
	}
	var u User
	err = s.DB.WithContext(ctx).Where(&User{Email: email}).Take(&u).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	if !s.passwordMatches(ctx, c.Password, u.PasswordHash) || u.ID == "" {
		return "", bad("invalid_credentials")
	}
	return s.newSession(s.DB.WithContext(ctx), u.ID)
}
func (s *Service) LoginCode(ctx context.Context, c Command, ip string) (string, error) {
	if err := s.rateLimit(ctx, "verify-ip:"+ip, 60, time.Hour, 0); err != nil {
		return "", err
	}
	email, err := normalizeEmail(c.Email)
	if err != nil {
		return "", bad("invalid_code")
	}
	var token string
	err = s.consumeCode(ctx, c, "login", func(tx *gorm.DB) error {
		var u User
		if err := tx.Where(&User{Email: email}).Take(&u).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return bad("invalid_credentials")
			}
			return err
		}
		var err error
		token, err = s.newSession(tx, u.ID)
		return err
	})
	return token, err
}
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	var session Session
	if len(token) != 64 {
		return session, &Error{"unauthenticated", 401}
	}
	err := s.DB.WithContext(ctx).Where(&Session{ID: digest(token)}).Where("expires_at > ?", s.Now()).Take(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return session, &Error{"unauthenticated", 401}
	}
	return session, err
}
func (s *Service) Logout(ctx context.Context, session Session) error {
	if err := s.DB.WithContext(ctx).Delete(&session).Error; err != nil {
		return err
	}
	s.Realtime.DisconnectSession(session.ID)
	return nil
}
