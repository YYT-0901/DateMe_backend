package httpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dateme/internal/config"
	"dateme/internal/service"
)

func TestWSAcceptKeyRFC6455Vector(t *testing.T) {
	// Official RFC 6455 section 1.3 test vector.
	got := wsAcceptKey("dGhlIHNhbXBsZSBub25jZQ==")
	want := "s3pPLMBiTxaQ9kYGzzhZRbK+xOo="
	if got != want {
		t.Fatalf("wsAcceptKey = %q, want %q", got, want)
	}
}

func TestWSEndpointsRequireAuth(t *testing.T) {
	h, err := New(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/ws", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/ws without backend: got %d", w.Code)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/ws/ticket", strings.NewReader("{}")))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("POST /api/ws/ticket without backend: got %d", w.Code)
	}
}

func writeMaskedClientFrame(w io.Writer, fin bool, opcode byte, payload []byte) error {
	var head [14]byte
	b0 := opcode & 0x0F
	if fin {
		b0 |= 0x80
	}
	head[0] = b0
	n := len(payload)
	idx := 2
	switch {
	case n < 126:
		head[1] = 0x80 | byte(n)
	case n <= 65535:
		head[1] = 0x80 | 126
		binary.BigEndian.PutUint16(head[2:4], uint16(n))
		idx = 4
	default:
		head[1] = 0x80 | 127
		binary.BigEndian.PutUint64(head[2:10], uint64(n))
		idx = 10
	}
	mask := [4]byte{0x37, 0xfa, 0x21, 0x3d}
	copy(head[idx:idx+4], mask[:])
	if _, err := w.Write(head[:idx+4]); err != nil {
		return err
	}
	masked := make([]byte, n)
	for i, b := range payload {
		masked[i] = b ^ mask[i%4]
	}
	_, err := w.Write(masked)
	return err
}

