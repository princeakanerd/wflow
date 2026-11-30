package httpapi_test

import (
	"context"
	"encoding/binary"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"pehli-saans/backend/internal/httpapi"
)

// tonePCM is 0.8 s of quiet, 1.2 s of a voiced tone, then 1 s of quiet.
func tonePCM() []byte {
	var out []byte
	add := func(ms int, amp float64) {
		for i := range 16 * ms {
			v := amp * math.Sin(2*math.Pi*220*float64(i)/16000)
			out = binary.LittleEndian.AppendUint16(out, uint16(int16(v)))
		}
	}
	add(800, 10)
	add(1200, 4000)
	add(1000, 10)
	return out
}

func dial(t *testing.T, a testAPI, protocols ...string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return websocket.Dial(ctx, "ws"+strings.TrimPrefix(a.base, "http")+"/api/v1/voice/stream",
		&websocket.DialOptions{Subprotocols: protocols})
}

func TestVoiceStreamProposesFromContinuousAudio(t *testing.T) {
	calls := &atomic.Int32{}
	a := newTestAPI(t, countingVoice{transcript: "बेड तीन, धड़कन एक सौ चालीस", calls: calls}, nil)
	conn, res, err := dial(t, a, httpapi.StreamProtocol, "bearer.nurse-test")
	if err != nil {
		t.Fatalf("dial: %v (%v)", err, res)
	}
	defer conn.CloseNow()
	if conn.Subprotocol() != httpapi.StreamProtocol {
		t.Fatalf("subprotocol %q: the token must never be echoed", conn.Subprotocol())
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(wsjson.Write(ctx, conn, map[string]any{"type": "start", "language": "hi-IN", "sampleRate": 16000,
		"sessionId": "ws-1", "interpret": true, "partials": false}))
	pcm := tonePCM()
	for len(pcm) > 0 {
		n := min(6400, len(pcm))
		must(conn.Write(ctx, websocket.MessageBinary, pcm[:n]))
		pcm = pcm[n:]
	}
	must(wsjson.Write(ctx, conn, map[string]string{"type": "stop"}))
	var types []string
	var interpretation map[string]any
	for {
		var e map[string]any
		must(wsjson.Read(ctx, conn, &e))
		types = append(types, e["type"].(string))
		if e["type"] == "interpretation" {
			interpretation = e
		}
		if e["type"] == "stopped" || e["type"] == "error" {
			break
		}
	}
	want := "ready speech_start speech_end final interpretation stopped"
	if got := strings.Join(types, " "); got != want {
		t.Fatalf("events %q, want %q", got, want)
	}
	result := interpretation["result"].(map[string]any)
	proposal := result["proposal"].(map[string]any)
	if result["intent"] != "record" || proposal["sessionId"] != "ws-1" || calls.Load() != 1 {
		t.Fatalf("interpretation: %v (calls %d)", interpretation, calls.Load())
	}
	// The utterance's idempotency key replays over HTTP without new recognition.
	// It is unique to this connection: a new mic press restarts the
	// utterance count but never reuses a key.
	if key, _ := interpretation["idempotencyKey"].(string); !strings.HasPrefix(key, "ws-1-") || !strings.HasSuffix(key, "-u1") || key == "ws-1-u1" {
		t.Fatalf("key %v", interpretation["idempotencyKey"])
	}
}

func TestVoiceStreamRefusals(t *testing.T) {
	a := newTestAPI(t, countingVoice{transcript: "x", calls: &atomic.Int32{}}, nil)
	if _, res, err := dial(t, a, "bearer.nurse-test"); err == nil || res.StatusCode != 426 {
		t.Fatalf("missing subprotocol: %v %v", err, res)
	}
	if _, res, err := dial(t, a, httpapi.StreamProtocol, "bearer.wrong"); err == nil || res.StatusCode != 401 {
		t.Fatalf("bad token: %v %v", err, res)
	}
	if _, res, err := dial(t, a, httpapi.StreamProtocol, "bearer.observer-test"); err == nil || res.StatusCode != 403 {
		t.Fatalf("observer: %v %v", err, res)
	}
	var open []*websocket.Conn
	for range 2 {
		c, _, err := dial(t, a, httpapi.StreamProtocol, "bearer.nurse-test")
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, c)
	}
	if _, res, err := dial(t, a, httpapi.StreamProtocol, "bearer.nurse-test"); err == nil || res.StatusCode != 429 {
		t.Fatalf("third stream: %v %v", err, res)
	}
	for _, c := range open {
		c.CloseNow()
	}
}
