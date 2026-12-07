package service

import (
	"context"
	"sync"
	"time"

	"gorm.io/gorm"
)

const (
	wsTicketTTL     = 30 * time.Second
	maxWSTickets    = 4096
	clientQueueSize = 64
)

// RealtimeEvent is pushed to connected app clients over WebSocket after a
// database transaction commits.
type RealtimeEvent struct {
	Type         string   `json:"type"`
	Event        string   `json:"event"`
	ID           string   `json:"id,omitempty"`
	Title        string   `json:"title,omitempty"`
	Body         string   `json:"body,omitempty"`
	BookingID    string   `json:"bookingId,omitempty"`
	InvitationID string   `json:"invitationId,omitempty"`
	Route        string   `json:"route,omitempty"`
	Notify       bool     `json:"notify"`
	Scopes       []string `json:"scopes,omitempty"`
	At           string   `json:"at"`
}

type queuedEvent struct {
	userID string
	event  RealtimeEvent
}

type eventCollector struct {
	items []queuedEvent
}

type eventCollectorKey struct{}

type wsTicket struct {
	sessionID string
	userID    string
	expiresAt time.Time
}

type realtimeClient struct {
	userID    string
	sessionID string
	events    chan RealtimeEvent
	closed    chan struct{}
	closeOnce sync.Once
}

func (c *realtimeClient) signalClose() {
	c.closeOnce.Do(func() {
		close(c.closed)
	})
}

// RealtimeHub manages in-process WebSocket subscribers and short-lived
// single-use WebSocket authentication tickets.
type RealtimeHub struct {
	mu          sync.Mutex
	now         func() time.Time
	subscribers map[string]map[*realtimeClient]struct{}
	sessions    map[string]map[*realtimeClient]struct{}
	tickets     map[string]wsTicket
}

func NewRealtimeHub(now func() time.Time) *RealtimeHub {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &RealtimeHub{
		now:         now,
		subscribers: map[string]map[*realtimeClient]struct{}{},
		sessions:    map[string]map[*realtimeClient]struct{}{},
		tickets:     map[string]wsTicket{},
	}
}

func (h *RealtimeHub) Subscribe(userID, sessionID string) (<-chan RealtimeEvent, <-chan struct{}, func()) {
	client := &realtimeClient{
		userID:    userID,
		sessionID: sessionID,
		events:    make(chan RealtimeEvent, clientQueueSize),
		closed:    make(chan struct{}),
	}
	h.mu.Lock()
	if h.subscribers[userID] == nil {
		h.subscribers[userID] = map[*realtimeClient]struct{}{}
	}
	h.subscribers[userID][client] = struct{}{}
	if sessionID != "" {
		if h.sessions[sessionID] == nil {
			h.sessions[sessionID] = map[*realtimeClient]struct{}{}
		}
		h.sessions[sessionID][client] = struct{}{}
	}
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			h.removeLocked(client)
			h.mu.Unlock()
			client.signalClose()
		})
	}
	return client.events, client.closed, cancel
}

func (h *RealtimeHub) removeLocked(client *realtimeClient) {
	if set := h.subscribers[client.userID]; set != nil {
		delete(set, client)
		if len(set) == 0 {
			delete(h.subscribers, client.userID)
		}
	}
	if client.sessionID != "" {
		if set := h.sessions[client.sessionID]; set != nil {
			delete(set, client)
			if len(set) == 0 {
				delete(h.sessions, client.sessionID)
			}
		}
	}
}

func (h *RealtimeHub) Publish(userID string, event RealtimeEvent) {
	if h == nil || userID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for client := range h.subscribers[userID] {
		select {
		case client.events <- event:
		default:
		}
	}
}

func (h *RealtimeHub) DisconnectSession(sessionID string) {
	if h == nil || sessionID == "" {
		return
	}
	h.mu.Lock()
	clients := make([]*realtimeClient, 0, len(h.sessions[sessionID]))
	for client := range h.sessions[sessionID] {
		clients = append(clients, client)
		h.removeLocked(client)
	}
	for token, entry := range h.tickets {
		if entry.sessionID == sessionID {
			delete(h.tickets, token)
		}
	}
	h.mu.Unlock()
	for _, client := range clients {
		client.signalClose()
	}
}

func (h *RealtimeHub) CloseAll() {
	if h == nil {
		return
	}
	h.mu.Lock()
	clients := []*realtimeClient{}
	for _, set := range h.subscribers {
		for client := range set {
			clients = append(clients, client)
		}
	}
	h.subscribers = map[string]map[*realtimeClient]struct{}{}
	h.sessions = map[string]map[*realtimeClient]struct{}{}
	h.tickets = map[string]wsTicket{}
	h.mu.Unlock()
	for _, client := range clients {
		client.signalClose()
	}
}

func (h *RealtimeHub) IssueTicket(session Session) string {
	now := h.now()
	ticket := randomToken(32)
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, entry := range h.tickets {
		if !now.Before(entry.expiresAt) {
			delete(h.tickets, k)
		}
	}
	if len(h.tickets) >= maxWSTickets {
		for k := range h.tickets {
			delete(h.tickets, k)
			if len(h.tickets) < maxWSTickets {
				break
			}
		}
	}
	h.tickets[ticket] = wsTicket{
		sessionID: session.ID,
		userID:    session.UserID,
		expiresAt: now.Add(wsTicketTTL),
	}
	return ticket
}

func (h *RealtimeHub) ConsumeTicket(ticket string) (string, string, bool) {
	if h == nil || len(ticket) != 64 {
		return "", "", false
	}
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.tickets[ticket]
	if !ok {
		return "", "", false
	}
	delete(h.tickets, ticket)
	if !now.Before(entry.expiresAt) {
		return "", "", false
	}
	return entry.sessionID, entry.userID, true
}

func (s *Service) IssueWSTicket(session Session) string {
	return s.Realtime.IssueTicket(session)
}

func (s *Service) AuthenticateWSTicket(ctx context.Context, ticket string) (Session, error) {
	sessionID, userID, ok := s.Realtime.ConsumeTicket(ticket)
	if !ok {
		return Session{}, &Error{"unauthenticated", 401}
	}
	var session Session
	err := s.DB.WithContext(ctx).
		Where(&Session{ID: sessionID, UserID: userID}).
		Where("expires_at > ?", s.Now()).
		Take(&session).Error
	if err != nil {
		return Session{}, &Error{"unauthenticated", 401}
	}
	return session, nil
}

func (s *Service) queueEvent(tx *gorm.DB, userID string, event RealtimeEvent) {
	if s.Realtime == nil || userID == "" {
		return
	}
	if event.At == "" {
		event.At = instant(s.Now())
	}
	if tx != nil && tx.Statement != nil && tx.Statement.Context != nil {
		if collector, ok := tx.Statement.Context.Value(eventCollectorKey{}).(*eventCollector); ok && collector != nil {
			collector.items = append(collector.items, queuedEvent{userID: userID, event: event})
			return
		}
	}
	s.Realtime.Publish(userID, event)
}

func (s *Service) queueSync(tx *gorm.DB, userID, event string, scopes ...string) {
	s.queueEvent(tx, userID, RealtimeEvent{
		Type:   "sync",
		Event:  event,
		Notify: false,
		Scopes: scopes,
		At:     instant(s.Now()),
	})
}

func (s *Service) flushEvents(items []queuedEvent) {
	if s.Realtime == nil {
		return
	}
	for _, item := range items {
		s.Realtime.Publish(item.userID, item.event)
	}
}
