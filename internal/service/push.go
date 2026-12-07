package service

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"dateme/internal/config"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	fcmScope            = "https://www.googleapis.com/auth/firebase.messaging"
	fcmAndroidChannelID = "dateme_messages"
	maxPushDevicesUser  = 20
)

type fcmSender struct {
	projectID   string
	clientEmail string
	privateKey  *rsa.PrivateKey
	tokenURL    string
	apiBaseURL  string
	httpClient  *http.Client
	now         func() time.Time

	mu          sync.Mutex
	accessToken string
	expiresAt   time.Time
}

func newFCMSender(c config.Config, now func() time.Time) *fcmSender {
	if !c.FCMEnabled() {
		return nil
	}
	key, err := config.ParseRSAPrivateKeyPEM(c.FCMPrivateKey)
	if err != nil {
		return nil
	}
	tokenURL := c.FCMTokenURL
	if tokenURL == "" {
		tokenURL = "https://oauth2.googleapis.com/token"
	}
	apiBase := strings.TrimRight(c.FCMAPIBaseURL, "/")
	if apiBase == "" {
		apiBase = "https://fcm.googleapis.com"
	}
	return &fcmSender{
		projectID:   c.FCMProjectID,
		clientEmail: c.FCMClientEmail,
		privateKey:  key,
		tokenURL:    tokenURL,
		apiBaseURL:  apiBase,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		now: now,
	}
}

func (f *fcmSender) signJWT(issuedAt time.Time) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"iss":   f.clientEmail,
		"scope": fcmScope,
		"aud":   f.tokenURL,
		"iat":   issuedAt.Unix(),
		"exp":   issuedAt.Add(time.Hour).Unix(),
	})
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	hash := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.privateKey, crypto.SHA256, hash[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func (f *fcmSender) accessTokenFor(ctx context.Context, forceRefresh bool) (string, error) {
	now := f.now()
	f.mu.Lock()
	if !forceRefresh && f.accessToken != "" && now.Before(f.expiresAt.Add(-5*time.Minute)) {
		tok := f.accessToken
		f.mu.Unlock()
		return tok, nil
	}
	f.mu.Unlock()

	assertion, err := f.signJWT(now)
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {assertion},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("fcm_oauth_failed")
	}
	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil || tokenResp.AccessToken == "" {
		return "", errors.New("fcm_oauth_invalid_response")
	}
	ttl := time.Duration(tokenResp.ExpiresIn) * time.Second
	if ttl < time.Minute {
		ttl = 10 * time.Minute
	}
	f.mu.Lock()
	f.accessToken = tokenResp.AccessToken
	f.expiresAt = now.Add(ttl)
	f.mu.Unlock()
	return tokenResp.AccessToken, nil
}

func (f *fcmSender) send(ctx context.Context, device PushDevice, task PushTask) (invalidToken bool, err error) {
	payload, err := buildFCMPayload(device.Token, task)
	if err != nil {
		return false, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		token, err := f.accessTokenFor(ctx, attempt > 0)
		if err != nil {
			return false, err
		}
		endpoint := f.apiBaseURL + "/v1/projects/" + url.PathEscape(f.projectID) + "/messages:send"
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return false, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("Accept", "application/json")

		resp, err := f.httpClient.Do(req)
		if err != nil {
			return false, err
		}
		respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		resp.Body.Close()
		if readErr != nil {
			return false, readErr
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return false, nil
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			continue
		}
		if isFCMInvalidToken(resp.StatusCode, respBody) {
			return true, nil
		}
		return false, errors.New("fcm_delivery_failed")
	}
	return false, errors.New("fcm_delivery_failed")
}

func buildFCMPayload(token string, task PushTask) ([]byte, error) {
	route := task.Route
	if route == "" {
		route = "messages"
	}
	data := map[string]string{
		"event": task.Event,
		"route": route,
	}
	tag := task.ID
	if task.NoticeID != nil && *task.NoticeID != "" {
		data["id"] = *task.NoticeID
		tag = *task.NoticeID
	}
	if task.BookingID != nil && *task.BookingID != "" {
		data["bookingId"] = *task.BookingID
	}
	if task.InvitationID != nil && *task.InvitationID != "" {
		data["invitationId"] = *task.InvitationID
	}
	androidNotif := map[string]any{
		"channel_id": fcmAndroidChannelID,
		"tag":        tag,
	}
	msg := map[string]any{
		"message": map[string]any{
			"token": token,
			"notification": map[string]string{
				"title": task.Title,
				"body":  task.Body,
			},
			"data": data,
			"android": map[string]any{
				"priority":     "HIGH",
				"notification": androidNotif,
			},
			"apns": map[string]any{
				"headers": map[string]string{
					"apns-priority": "10",
				},
				"payload": map[string]any{
					"aps": map[string]any{
						"sound": "default",
					},
				},
			},
		},
	}
	return json.Marshal(msg)
}

func isFCMInvalidToken(status int, body []byte) bool {
	if status == http.StatusNotFound {
		return true
	}
	var parsed struct {
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return false
	}
	for _, d := range parsed.Error.Details {
		if d.ErrorCode == "UNREGISTERED" {
			return true
		}
	}
	if parsed.Error.Status == "NOT_FOUND" {
		return true
	}
	if status == http.StatusBadRequest && parsed.Error.Status == "INVALID_ARGUMENT" &&
		strings.Contains(strings.ToLower(parsed.Error.Message), "registration token") {
		return true
	}
	return false
}

