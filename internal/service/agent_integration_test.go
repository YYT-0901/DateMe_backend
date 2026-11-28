package service

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func testAgentTransactions(t *testing.T, f *fixture) {
	ctx := context.Background()
	s := f.s
	a, b := f.u[0].ID, f.u[1].ID
	c := f.command(1, "13:30")
	key := id()

	var results [2]AgentWriteResult
	var replay [2]bool
	var errs [2]error
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() { results[i], replay[i], errs[i] = s.ApplyAgentWrite(ctx, a, "bookings", key, c) })
	}
	wg.Wait()
	for _, err := range errs {
		must(t, err)
	}
	if results[0] != results[1] || results[0].ID == "" || replay[0] == replay[1] {
		t.Fatal("concurrent requests did not share one committed result")
	}

	id1 := results[0].ID
	conflict := c
	conflict.Title = "Changed request"
	_, _, err := s.ApplyAgentWrite(ctx, a, "bookings", key, conflict)
	wantCode(t, err, "idempotency_conflict")

	other := f.book(2, 0, "13:30")
	var c1, c2 error
	wg.Go(func() { _, _, c1 = s.ApplyAgentWrite(ctx, b, "bookings/reply", id(), Command{ID: id1, Accept: true}) })
	wg.Go(func() {
		_, _, c2 = s.ApplyAgentWrite(ctx, a, "bookings/reply", id(), Command{ID: other.ID, Accept: true})
	})
	wg.Wait()
	if (c1 == nil) == (c2 == nil) {
		t.Fatalf("expected only one cross-role confirmation, got %v and %v", c1, c2)
	}
	var count int64
	must(t, s.DB.Model(&Notice{}).Where("booking_id = ?", id1).Count(&count).Error)
	if count != 4 {
		t.Fatalf("submission plus final status should emit two notices per event, got %d", count)
	}

	invalid := Command{Title: "Rejected", Start: c.Start, End: c.End, DetailUsers: []string{id()}}
	// Use an unrelated date so the service reaches grant validation after inserting the activity.
	invalid.Start = "2030-06-05T13:30:00+08:00"
	invalid.End = "2030-06-05T14:30:00+08:00"
	rejectedKey := id()
	_, replayed, err := s.ApplyAgentWrite(ctx, a, "activities", rejectedKey, invalid)
	wantCode(t, err, "forbidden")
	if replayed {
		t.Fatal("first rejection was marked as a replay")
	}
	_, replayed, err = s.ApplyAgentWrite(ctx, a, "activities", rejectedKey, invalid)
	wantCode(t, err, "forbidden")
	if !replayed {
		t.Fatal("terminal rejection was not replayed")
	}
	must(t, s.DB.Model(&Activity{}).Where("owner_id = ? AND title = ?", a, invalid.Title).Count(&count).Error)
	if count != 0 {
		t.Fatal("rejected activity survived savepoint rollback")
	}
}

func testAgentTokens(t *testing.T, f *fixture) {
	ctx := context.Background()
	s := f.s
	u := f.u[0]
	session := Session{UserID: u.ID, ID: randomToken(32)}
	now := s.Now()
	issue := func(code string) CreateTokenInput {
		v := Verification{ID: randomToken(32), Email: u.Email, Purpose: tokenOTP,
			CreatedAt: now, ExpiresAt: now.Add(time.Minute)}
		v.CodeHash = s.boundCodeHash(v, code, session.ID)
		must(t, s.DB.Create(&v).Error)
		return CreateTokenInput{"Fixture token", []string{"calendar:read"}, 1, v.ID, code, true}
	}

	first := issue("302555")
	_, _, err := s.CreateAccessToken(ctx, Session{UserID: u.ID, ID: randomToken(32)}, first)
	wantCode(t, err, "invalid_code")
	info, secret, err := s.CreateAccessToken(ctx, session, first)
	must(t, err)
	_, _, err = s.CreateAccessToken(ctx, session, first)
	wantCode(t, err, "invalid_code")
	second, other, err := s.CreateAccessToken(ctx, session, issue("302556"))
	must(t, err)
	token, err := s.AuthenticateAccess(ctx, secret)
	must(t, err)
	if token.OwnerID != u.ID || token.Verifier == secret || !strings.HasPrefix(secret, info.Prefix) ||
		!token.HasScope("calendar:read") || token.HasScope("bookings:write") {
		t.Fatal("credential identity, storage, or scopes are incorrect")
	}
	must(t, s.RecordAccess(ctx, token, AccessTokenEvent{Method: "GET", Result: "ok", RequestID: id()}))
	events, err := s.TokenEvents(ctx, u.ID, token.ID)
	must(t, err)
	if len(events) != 2 {
		t.Fatal("missing lifecycle or request audit record")
	}
	_, err = s.TokenEvents(ctx, f.u[1].ID, token.ID)
	wantCode(t, err, "not_found")
	must(t, s.RevokeAccessToken(ctx, u.ID, info.ID))
	must(t, s.RevokeAccessToken(ctx, u.ID, info.ID))
	_, err = s.AuthenticateAccess(ctx, secret)
	wantCode(t, err, "invalid_token")
	_, err = s.AuthenticateAccess(ctx, other)
	must(t, err)
	var count int64
	must(t, s.DB.Model(&Notice{}).Where("to_id = ? AND booking_id IS NULL", u.ID).Count(&count).Error)
	if count != 3 {
		t.Fatalf("want three lifecycle notifications, got %d", count)
	}
	s.Now = func() time.Time { return second.ExpiresAt }
	_, err = s.AuthenticateAccess(ctx, other)
	wantCode(t, err, "invalid_token")
}
