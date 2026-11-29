// Package chain composes speech engines into an ordered failover chain with a
// circuit breaker per engine [MOD-011, NLP-010].
//
// Failover applies only to provider-side failures (unreachable, 5xx, rate
// limited). Input problems such as unsupported audio or no speech return at
// once: a second engine would not change the input and would double cost.
// A chain call never interprets a transcript, so failover can never commit
// anything twice.
package chain

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/speech/lang"
	"pehli-saans/backend/internal/telemetry"
)

const (
	failureThreshold = 3
	openDuration     = 30 * time.Second
)

type breaker struct {
	mu        sync.Mutex
	failures  int
	openUntil time.Time
	lastCode  string
}

func (b *breaker) state(now time.Time) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.failures < failureThreshold:
		return "closed"
	case now.Before(b.openUntil):
		return "open"
	default:
		return "half_open"
	}
}

func (b *breaker) record(now time.Time, code string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if code == "" {
		b.failures, b.lastCode = 0, ""
		return
	}
	b.failures++
	b.lastCode = code
	if b.failures >= failureThreshold {
		b.openUntil = now.Add(openDuration)
	}
}

func (b *breaker) snapshot() (int, string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.failures, b.lastCode
}

type sttNode struct {
	speech.Transcriber
	breaker
}

type ttsNode struct {
	speech.Synthesizer
	breaker
}

// Checker is implemented by engines that can probe their own reachability.
type Checker interface{ Healthy(context.Context) bool }

type Chain struct {
	stt     []*sttNode
	tts     []*ttsNode
	metrics *telemetry.Registry
	now     func() time.Time
}

func New(stt []speech.Transcriber, tts []speech.Synthesizer, metrics *telemetry.Registry, now func() time.Time) *Chain {
	if now == nil {
		now = time.Now
	}
	c := &Chain{metrics: metrics, now: now}
	for _, t := range stt {
		c.stt = append(c.stt, &sttNode{Transcriber: t})
	}
	for _, s := range tts {
		c.tts = append(c.tts, &ttsNode{Synthesizer: s})
	}
	return c
}

// errorCode classifies an error. retry reports whether another engine might
// succeed where this one failed.
func errorCode(err error) (code string, retry bool) {
	var failure *fault.Error
	if errors.As(err, &failure) {
		return failure.Code, failure.Status >= 500 || failure.Status == 429
	}
	if errors.Is(err, context.Canceled) {
		return "CANCELED", false
	}
	return "PROVIDER_ERROR", true
}

func (c *Chain) record(capability, provider, outcome string, elapsed time.Duration) {
	c.metrics.Inc("pehli_voice_requests_total", "Speech engine calls by capability, provider and outcome.",
		"capability", capability, "provider", provider, "outcome", outcome)
	c.metrics.Observe("pehli_voice_latency_seconds", "Speech engine latency.", elapsed.Seconds(),
		"capability", capability, "provider", provider)
}

var errUnconfigured = fault.New(503, "VOICE_UNCONFIGURED", "Voice is not configured. Use typed or manual input.")

func unavailable(attempts []speech.Attempt) error {
	tried := make([]string, len(attempts))
	for i, a := range attempts {
		tried[i] = a.Provider + ":" + a.Outcome
	}
	return fault.New(503, "VOICE_UNAVAILABLE",
		"No speech engine is available ("+strings.Join(tried, ", ")+"). Use typed or manual input.")
}

