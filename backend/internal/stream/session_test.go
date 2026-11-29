package stream

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/telemetry"
)

type message struct {
	binary bool
	data   []byte
}

type fakeConn struct {
	in     chan message
	mu     sync.Mutex
	events []Event
}

func newConn() *fakeConn { return &fakeConn{in: make(chan message, 1024)} }

func (c *fakeConn) Read(ctx context.Context) (bool, []byte, error) {
	select {
	case m, ok := <-c.in:
		if !ok {
			return false, nil, errors.New("closed")
		}
		return m.binary, m.data, nil
	case <-ctx.Done():
		return false, nil, ctx.Err()
	}
}

func (c *fakeConn) Write(_ context.Context, e any) error {
	raw, _ := json.Marshal(e)
	var ev Event
	_ = json.Unmarshal(raw, &ev)
	c.mu.Lock()
	c.events = append(c.events, ev)
	c.mu.Unlock()
	return nil
}

func (c *fakeConn) text(v any) {
	raw, _ := json.Marshal(v)
	c.in <- message{data: raw}
}

func (c *fakeConn) pcm(samples []int16, chunk int) { c.paced(samples, chunk, 0) }

// paced sends frames with a pause after each, imitating a live microphone.
func (c *fakeConn) paced(samples []int16, chunk int, pause time.Duration) {
	for len(samples) > 0 {
		time.Sleep(pause)
		n := min(chunk, len(samples))
		b := make([]byte, 2*n)
		for i, s := range samples[:n] {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(s))
		}
		// Split one frame at an odd byte to exercise reassembly.
		c.in <- message{binary: true, data: b[:len(b)-1]}
		c.in <- message{binary: true, data: b[len(b)-1:]}
		samples = samples[n:]
	}
}

func (c *fakeConn) ofType(kind string) []Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []Event{}
	for _, e := range c.events {
		if e["type"] == kind {
			out = append(out, e)
		}
	}
	return out
}

type fakeEngine struct {
	calls, commands atomic.Int32
	busyFirst       atomic.Int32
	delay           time.Duration
	keys            sync.Map
}

func (f *fakeEngine) Transcribe(ctx context.Context, wav []byte, _ string) (speech.Transcription, error) {
	f.calls.Add(1)
	if f.busyFirst.Add(-1) >= 0 {
		return speech.Transcription{}, fault.New(429, "VOICE_BUSY", "busy")
	}
	time.Sleep(f.delay)
	samples, rate, err := speech.DecodePCM16(wav)
	if err != nil {
		return speech.Transcription{}, err
	}
	return speech.Transcription{Transcript: "बेड तीन, धड़कन एक सौ चालीस", Language: "hi-IN",
		AudioSeconds: ptr(float64(len(samples)) / float64(rate))}, nil
}

func (f *fakeEngine) Command(ctx context.Context, key string, wav []byte, _ Start) (any, speech.Transcription, error) {
	f.commands.Add(1)
	f.keys.Store(key, true)
	t, err := f.Transcribe(ctx, wav, "hi-IN")
	return map[string]any{"intent": "record"}, t, err
}

func ptr[T any](v T) *T { return &v }

func runSession(t *testing.T, conn *fakeConn, engine Engine, limits Limits) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- Run(context.Background(), conn, engine, limits, telemetry.New()) }()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("session did not finish")
		return nil
	}
}

