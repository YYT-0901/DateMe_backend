package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"dateme/internal/config"
	"dateme/internal/service"
)

const agentBase = "/api/v1"

type agentCall struct {
	service *service.Service
	token   service.AccessToken
	request *http.Request
}

type agentRoute struct {
	method, path, scope, operation string
	read                           func(agentCall) (any, error)
	decode                         func(http.ResponseWriter, *http.Request) (service.Command, error)
	input                          reflect.Type
	output                         string
	queries                        []string
}

func agentRoutes() []agentRoute {
	return []agentRoute{
		{method: "GET", path: "/me", read: readMe, output: "Capabilities"},
		{method: "GET", path: "/friends", scope: "friends:read", read: listAgent("friends", (*service.Service).AgentFriends), output: "FriendPage", queries: []string{"cursor", "limit"}},
		{method: "GET", path: "/calendars/{user_id}", scope: "calendar:read", read: readCalendar, output: "Calendar", queries: []string{"from", "to"}},
		{method: "GET", path: "/bookings", scope: "bookings:read", read: listAgent("bookings", (*service.Service).AgentBookings), output: "BookingPage", queries: []string{"cursor", "limit", "status", "direction"}},
		{method: "GET", path: "/bookings/{booking_id}", scope: "bookings:read", read: readBooking, output: "BookingDetail"},
		{method: "GET", path: "/proposals", scope: "bookings:read", read: listAgent("proposals", (*service.Service).AgentProposals), output: "ProposalPage", queries: []string{"cursor", "limit"}},
		{method: "GET", path: "/notifications", scope: "notifications:read", read: listAgent("notifications", (*service.Service).AgentNotices), output: "NoticePage", queries: []string{"cursor", "limit"}},
		agentWrite("POST", "/activities", "activities:write", "activities", createActivityInput),
		agentWrite("PUT", "/activities/{activity_id}/visibility", "activities:write", "activities/visibility", visibilityInput),
		agentWrite("PUT", "/availability/default", "availability:write", "availability/default", defaultHoursInput),
		agentWrite("PUT", "/availability/dates/{day}", "availability:write", "availability", dateHoursInput),
		agentWrite("POST", "/bookings", "bookings:write", "bookings", createBookingInput),
		agentWrite("POST", "/bookings/{booking_id}/decision", "bookings:respond", "bookings/reply", bookingDecisionInput),
		agentWrite("POST", "/bookings/{booking_id}/withdraw", "bookings:write", "bookings/withdraw", withdrawalInput),
		agentWrite("POST", "/bookings/{booking_id}/proposals", "bookings:write", "proposals", proposalInput),
		agentWrite("POST", "/proposals/{proposal_id}/decision", "bookings:respond", "proposals/reply", proposalDecisionInput),
		agentWrite("POST", "/notifications/read", "notifications:write", "notifications/read", markNoticeInput),
	}
}

func newRequestID() string {
	var value [16]byte
	rand.Read(value[:])
	return hex.EncodeToString(value[:])
}

func agentFailure(code string, status int) *service.Error {
	return &service.Error{Code: code, Status: status}
}

func writeAgentError(w http.ResponseWriter, requestID string, status int, code string) {
	message := http.StatusText(status)
	if text, ok := map[string]string{
		"invalid_token":             "Supply a valid DateMe personal access token.",
		"insufficient_scope":        "The token does not grant the required permission.",
		"secure_transport_required": "Use the configured HTTPS origin for agent requests.",
		"state_changed":             "The resource changed before the operation was applied.",
		"idempotency_conflict":      "This idempotency key is already bound to a different request.",
		"invalid_idempotency_key":   "Supply an Idempotency-Key of 16 to 128 printable ASCII characters.",
		"invalid_time_range":        "Supply an increasing RFC 3339 range of at most 31 days.",
		"internal_error":            "DateMe could not complete the operation.",
	}[code]; ok {
		message = text
	}
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	jsonReply(w, status, map[string]any{"error": map[string]any{
		"code": code, "message": message, "request_id": requestID, "details": map[string]any{},
	}})
}

func agentTransport(r *http.Request, c config.Config) bool {
	if r.TLS != nil {
		return true
	}
	public, err := url.Parse(c.PublicURL)
	if err != nil {
		return false
	}
	peer, _ := netip.ParseAddr(ipAddress(r))
	if !peer.Unmap().IsLoopback() {
		return false
	}
	if public.Scheme == "https" {
		if !strings.EqualFold(r.Host, public.Host) {
			return false
		}
		if c.AITrustNgrokProxy {
			return lastForwardedValue(r.Header, "X-Forwarded-Proto") == "https"
		}
		return c.AITrustLoopbackProxy && len(r.Header.Values("X-Forwarded-Proto")) == 1 &&
			r.Header.Get("X-Forwarded-Proto") == "https"
	}
	host, _, _ := net.SplitHostPort(c.HTTPAddr)
	requestHost := (&url.URL{Host: r.Host}).Hostname()
	return public.Scheme == "http" && localHost(public.Hostname()) && localHost(host) && localHost(requestHost)
}

