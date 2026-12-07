package service

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dateme/internal/config"
)

func generateTestFCMKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return key, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func TestFCMSenderOAuthSendAndUnregisteredCleanup(t *testing.T) {
	privKey, pemText := generateTestFCMKey(t)
	var tokenCalls atomic.Int32
	var fcmCalls atomic.Int32
	var capturedAuth string
	var capturedBody map[string]any

	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenCalls.Add(1)
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
			w.WriteHeader(400)
			return
		}
		assertion := r.FormValue("assertion")
		parts := strings.Split(assertion, ".")
		if len(parts) != 3 {
			t.Errorf("invalid JWT assertion")
			w.WriteHeader(400)
			return
		}
		sig, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil {
			t.Errorf("decode sig: %v", err)
			w.WriteHeader(400)
			return
		}
		sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		if err := rsa.VerifyPKCS1v15(&privKey.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
			t.Errorf("JWT RS256 signature verification failed: %v", err)
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "mock-fcm-access-token",
			"expires_in":   3600,
		})
	}))
	defer oauthSrv.Close()

	fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := fcmCalls.Add(1)
		if r.URL.Path != "/v1/projects/dateme-test/messages:send" {
			t.Errorf("unexpected FCM path: %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		capturedAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
			t.Errorf("decode FCM payload: %v", err)
			w.WriteHeader(400)
			return
		}
		if n == 2 {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/dateme-test/messages/msg-1"}`))
	}))
	defer fcmSrv.Close()

	now := time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)
	sender := newFCMSender(config.Config{
		FCMProjectID:   "dateme-test",
		FCMClientEmail: "fcm@dateme-test.iam.gserviceaccount.com",
		FCMPrivateKey:  pemText,
		FCMTokenURL:    oauthSrv.URL,
		FCMAPIBaseURL:  fcmSrv.URL,
	}, func() time.Time { return now })
	if sender == nil {
		t.Fatal("expected fcmSender to initialize")
	}

	noticeID := "notice-123"
	bookingID := "booking-456"
	task := PushTask{
		ID:        "task-1",
		UserID:    "user-1",
		Event:     "submitted",
		Title:     "Alice提交了一个预约请求",
		Body:      "喝咖啡 · 2026-12-08 14:00 至 15:00",
		Route:     "bookings",
		BookingID: &bookingID,
		NoticeID:  &noticeID,
	}

	// 1. First send exchanges JWT and delivers payload with android tag = noticeID.
	invalid, err := sender.send(context.Background(), PushDevice{Token: "fcm-token-1", Platform: "android"}, task)
	if err != nil || invalid {
		t.Fatalf("unexpected send result: invalid=%v err=%v", invalid, err)
	}
	if capturedAuth != "Bearer mock-fcm-access-token" {
		t.Fatalf("unexpected Authorization header: %q", capturedAuth)
	}
	msg := capturedBody["message"].(map[string]any)
	android := msg["android"].(map[string]any)
	androidNotif := android["notification"].(map[string]any)
	if androidNotif["channel_id"] != fcmAndroidChannelID || androidNotif["tag"] != noticeID {
		t.Fatalf("unexpected android notification fields: %#v", androidNotif)
	}
	data := msg["data"].(map[string]any)
	if data["bookingId"] != bookingID || data["route"] != "bookings" || data["id"] != noticeID {
		t.Fatalf("unexpected data payload: %#v", data)
	}

	// 2. Second send reuses cached OAuth2 token and recognizes UNREGISTERED token.
	invalid, err = sender.send(context.Background(), PushDevice{Token: "fcm-token-stale", Platform: "android"}, task)
	if err != nil || !invalid {
		t.Fatalf("expected invalidToken=true for UNREGISTERED, got invalid=%v err=%v", invalid, err)
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("expected OAuth2 token to be cached (1 call), got %d", tokenCalls.Load())
	}
}
