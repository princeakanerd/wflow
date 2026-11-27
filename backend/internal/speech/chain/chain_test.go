package chain

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/telemetry"
)

type fakeSTT struct {
	name    string
	locales []string
	errs    []error // returned in order; nil means success
	calls   int
}

func (f *fakeSTT) Name() string      { return f.name }
func (f *fakeSTT) Model() string     { return f.name + "-model" }
func (f *fakeSTT) Locales() []string { return f.locales }
func (f *fakeSTT) Transcribe(context.Context, []byte, string, string) (speech.Transcription, error) {
	f.calls++
	var err error
	if len(f.errs) > 0 {
		err, f.errs = f.errs[0], f.errs[1:]
	}
	if err != nil {
		return speech.Transcription{}, err
	}
	return speech.Transcription{Transcript: "bed 3", Provider: f.name}, nil
}

type fakeTTS struct {
	name string
	err  error
}

func (f *fakeTTS) Name() string      { return f.name }
func (f *fakeTTS) Model() string     { return "m" }
func (f *fakeTTS) Locales() []string { return []string{"hi-IN"} }
func (f *fakeTTS) Synthesize(context.Context, string, string) ([]byte, error) {
	return []byte(f.name), f.err
}

var (
	down     = fault.New(502, "VOICE_PROVIDER_ERROR", "down")
	limited  = fault.New(503, "VOICE_PROVIDER_ERROR", "rate limited")
	badInput = fault.New(415, "UNSUPPORTED_AUDIO", "bad")
)

func code(err error) string {
	var f *fault.Error
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestFailoverAndAttempts(t *testing.T) {
	primary := &fakeSTT{name: "whisper", locales: []string{"hi-IN"}, errs: []error{down}}
	backup := &fakeSTT{name: "openai", locales: []string{"hi-IN"}}
	metrics := telemetry.New()
	c := New([]speech.Transcriber{primary, backup}, nil, metrics, nil)
	got, err := c.Transcribe(context.Background(), nil, "audio/wav", "hi-IN")
	if err != nil || got.Provider != "openai" || len(got.Attempts) != 2 ||
		got.Attempts[0].Outcome != "VOICE_PROVIDER_ERROR" || got.Attempts[1].Outcome != "ok" {
		t.Fatalf("unexpected failover: %+v %v", got, err)
	}
	if metrics.Value("pehli_voice_requests_total", "capability", "stt", "provider", "whisper", "outcome", "VOICE_PROVIDER_ERROR") != 1 {
		t.Fatal("failure not counted")
	}
}

func TestClientErrorsDoNotFailOver(t *testing.T) {
	primary := &fakeSTT{name: "whisper", locales: []string{"hi-IN"}, errs: []error{badInput}}
	backup := &fakeSTT{name: "openai", locales: []string{"hi-IN"}}
	c := New([]speech.Transcriber{primary, backup}, nil, nil, nil)
	if _, err := c.Transcribe(context.Background(), nil, "x", "hi-IN"); code(err) != "UNSUPPORTED_AUDIO" || backup.calls != 0 {
		t.Fatalf("input error must not reach the backup: %v calls=%d", err, backup.calls)
	}
	if failures, _ := c.stt[0].snapshot(); failures != 0 {
		t.Fatal("input errors must not trip the breaker")
	}
}

func TestBreakerOpensAndRecovers(t *testing.T) {
	clk := &clock{time.Unix(1000, 0)}
	primary := &fakeSTT{name: "whisper", locales: []string{"hi-IN"}, errs: []error{down, limited, down}}
	backup := &fakeSTT{name: "openai", locales: []string{"hi-IN"}}
	c := New([]speech.Transcriber{primary, backup}, nil, nil, clk.now)
	for i := 0; i < 3; i++ {
		if _, err := c.Transcribe(context.Background(), nil, "x", "hi-IN"); err != nil {
			t.Fatal(err)
		}
	}
	if c.Status().Providers[0].Breaker != "open" {
		t.Fatalf("breaker should be open: %+v", c.Status().Providers[0])
	}
	got, _ := c.Transcribe(context.Background(), nil, "x", "hi-IN")
	if primary.calls != 3 || got.Attempts[0].Outcome != "skipped_open" {
		t.Fatalf("open breaker must skip the engine: calls=%d %+v", primary.calls, got.Attempts)
	}
	clk.t = clk.t.Add(31 * time.Second)
	if c.Status().Providers[0].Breaker != "half_open" {
		t.Fatal("breaker should be half open after the cool-down")
	}
	got, _ = c.Transcribe(context.Background(), nil, "x", "hi-IN")
	if got.Provider != "whisper" || c.Status().Providers[0].Breaker != "closed" {
		t.Fatalf("successful probe must close the breaker: %+v", got)
	}
}

func TestAllEnginesDown(t *testing.T) {
	c := New([]speech.Transcriber{
		&fakeSTT{name: "whisper", locales: []string{"hi-IN"}, errs: []error{down}},
		&fakeSTT{name: "openai", locales: []string{"hi-IN"}, errs: []error{errors.New("dial tcp: refused")}},
	}, nil, nil, nil)
	_, err := c.Transcribe(context.Background(), nil, "x", "hi-IN")
	if code(err) != "VOICE_UNAVAILABLE" || !strings.Contains(err.Error(), "whisper:VOICE_PROVIDER_ERROR") ||
		!strings.Contains(err.Error(), "openai:PROVIDER_ERROR") {
		t.Fatalf("got %v", err)
	}
}

func TestLanguageAndConfiguration(t *testing.T) {
	c := New([]speech.Transcriber{&fakeSTT{name: "whisper", locales: []string{"hi-IN"}}}, nil, nil, nil)
	if _, err := c.Transcribe(context.Background(), nil, "x", "en-IN"); code(err) != "UNSUPPORTED_LANGUAGE" {
		t.Fatalf("got %v", err)
	}
	empty := New(nil, nil, nil, nil)
	if _, err := empty.Transcribe(context.Background(), nil, "x", "hi-IN"); code(err) != "VOICE_UNCONFIGURED" {
		t.Fatalf("got %v", err)
	}
	if _, err := empty.Synthesize(context.Background(), "x", "hi-IN"); code(err) != "VOICE_UNCONFIGURED" {
		t.Fatalf("got %v", err)
	}
	if s := empty.Status(); s.Available || s.Provider != "none" {
		t.Fatalf("unexpected empty status %+v", s)
	}
}

func TestSynthesisFailover(t *testing.T) {
	c := New(nil, []speech.Synthesizer{&fakeTTS{name: "piper", err: down}, &fakeTTS{name: "espeak"}}, nil, nil)
	audio, err := c.Synthesize(context.Background(), "x", "hi-IN")
	if err != nil || string(audio) != "espeak" {
		t.Fatalf("got %q %v", audio, err)
	}
	s := c.Status()
	if !s.Available || s.Models["tts"] != "piper:m" || len(s.Providers) != 2 || s.Providers[0].LastErrorCode != "VOICE_PROVIDER_ERROR" {
		t.Fatalf("unexpected status %+v", s)
	}
}