func lastForwardedValue(headers http.Header, name string) string {
	values := headers.Values(name)
	if len(values) == 0 {
		return ""
	}
	// ngrok appends its value after any client-supplied values.
	last := values[len(values)-1]
	return strings.TrimSpace(last[strings.LastIndexByte(last, ',')+1:])
}

func authNetwork(r *http.Request, c config.Config) string {
	peer, _ := netip.ParseAddr(ipAddress(r))
	if peer.Unmap().IsLoopback() {
		var client string
		switch {
		case c.AITrustNgrokProxy && r.TLS == nil:
			client = lastForwardedValue(r.Header, "X-Forwarded-For")
		case c.AITrustLoopbackProxy && len(r.Header.Values("X-Real-IP")) == 1:
			client = r.Header.Get("X-Real-IP")
		}
		if address, err := netip.ParseAddr(client); err == nil {
			peer = address
		}
	}
	peer = peer.Unmap()
	if peer.Is4() {
		return netip.PrefixFrom(peer, 24).Masked().String()
	}
	if peer.Is6() {
		return netip.PrefixFrom(peer, 64).Masked().String()
	}
	return "unknown"
}

func secretFrom(r *http.Request) string {
	if len(r.Header.Values("Authorization")) != 1 {
		return ""
	}
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || len(token) != 105 {
		return ""
	}
	return token
}

func registerAgentAPI(mux *http.ServeMux, s *service.Service) {
	for _, route := range agentRoutes() {
		mux.HandleFunc(route.method+" "+agentBase+route.path, func(w http.ResponseWriter, r *http.Request) {
			handleAgentRoute(w, r, s, route)
		})
	}
	mux.HandleFunc(agentBase+"/", func(w http.ResponseWriter, r *http.Request) {
		rid := newRequestID()
		w.Header().Set("X-Request-Id", rid)
		// ServeMux establishes path/method precedence for registered routes.
		for _, route := range agentRoutes() {
			pattern := agentBase + route.path
			if agentPathMatches(pattern, r.URL.Path) {
				w.Header().Add("Allow", route.method)
			}
		}
		if len(w.Header().Values("Allow")) != 0 {
			writeAgentError(w, rid, 405, "method_not_allowed")
			return
		}
		writeAgentError(w, rid, 404, "not_found")
	})
}

func agentPathMatches(pattern, path string) bool {
	parts, values := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(parts) != len(values) {
		return false
	}
	for i, part := range parts {
		if part != values[i] && !(strings.HasPrefix(part, "{") && values[i] != "") {
			return false
		}
	}
	return true
}

