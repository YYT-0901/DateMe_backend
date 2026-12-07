package service

import (
	"testing"
	"time"
)

func TestRealtimeHubTicketsAndDelivery(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC)
	hub := NewRealtimeHub(func() time.Time { return now })

	session := Session{ID: "sess-hash-1", UserID: "user-1"}
	ticket := hub.IssueTicket(session)
	if len(ticket) != 64 {
		t.Fatalf("expected 64-char hex ticket, got %d", len(ticket))
	}

	gotSession, gotUser, ok := hub.ConsumeTicket(ticket)
	if !ok || gotSession != session.ID || gotUser != session.UserID {
		t.Fatalf("unexpected consume result: ok=%v session=%q user=%q", ok, gotSession, gotUser)
	}
	// Single-use: second consume must fail.
	if _, _, ok := hub.ConsumeTicket(ticket); ok {
		t.Fatal("ticket was accepted twice")
	}

	// Expired ticket must fail.
	expired := hub.IssueTicket(session)
	now = now.Add(wsTicketTTL + time.Second)
	if _, _, ok := hub.ConsumeTicket(expired); ok {
		t.Fatal("expired ticket was accepted")
	}

	// Subscribe, publish, and session disconnect.
	ch, closed, cancel := hub.Subscribe("user-1", "sess-1")
	defer cancel()
	hub.Publish("user-1", RealtimeEvent{Type: "notification", Event: "confirmed", Notify: true})
	select {
	case ev := <-ch:
		if ev.Event != "confirmed" || !ev.Notify {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
	}

	hub.DisconnectSession("sess-1")
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("session disconnect did not close subscriber")
	}
}