func readServerFrame(r *bufio.Reader) (byte, []byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	opcode := head[0] & 0x0F
	length := uint64(head[1] & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return opcode, payload, nil
}

func TestServeWSConnRealtimePingPongAndLogoutClose(t *testing.T) {
	s := service.New(nil, config.Config{}, nil)
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	rw := bufio.NewReadWriter(bufio.NewReader(serverConn), bufio.NewWriter(serverConn))
	done := make(chan struct{})
	go func() {
		defer close(done)
		serveWSConn(context.Background(), serverConn, rw, s, service.Session{ID: "sess-1", UserID: "user-1"})
	}()

	reader := bufio.NewReader(clientConn)
	_ = clientConn.SetDeadline(time.Now().Add(3 * time.Second))

	// 1. Receive initial connected frame.
	op, payload, err := readServerFrame(reader)
	if err != nil || op != wsOpText || !bytes.Contains(payload, []byte(`"connected"`)) {
		t.Fatalf("expected connected frame, got op=%d payload=%q err=%v", op, string(payload), err)
	}

	// 2. Send application-level JSON ping -> receive pong.
	if err := writeMaskedClientFrame(clientConn, true, wsOpText, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatal(err)
	}
	op, payload, err = readServerFrame(reader)
	if err != nil || op != wsOpText || !bytes.Contains(payload, []byte(`"pong"`)) {
		t.Fatalf("expected JSON pong frame, got op=%d payload=%q err=%v", op, string(payload), err)
	}

	// 3. Send RFC 6455 Ping -> receive RFC 6455 Pong with identical payload.
	if err := writeMaskedClientFrame(clientConn, true, wsOpPing, []byte("hi")); err != nil {
		t.Fatal(err)
	}
	op, payload, err = readServerFrame(reader)
	if err != nil || op != wsOpPong || string(payload) != "hi" {
		t.Fatalf("expected pong 'hi', got op=%d payload=%q err=%v", op, string(payload), err)
	}

	// 4. Publish realtime notification -> client receives JSON event.
	s.Realtime.Publish("user-1", service.RealtimeEvent{
		Type:      "notification",
		Event:     "submitted",
		ID:        "notice-1",
		Title:     "预约请求",
		Body:      "Alice提交了一个预约请求",
		BookingID: "booking-1",
		Route:     "bookings",
		Notify:    true,
		Scopes:    []string{"home", "bookings", "messages"},
	})
	op, payload, err = readServerFrame(reader)
	if err != nil || op != wsOpText {
		t.Fatalf("expected notification frame, got op=%d err=%v", op, err)
	}
	var got service.RealtimeEvent
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.Event != "submitted" || !got.Notify || got.BookingID != "booking-1" {
		t.Fatalf("unexpected notification payload: %+v", got)
	}

	// 5. DisconnectSession simulates logout -> server sends close frame and exits.
	s.Realtime.DisconnectSession("sess-1")
	op, _, err = readServerFrame(reader)
	if err != nil || op != wsOpClose {
		t.Fatalf("expected close frame on session disconnect, got op=%d err=%v", op, err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("serveWSConn did not terminate after DisconnectSession")
	}
}

func TestHTTPWebSocketUpgradeHandshakeOverTCP(t *testing.T) {
	s := service.New(nil, config.Config{}, nil)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, ok := validateWSHandshake(r)
		if !ok {
			apiError(w, &service.Error{Code: "invalid_request", Status: 400})
			return
		}
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Errorf("hijack failed: %v", err)
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Time{})
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + wsAcceptKey(key) + "\r\n\r\n")
		_ = rw.Flush()
		serveWSConn(r.Context(), conn, rw, s, service.Session{ID: "tcp-sess", UserID: "tcp-user"})
	}))
	server.Config.ReadTimeout = 150 * time.Millisecond
	server.Config.WriteTimeout = 150 * time.Millisecond
	server.Start()
	defer server.Close()

	addr := strings.TrimPrefix(server.URL, "http://")
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial tcp: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	req := "GET /api/ws HTTP/1.1\r\n" +
		"Host: " + addr + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n" +
		"Sec-WebSocket-Version: 13\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		t.Fatal(err)
	}

	reader := bufio.NewReader(conn)
	statusLine, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "101") {
		t.Fatalf("expected 101 Switching Protocols, got %q err=%v", statusLine, err)
	}
	var gotAccept string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		if k, v, ok := strings.Cut(trimmed, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Sec-WebSocket-Accept") {
			gotAccept = strings.TrimSpace(v)
		}
	}
	if gotAccept != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("unexpected Sec-WebSocket-Accept: %q", gotAccept)
	}

	op, payload, err := readServerFrame(reader)
	if err != nil || op != wsOpText || !bytes.Contains(payload, []byte(`"connected"`)) {
		t.Fatalf("expected connected frame, got op=%d payload=%q err=%v", op, string(payload), err)
	}

	// Outlive the 150ms HTTP ReadTimeout/WriteTimeout to prove deadlines were cleared on hijack.
	time.Sleep(220 * time.Millisecond)

	s.Realtime.Publish("tcp-user", service.RealtimeEvent{
		Type:         "notification",
		Event:        "friend_invited",
		ID:           "notice-tcp-1",
		Title:        "好友请求",
		Body:         "Bob发来了好友请求",
		InvitationID: "inv-1",
		Route:        "friends",
		Notify:       true,
		Scopes:       []string{"home", "friends", "messages"},
	})
	op, payload, err = readServerFrame(reader)
	if err != nil || op != wsOpText || !bytes.Contains(payload, []byte(`"friend_invited"`)) {
		t.Fatalf("expected friend_invited event after HTTP timeout window, got op=%d payload=%q err=%v", op, string(payload), err)
	}

	// Clean client close handshake.
	_ = writeMaskedClientFrame(conn, true, wsOpClose, []byte{0x03, 0xe8})
	op, _, err = readServerFrame(reader)
	if err != nil || op != wsOpClose {
		t.Fatalf("expected close ack frame, got op=%d err=%v", op, err)
	}
}