func handleAgentRoute(w http.ResponseWriter, r *http.Request, s *service.Service, route agentRoute) {
	start := time.Now()
	rid := newRequestID()
	w.Header().Set("X-Request-Id", rid)
	var token service.AccessToken
	var result string
	var status int
	defer func() {
		duration := time.Since(start)
		fields := []any{"api_version", service.AgentVersion, "method", route.method, "route", agentBase + route.path,
			"status", status, "code", result, "request_id", rid, "duration_ms", duration.Milliseconds()}
		if token.ID != "" {
			fields = append(fields, "token_id", token.ID)
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
			defer cancel()
			if err := s.RecordAccess(ctx, token, service.AccessTokenEvent{Method: route.method, Route: agentBase + route.path,
				Scope: route.scope, Result: result, RequestID: rid, DurationMS: duration.Milliseconds()}); err != nil {
				slog.Error("agent audit failed", "request_id", rid)
			}
		}
		slog.Info("agent API request", fields...)
	}()

	fail := func(err error) {
		var e *service.Error
		if errors.As(err, &e) {
			status, result = e.Status, e.Code
		} else {
			status, result = 500, "internal_error"
		}
		if status == 401 {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		writeAgentError(w, rid, status, result)
	}
	if s == nil {
		fail(agentFailure("backend_unavailable", 503))
		return
	}
	if !agentTransport(r, s.Config) {
		fail(agentFailure("secure_transport_required", 403))
		return
	}
	if r.Method != route.method {
		w.Header().Set("Allow", route.method)
		fail(agentFailure("method_not_allowed", 405))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	var err error
	token, err = s.AuthenticateAccess(ctx, secretFrom(r))
	if err != nil {
		var e *service.Error
		if errors.As(err, &e) && e.Status == 401 {
			if limitErr := s.LimitInvalidAccess(ctx, authNetwork(r, s.Config)); limitErr != nil {
				err = limitErr
			}
		}
		fail(err)
		return
	}
	if err := s.LimitAgent(ctx, token, route.decode != nil); err != nil {
		fail(err)
		return
	}
	if !token.HasScope(route.scope) {
		fail(agentFailure("insufficient_scope", 403))
		return
	}
	if err := validateAgentQuery(r, route.queries); err != nil {
		fail(err)
		return
	}
	var data any
	result = "ok"
	if route.read != nil {
		data, err = route.read(agentCall{s, token, r})
	} else {
		key := r.Header.Get("Idempotency-Key")
		if len(r.Header.Values("Idempotency-Key")) != 1 || !validAgentKey(key) {
			fail(agentFailure("invalid_idempotency_key", 400))
			return
		}
		var command service.Command
		command, err = route.decode(w, r)
		if err == nil {
			var replay bool
			data, replay, err = s.ApplyAgentWrite(ctx, token.OwnerID, route.operation, key, command)
			if replay {
				result = "replayed"
			}
		}
	}
	if err != nil {
		fail(err)
		return
	}
	status = 200
	jsonReply(w, status, map[string]any{"data": data, "request_id": rid})
}

func validAgentKey(key string) bool {
	if len(key) < 16 || len(key) > 128 {
		return false
	}
	for _, b := range []byte(key) {
		if b < 32 || b > 126 {
			return false
		}
	}
	return true
}

func validateAgentQuery(r *http.Request, allowed []string) error {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return agentFailure("invalid_query", 400)
	}
	for k, v := range values {
		found := false
		for _, name := range allowed {
			if name == k {
				found = true
				break
			}
		}
		if !found || len(v) != 1 {
			return agentFailure("invalid_query", 400)
		}
	}
	return nil
}

type agentCapabilities struct {
	Version   string                `json:"api_version"`
	Scopes    []string              `json:"scopes"`
	ExpiresAt time.Time             `json:"expires_at"`
	Limits    service.AgentLimits   `json:"rate_limits"`
	Profile   *service.AgentProfile `json:"profile,omitempty"`
}

func readMe(call agentCall) (any, error) {
	info := call.token.Info(call.service.Now())
	data := agentCapabilities{Version: service.AgentVersion, Scopes: info.Scopes,
		ExpiresAt: info.ExpiresAt, Limits: call.service.AgentLimits()}
	if call.token.HasScope("profile:read") {
		profile, err := call.service.AgentProfile(call.request.Context(), call.token.OwnerID)
		if err != nil {
			return nil, err
		}
		data.Profile = &profile
	}
	return data, nil
}

func readCalendar(call agentCall) (any, error) {
	q := call.request.URL.Query()
	from, e1 := time.Parse(time.RFC3339, q.Get("from"))
	to, e2 := time.Parse(time.RFC3339, q.Get("to"))
	if e1 != nil || e2 != nil {
		return nil, agentFailure("invalid_time_range", 400)
	}
	owner := call.request.PathValue("user_id")
	if owner == "me" {
		owner = call.token.OwnerID
	}
	return call.service.AgentCalendar(call.request.Context(), call.token.OwnerID, owner, from, to)
}

func readBooking(call agentCall) (any, error) {
	return call.service.AgentBooking(call.request.Context(), call.token.OwnerID, call.request.PathValue("booking_id"))
}

type agentListFunc func(*service.Service, context.Context, string, service.AgentPageOptions) (service.AgentPage, error)

func listAgent(name string, read agentListFunc) func(agentCall) (any, error) {
	return func(call agentCall) (any, error) {
		q := call.request.URL.Query()
		opts := service.AgentPageOptions{Limit: 50, Status: service.Status(q.Get("status")), Direction: q.Get("direction")}
		if q.Has("limit") {
			limit, err := strconv.Atoi(q.Get("limit"))
			if err != nil || limit < 1 || limit > 100 {
				return nil, agentFailure("invalid_limit", 400)
			}
			opts.Limit = limit
		}
		user := call.token.OwnerID
		cursorQuery := name + ":" + string(opts.Status) + ":" + opts.Direction
		if q.Has("cursor") {
			var err error
			opts.After, err = call.service.ParseAgentCursor(user, cursorQuery, q.Get("cursor"))
			if err != nil {
				return nil, err
			}
		}
		page, err := read(call.service, call.request.Context(), user, opts)
		if err == nil && page.NextCursor != "" {
			page.NextCursor = call.service.AgentCursor(user, cursorQuery, page.NextCursor)
		}
		return page, err
	}
}