func TestStreamFinalsAndInterpretations(t *testing.T) {
	conn, engine := newConn(), &fakeEngine{}
	engine.busyFirst.Store(1) // the first recogniser call is refused as busy and retried
	conn.text(Start{Type: "start", Language: "hi-IN", SampleRate: rate, SessionID: "ward-s1", Interpret: true,
		Partials: ptr(false)})
	s := newSignal().noise(800, 30).voice(1200, 4000, 30).noise(1000, 30).voice(900, 4000, 30).noise(1000, 30).
		voice(100, 8000, 30).noise(1000, 30)
	conn.pcm(s.samples, 1600)
	conn.text(map[string]string{"type": "stop"})
	if err := runSession(t, conn, engine, DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	finals, interps := conn.ofType("final"), conn.ofType("interpretation")
	if len(finals) != 2 || len(interps) != 2 {
		t.Fatalf("finals %d, interpretations %d: %+v", len(finals), len(interps), conn.events)
	}
	if finals[0]["utterance"] != 1.0 || finals[1]["utterance"] != 2.0 || !sameStream(interps[0]["idempotencyKey"], interps[1]["idempotencyKey"]) {
		t.Fatalf("ordering or keys: %+v", conn.events)
	}
	dropped := 0
	for _, e := range conn.ofType("speech_end") {
		if e["dropped"] == true {
			dropped++
		}
	}
	keys := 0
	engine.keys.Range(func(any, any) bool { keys++; return true })
	// Three Command calls: the busy refusal was retried under the same key.
	if dropped != 1 || keys != 2 || engine.commands.Load() != 3 {
		t.Fatalf("click must be dropped without recognition (dropped %d, keys %d, calls %d)", dropped, keys, engine.commands.Load())
	}
	if stopped := conn.ofType("stopped"); len(stopped) != 1 || stopped[0]["utterances"] != 3.0 {
		t.Fatalf("stopped: %+v", stopped)
	}
	if len(conn.ofType("partial")) != 0 {
		t.Fatal("partials were disabled")
	}
}

func TestStreamPartialsAreNonActionableAndSkippedWhenBusy(t *testing.T) {
	conn, engine := newConn(), &fakeEngine{delay: 5 * time.Millisecond}
	conn.text(Start{Type: "start", SampleRate: rate, SessionID: "p1"})
	limits := DefaultLimits()
	limits.PartialEvery = 500 * time.Millisecond
	go func() {
		// Ten times real time: 20 ms of audio every 2 ms.
		conn.paced(newSignal().noise(500, 30).voice(6000, 4000, 30).noise(1000, 30).samples, 320, 2*time.Millisecond)
		conn.text(map[string]string{"type": "stop"})
	}()
	if err := runSession(t, conn, engine, limits); err != nil {
		t.Fatal(err)
	}
	partials := conn.ofType("partial")
	if len(partials) == 0 {
		t.Fatal("no partials")
	}
	for _, p := range partials {
		if p["actionable"] != false {
			t.Fatalf("partial marked actionable: %v", p)
		}
	}
	if len(conn.ofType("final")) != 1 || len(conn.ofType("interpretation")) != 0 {
		t.Fatalf("interpret=false must not interpret: %+v", conn.events)
	}
	// The final for an utterance always comes after its partials.
	last := -1
	for i, e := range conn.events {
		if e["type"] == "partial" && last >= 0 {
			t.Fatal("partial after final")
		}
		if e["type"] == "final" {
			last = i
		}
	}
}

func TestStreamRejectsBadStartsAndIdles(t *testing.T) {
	for name, first := range map[string]message{
		"audio first": {binary: true, data: []byte{0, 0}},
		"bad rate":    {data: []byte(`{"type":"start","sampleRate":11025,"sessionId":"x"}`)},
		"bad session": {data: []byte(`{"type":"start","sessionId":"has space"}`)},
		"bad lang":    {data: []byte(`{"type":"start","sessionId":"x","language":"fr-FR"}`)},
	} {
		conn := newConn()
		conn.in <- first
		if err := runSession(t, conn, &fakeEngine{}, DefaultLimits()); !errors.Is(err, ErrProtocol) {
			t.Errorf("%s: %v", name, err)
		}
		if len(conn.ofType("error")) == 0 {
			t.Errorf("%s: no error event", name)
		}
	}
	conn := newConn()
	conn.text(Start{Type: "start", SessionID: "idle"})
	limits := DefaultLimits()
	limits.Idle = 100 * time.Millisecond
	if err := runSession(t, conn, &fakeEngine{}, limits); !errors.Is(err, ErrIdle) {
		t.Fatalf("idle: %v", err)
	}
	if e := conn.ofType("error"); len(e) != 1 || e[0]["code"] != "IDLE_TIMEOUT" {
		t.Fatalf("idle error: %+v", conn.events)
	}
}

// sameStream: keys are "<session>-<stream>-u<n>", unique per connection
// and shared by its utterances.
func sameStream(a, b any) bool {
	x, _ := a.(string)
	y, _ := b.(string)
	return strings.HasPrefix(x, "ward-s1-") && strings.HasSuffix(x, "-u1") && strings.HasSuffix(y, "-u2") &&
		strings.TrimSuffix(x, "-u1") == strings.TrimSuffix(y, "-u2") && x != "ward-s1-u1"
}
