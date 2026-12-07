package httpserver

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"dateme/internal/service"
)

const (
	wsGUID           = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	wsOpContinuation = 0x0
	wsOpText         = 0x1
	wsOpBinary       = 0x2
	wsOpClose        = 0x8
	wsOpPing         = 0x9
	wsOpPong         = 0xA
	wsMaxFrameSize   = 4096
	wsPingInterval   = 25 * time.Second
	wsReadTimeout    = 70 * time.Second
	wsWriteTimeout   = 10 * time.Second
)

type wsOutbound struct {
	opcode  byte
	payload []byte
}

func registerWS(mux *http.ServeMux, s *service.Service) {
	mux.HandleFunc("POST /api/ws/ticket", func(w http.ResponseWriter, r *http.Request) {
		if s == nil {
			apiError(w, &service.Error{Code: "backend_unavailable", Status: 503})
			return
		}
		if !sameOrigin(r, s) {
			apiError(w, &service.Error{Code: "csrf_failed", Status: 403})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		session, err := s.Authenticate(ctx, cookieToken(r))
		if err != nil {
			apiError(w, err)
			return
		}
		if !validCSRF(session, r) {
			apiError(w, &service.Error{Code: "csrf_failed", Status: 403})
			return
		}
		ticket := s.IssueWSTicket(session)
		jsonReply(w, http.StatusOK, map[string]string{"ticket": ticket})
	})

	mux.HandleFunc("GET /api/ws", func(w http.ResponseWriter, r *http.Request) {
		if s == nil {
			apiError(w, &service.Error{Code: "unauthenticated", Status: 401})
			return
		}
		authCtx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		var session service.Session
		var err error
		ticket := strings.TrimSpace(r.URL.Query().Get("ticket"))
		if ticket != "" {
			session, err = s.AuthenticateWSTicket(authCtx, ticket)
		} else {
			if !sameOrigin(r, s) {
				cancel()
				apiError(w, &service.Error{Code: "csrf_failed", Status: 403})
				return
			}
			session, err = s.Authenticate(authCtx, cookieToken(r))
		}
		cancel()
		if err != nil {
			apiError(w, err)
			return
		}

		key, ok := validateWSHandshake(r)
		if !ok {
			apiError(w, &service.Error{Code: "invalid_request", Status: 400})
			return
		}

		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			apiError(w, &service.Error{Code: "internal_error", Status: 500})
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Time{})

		accept := wsAcceptKey(key)
		response := "HTTP/1.1 101 Switching Protocols\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
		_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
		if _, err := rw.WriteString(response); err != nil {
			return
		}
		if err := rw.Flush(); err != nil {
			return
		}

		serveWSConn(r.Context(), conn, rw, s, session)
	})
}