func (c *Chain) Transcribe(ctx context.Context, audio []byte, mime, locale string) (speech.Transcription, error) {
	if len(c.stt) == 0 {
		return speech.Transcription{}, errUnconfigured
	}
	started := c.now()
	var attempts []speech.Attempt
	supported := false
	for _, n := range c.stt {
		if !speech.Contains(n.Locales(), locale) {
			continue
		}
		supported = true
		if n.state(c.now()) == "open" {
			attempts = append(attempts, speech.Attempt{Provider: n.Name(), Outcome: "skipped_open"})
			continue
		}
		t0 := c.now()
		result, err := n.Transcribe(ctx, audio, mime, locale)
		elapsed := c.now().Sub(t0)
		if err == nil {
			n.record(c.now(), "")
			c.record("stt", n.Name(), "ok", elapsed)
			result.Attempts = append(attempts, speech.Attempt{Provider: n.Name(), Outcome: "ok", LatencyMs: elapsed.Milliseconds()})
			result.LatencyMs = c.now().Sub(started).Milliseconds()
			return result, nil
		}
		code, retry := errorCode(err)
		c.record("stt", n.Name(), code, elapsed)
		attempts = append(attempts, speech.Attempt{Provider: n.Name(), Outcome: code, LatencyMs: elapsed.Milliseconds()})
		if !retry {
			return speech.Transcription{}, err
		}
		n.record(c.now(), code)
	}
	if !supported {
		return speech.Transcription{}, fault.Invalid("UNSUPPORTED_LANGUAGE", "No speech recogniser supports this language.")
	}
	return speech.Transcription{}, unavailable(attempts)
}

func (c *Chain) Synthesize(ctx context.Context, text, locale string) ([]byte, error) {
	if len(c.tts) == 0 {
		return nil, errUnconfigured
	}
	spoken := lang.PrepareSpeech(text, locale)
	if len([]rune(text)) <= 2500 && len([]rune(spoken)) > 2500 {
		spoken = text
	}
	var attempts []speech.Attempt
	supported := false
	for _, n := range c.tts {
		if !speech.Contains(n.Locales(), locale) {
			continue
		}
		supported = true
		if n.state(c.now()) == "open" {
			attempts = append(attempts, speech.Attempt{Provider: n.Name(), Outcome: "skipped_open"})
			continue
		}
		t0 := c.now()
		audio, err := n.Synthesize(ctx, spoken, locale)
		elapsed := c.now().Sub(t0)
		if err == nil {
			n.record(c.now(), "")
			c.record("tts", n.Name(), "ok", elapsed)
			return audio, nil
		}
		code, retry := errorCode(err)
		c.record("tts", n.Name(), code, elapsed)
		attempts = append(attempts, speech.Attempt{Provider: n.Name(), Outcome: code, LatencyMs: elapsed.Milliseconds()})
		if !retry {
			return nil, err
		}
		n.record(c.now(), code)
	}
	if !supported {
		return nil, fault.Invalid("UNSUPPORTED_LANGUAGE", "No speech voice supports this language.")
	}
	return nil, unavailable(attempts)
}

func (c *Chain) Status() speech.Status {
	now := c.now()
	s := speech.Status{Available: len(c.stt)+len(c.tts) > 0, Models: map[string]string{}, Languages: []string{}}
	names := []string{}
	languages := map[string]bool{}
	add := func(capability, name, model string, locales []string, b *breaker) {
		failures, code := b.snapshot()
		s.Providers = append(s.Providers, speech.ProviderStatus{Name: name, Capability: capability, Model: model,
			Locales: locales, Breaker: b.state(now), ConsecutiveFailures: failures, LastErrorCode: code})
		if !speech.Contains(names, name) {
			names = append(names, name)
		}
		if _, ok := s.Models[capability]; !ok {
			s.Models[capability] = name + ":" + model
		}
	}
	for _, n := range c.stt {
		add("stt", n.Name(), n.Model(), n.Locales(), &n.breaker)
		for _, l := range n.Locales() {
			if speech.SupportedLocale(l) {
				languages[l] = true
			}
		}
	}
	for _, n := range c.tts {
		add("tts", n.Name(), n.Model(), n.Locales(), &n.breaker)
	}
	for l := range languages {
		s.Languages = append(s.Languages, l)
	}
	sort.Strings(s.Languages)
	s.Provider = strings.Join(names, ",")
	if s.Provider == "" {
		s.Provider = "none"
	}
	return s
}

// Check probes every engine that can report its own reachability.
func (c *Chain) Check(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	probe := func(key string, engine any) {
		if checker, ok := engine.(Checker); ok {
			ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			out[key] = checker.Healthy(ctx)
		}
	}
	for _, n := range c.stt {
		probe("stt:"+n.Name(), n.Transcriber)
	}
	for _, n := range c.tts {
		probe("tts:"+n.Name(), n.Synthesizer)
	}
	return out
}