func (s *Service) FCMEnabled() bool {
	return s.fcm != nil
}

func validPushToken(token string) bool {
	if len(token) == 0 || len(token) > 512 {
		return false
	}
	for i := 0; i < len(token); i++ {
		if token[i] <= 0x20 || token[i] >= 0x7F {
			return false
		}
	}
	return true
}

func (s *Service) registerPushDevice(ctx context.Context, user string, c Command) error {
	platform := strings.ToLower(strings.TrimSpace(c.Platform))
	if platform != "android" && platform != "ios" {
		return bad("invalid_request")
	}
	token := strings.TrimSpace(c.Token)
	if !validPushToken(token) {
		return bad("invalid_request")
	}
	tokenHash := digest(token)
	now := s.Now()
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		row := PushDevice{
			ID:        id(),
			UserID:    user,
			Platform:  platform,
			TokenHash: tokenHash,
			Token:     token,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "token_hash"}},
			DoUpdates: clause.AssignmentColumns([]string{"user_id", "platform", "token", "updated_at"}),
		}).Create(&row).Error; err != nil {
			return err
		}
		var devices []PushDevice
		if err := tx.Select("id").Where("user_id = ?", user).Order("updated_at DESC, id DESC").Find(&devices).Error; err != nil {
			return err
		}
		if len(devices) > maxPushDevicesUser {
			staleIDs := make([]string, 0, len(devices)-maxPushDevicesUser)
			for _, d := range devices[maxPushDevicesUser:] {
				staleIDs = append(staleIDs, d.ID)
			}
			if err := tx.Where("id IN ?", staleIDs).Delete(&PushDevice{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) unregisterPushDevice(ctx context.Context, user string, c Command) error {
	token := strings.TrimSpace(c.Token)
	if !validPushToken(token) {
		return bad("invalid_request")
	}
	return s.DB.WithContext(ctx).
		Where(&PushDevice{UserID: user, TokenHash: digest(token)}).
		Delete(&PushDevice{}).Error
}

func (s *Service) queuePush(tx *gorm.DB, userID, event, title, body, route string, bookingID, invitationID, noticeID *string) error {
	if !s.FCMEnabled() || userID == "" {
		return nil
	}
	now := s.Now()
	task := PushTask{
		ID:           id(),
		UserID:       userID,
		Event:        event,
		Title:        title,
		Body:         body,
		Route:        route,
		BookingID:    bookingID,
		InvitationID: invitationID,
		NoticeID:     noticeID,
		State:        "pending",
		NextAt:       now,
		CreatedAt:    now,
	}
	return tx.Create(&task).Error
}

func (s *Service) ProcessPush(ctx context.Context) (bool, error) {
	if !s.FCMEnabled() {
		return false, nil
	}
	var job PushTask
	var devices []PushDevice
	found := false

	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("((state IN ? AND attempts < 5 AND next_at <= ?) OR (state = ? AND lease_until < ?))",
				[]string{"pending", "failed"}, s.Now(), "sending", s.Now()).
			Order("created_at, id").Take(&job).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true

		var user User
		if err := tx.Select("id", "system_notifications").Where(&User{ID: job.UserID}).Take(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				job.State = "skipped"
				return tx.Model(&job).Select("state", "body", "lease_until").Updates(&PushTask{State: "skipped", Body: "", LeaseUntil: nil}).Error
			}
			return err
		}
		if !user.SystemNotifications {
			job.State = "skipped"
			return tx.Model(&job).Select("state", "body", "lease_until").Updates(&PushTask{State: "skipped", Body: "", LeaseUntil: nil}).Error
		}
		if err := tx.Where(&PushDevice{UserID: job.UserID}).Find(&devices).Error; err != nil {
			return err
		}
		if len(devices) == 0 {
			job.State = "skipped"
			return tx.Model(&job).Select("state", "body", "lease_until").Updates(&PushTask{State: "skipped", Body: "", LeaseUntil: nil}).Error
		}

		lease := s.Now().Add(time.Minute)
		job.State = "sending"
		job.Attempts++
		job.LeaseUntil = &lease
		return tx.Model(&job).Select("state", "attempts", "lease_until").Updates(&job).Error
	})
	if err != nil || !found || job.State != "sending" {
		return found, err
	}

	var deliveryErr error
	var staleDeviceIDs []string
	for _, device := range devices {
		invalid, sendErr := s.fcm.send(ctx, device, job)
		if invalid {
			staleDeviceIDs = append(staleDeviceIDs, device.ID)
			continue
		}
		if sendErr != nil {
			deliveryErr = sendErr
		}
	}
	if len(staleDeviceIDs) > 0 {
		_ = s.DB.WithContext(ctx).Where("id IN ?", staleDeviceIDs).Delete(&PushDevice{}).Error
	}

	update := PushTask{State: "sent", Body: "", LeaseUntil: nil, NextAt: s.Now()}
	if deliveryErr != nil {
		update.State = "failed"
		update.Body = job.Body
		update.LastError = "fcm_delivery_failed"
		update.NextAt = s.Now().Add(time.Duration(1<<min(job.Attempts, 5)) * 15 * time.Second)
	}
	result := s.DB.WithContext(ctx).
		Model(&PushTask{ID: job.ID}).
		Where("state = ? AND attempts = ?", "sending", job.Attempts).
		Select("state", "body", "lease_until", "last_error", "next_at").
		Updates(&update)
	return true, result.Error
}