func headerContainsToken(header http.Header, name, token string) bool {
	for _, value := range header.Values(name) {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

func validateWSHandshake(r *http.Request) (string, bool) {
	if !headerContainsToken(r.Header, "Upgrade", "websocket") {
		return "", false
	}
	if !headerContainsToken(r.Header, "Connection", "upgrade") {
		return "", false
	}
	if strings.TrimSpace(r.Header.Get("Sec-WebSocket-Version")) != "13" {
		return "", false
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		return "", false
	}
	return key, true
}

func wsAcceptKey(key string) string {
	sum := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func serveWSConn(ctx context.Context, conn net.Conn, rw *bufio.ReadWriter, s *service.Service, session service.Session) {
	events, closed, unsubscribe := s.Realtime.Subscribe(session.UserID, session.ID)
	defer unsubscribe()

	controlCh := make(chan wsOutbound, 16)
	done := make(chan struct{})
	writerDone := make(chan struct{})

	go func() {
		defer close(writerDone)
		defer conn.Close()

		connectedPayload, _ := json.Marshal(map[string]any{
			"type": "connected",
			"at":   s.Now().UTC().Format(time.RFC3339Nano),
		})
		if err := writeWSFrame(rw.Writer, conn, wsOpText, connectedPayload); err != nil {
			return
		}

		ticker := time.NewTicker(wsPingInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				_ = writeWSClose(rw.Writer, conn, 1001)
				return
			case <-closed:
				_ = writeWSClose(rw.Writer, conn, 1000)
				return
			case <-done:
				_ = writeWSClose(rw.Writer, conn, 1000)
				return
			case msg := <-controlCh:
				if err := writeWSFrame(rw.Writer, conn, msg.opcode, msg.payload); err != nil {
					return
				}
			case ev := <-events:
				payload, err := json.Marshal(ev)
				if err != nil {
					continue
				}
				if err := writeWSFrame(rw.Writer, conn, wsOpText, payload); err != nil {
					return
				}
			case <-ticker.C:
				if err := writeWSFrame(rw.Writer, conn, wsOpPing, nil); err != nil {
					return
				}
			}
		}
	}()

	var messageBuf []byte
	var messageOp byte

	for {
		_ = conn.SetReadDeadline(time.Now().Add(wsReadTimeout))
		fin, opcode, payload, err := readWSFrame(rw.Reader)
		if err != nil {
			break
		}
		switch opcode {
		case wsOpClose:
			close(done)
			<-writerDone
			return
		case wsOpPing:
			select {
			case controlCh <- wsOutbound{opcode: wsOpPong, payload: payload}:
			default:
			}
		case wsOpPong:
			// Read deadline will refresh on the next loop iteration.
		case wsOpText, wsOpBinary:
			if messageOp != 0 {
				close(done)
				<-writerDone
				return
			}
			messageOp = opcode
			messageBuf = append(messageBuf[:0], payload...)
			if fin {
				if messageOp == wsOpText {
					handleClientWSText(messageBuf, controlCh, s)
				}
				messageOp = 0
				messageBuf = messageBuf[:0]
			}
		case wsOpContinuation:
			if messageOp == 0 || len(messageBuf)+len(payload) > wsMaxFrameSize {
				close(done)
				<-writerDone
				return
			}
			messageBuf = append(messageBuf, payload...)
			if fin {
				if messageOp == wsOpText {
					handleClientWSText(messageBuf, controlCh, s)
				}
				messageOp = 0
				messageBuf = messageBuf[:0]
			}
		default:
			close(done)
			<-writerDone
			return
		}
	}

	close(done)
	<-writerDone
}

func handleClientWSText(payload []byte, controlCh chan<- wsOutbound, s *service.Service) {
	trimmed := strings.TrimSpace(string(payload))
	isPing := trimmed == "ping"
	if !isPing && strings.HasPrefix(trimmed, "{") {
		var msg struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(payload, &msg) == nil && msg.Type == "ping" {
			isPing = true
		}
	}
	if isPing {
		pong, _ := json.Marshal(map[string]any{
			"type": "pong",
			"at":   s.Now().UTC().Format(time.RFC3339Nano),
		})
		select {
		case controlCh <- wsOutbound{opcode: wsOpText, payload: pong}:
		default:
		}
	}
}

func readWSFrame(r *bufio.Reader) (bool, byte, []byte, error) {
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return false, 0, nil, err
	}
	if header[0]&0x70 != 0 {
		return false, 0, nil, errors.New("unsupported websocket extensions")
	}
	fin := header[0]&0x80 != 0
	opcode := header[0] & 0x0F
	masked := header[1]&0x80 != 0
	length := uint64(header[1] & 0x7F)
	if !masked {
		return false, 0, nil, errors.New("client websocket frame must be masked")
	}
	if opcode >= 0x8 && (!fin || length > 125) {
		return false, 0, nil, errors.New("invalid websocket control frame")
	}
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return false, 0, nil, err
		}
		if ext[0]&0x80 != 0 {
			return false, 0, nil, errors.New("invalid websocket payload length")
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	if length > wsMaxFrameSize {
		return false, 0, nil, errors.New("websocket frame too large")
	}
	var mask [4]byte
	if _, err := io.ReadFull(r, mask[:]); err != nil {
		return false, 0, nil, err
	}
	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return false, 0, nil, err
		}
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return fin, opcode, payload, nil
}

func writeWSFrame(w *bufio.Writer, conn net.Conn, opcode byte, payload []byte) error {
	_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	var head [10]byte
	head[0] = 0x80 | (opcode & 0x0F)
	n := len(payload)
	headerLen := 2
	switch {
	case n < 126:
		head[1] = byte(n)
	case n <= 65535:
		head[1] = 126
		binary.BigEndian.PutUint16(head[2:4], uint16(n))
		headerLen = 4
	default:
		head[1] = 127
		binary.BigEndian.PutUint64(head[2:10], uint64(n))
		headerLen = 10
	}
	if _, err := w.Write(head[:headerLen]); err != nil {
		return err
	}
	if n > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return w.Flush()
}

func writeWSClose(w *bufio.Writer, conn net.Conn, code uint16) error {
	var body [2]byte
	binary.BigEndian.PutUint16(body[:], code)
	return writeWSFrame(w, conn, wsOpClose, body[:])
}
