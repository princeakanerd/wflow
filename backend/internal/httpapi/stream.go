package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/stream"
)

// StreamProtocol is the WebSocket subprotocol a client must offer.
const StreamProtocol = "pehli-saans.v1"

const maxStreamsPerActor = 2

// streams counts open streams per clinician [BFR-STR-05].
type streams struct {
	mu   sync.Mutex
	open map[string]int
}

func (s *streams) acquire(actor string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open == nil {
		s.open = map[string]int{}
	}
	if s.open[actor] >= maxStreamsPerActor {
		return false
	}
	s.open[actor]++
	return true
}

func (s *streams) release(actor string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open[actor]--
}

// voiceStream upgrades to a WebSocket and runs a recognition session
// [BFR-STR-01]. Browsers cannot set headers on a WebSocket, so the bearer
// token may arrive as the subprotocol "bearer.<token>"; it is never read from
// the URL, which proxies and logs record.
func (a *api) voiceStream(w http.ResponseWriter, r *http.Request) {
	offered := subprotocols(r)
	if r.Header.Get("Authorization") == "" {
		for _, p := range offered {
			if token, ok := strings.CutPrefix(p, "bearer."); ok {
				r.Header.Set("Authorization", "Bearer "+token)
			}
		}
	}
	actor, err := a.authorize(r)
	if err == nil {
		err = actor.RequireWriter()
	}
	if err == nil {
		if ok, _ := a.limit.allow(actor.ID); !ok {
			err = fault.New(429, "RATE_LIMITED", "Too many requests. Wait briefly and retry.")
		}
	}
	if err == nil && !containsString(offered, StreamProtocol) {
		err = fault.New(426, "SUBPROTOCOL_REQUIRED", "Offer the WebSocket subprotocol "+StreamProtocol+".")
	}
	if err == nil && !a.streams.acquire(actor.ID) {
		err = fault.New(429, "TOO_MANY_STREAMS", "Close another stream first; two are allowed per clinician.")
	}
	if err != nil {
		a.respondError(w, err)
		return
	}
	defer a.streams.release(actor.ID)

	// The server's read and write timeouts suit short requests; a stream
	// enforces its own idle and session limits instead.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
	opts := &websocket.AcceptOptions{Subprotocols: []string{StreamProtocol}}
	if u, err := url.Parse(a.config.Origin); err == nil && u.Host != "" {
		// The CORS layer already refused any other Origin; this repeats the
		// check inside the library rather than disabling it.
		opts.OriginPatterns = []string{u.Host}
	}
	conn, err := websocket.Accept(w, r, opts)
	if err != nil {
		return // Accept has written the HTTP error
	}
	conn.SetReadLimit(64 << 10)
	err = stream.Run(r.Context(), wsConn{conn}, a.app.StreamEngine(actor), a.streamLimits, a.config.Metrics)
	switch {
	case err == nil:
		conn.Close(websocket.StatusNormalClosure, "stopped")
	case errors.Is(err, stream.ErrProtocol):
		conn.Close(websocket.StatusPolicyViolation, "protocol error")
	case errors.Is(err, stream.ErrIdle):
		conn.Close(websocket.StatusPolicyViolation, "idle timeout")
	case errors.Is(err, stream.ErrTooLong):
		conn.Close(websocket.StatusPolicyViolation, "session limit")
	default:
		conn.CloseNow()
	}
}

// subprotocols lists the offered Sec-WebSocket-Protocol tokens.
func subprotocols(r *http.Request) []string {
	var out []string
	for _, line := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, p := range strings.Split(line, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

type wsConn struct{ c *websocket.Conn }

func (w wsConn) Read(ctx context.Context) (bool, []byte, error) {
	kind, data, err := w.c.Read(ctx)
	return kind == websocket.MessageBinary, data, err
}

func (w wsConn) Write(ctx context.Context, event any) error { return wsjson.Write(ctx, w.c, event) }
