package stream

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"pehli-saans/backend/internal/dictation"
	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/telemetry"
)

// Start is the client's first message.
type Start struct {
	Type       string `json:"type"`
	Language   string `json:"language"`
	SampleRate int    `json:"sampleRate"`
	SessionID  string `json:"sessionId"`
	Interpret  bool   `json:"interpret"`
	// Mode is "command" (default) or "dictation": dictation finals become
	// formatted note text and are never interpreted [BFR-DIC-02].
	Mode           string         `json:"mode,omitempty"`
	Partials       *bool          `json:"partials,omitempty"`
	BedAssignments map[int]string `json:"bedAssignments,omitempty"`
}

// SampleRates are the accepted PCM rates.
var SampleRates = []int{8000, 16000, 22050, 24000, 44100, 48000}

// Engine performs recognition and interpretation for a stream.
type Engine interface {
	// Transcribe recognises one WAV segment without side effects.
	Transcribe(ctx context.Context, wav []byte, language string) (speech.Transcription, error)
	// Command transcribes and interprets one utterance idempotently under key.
	Command(ctx context.Context, key string, wav []byte, start Start) (result any, t speech.Transcription, err error)
}

// Conn is the transport: a WebSocket in production, a fake in tests.
type Conn interface {
	// Read returns the next message; binary reports a PCM frame.
	Read(ctx context.Context) (binary bool, data []byte, err error)
	// Write sends one JSON event. It must be safe for concurrent use.
	Write(ctx context.Context, event any) error
}

// Limits bound a stream [BFR-STR-05].
type Limits struct {
	Session        time.Duration
	Idle           time.Duration
	PartialEvery   time.Duration
	BusyRetryUntil time.Duration
}

func DefaultLimits() Limits {
	return Limits{Session: 10 * time.Minute, Idle: 30 * time.Second, PartialEvery: 1500 * time.Millisecond,
		BusyRetryUntil: 5 * time.Second}
}

// Event is one server message.
type Event map[string]any

// Close codes reported by Run so the transport can close accordingly.
var (
	ErrProtocol = errors.New("protocol violation")
	ErrIdle     = errors.New("idle timeout")
	ErrTooLong  = errors.New("session limit reached")
)

type job struct {
	utterance int
	seg       *Segment
	partial   bool
}

type session struct {
	conn    Conn
	engine  Engine
	limits  Limits
	metrics *telemetry.Registry
	start   Start
	vad     *VAD

	utterance int
	// streamID makes each mic connection's keys unique: the utterance
	// counter restarts at 1 on every connection while the session stays
	// the same, so "session-u1" alone collided with the previous press.
	streamID      string
	lastPartialMs int
	finals        chan job
	partials      chan job
	busy          atomic.Bool
	finalised     sync.Map // utterance → true once its final is queued
}

// Run serves one stream until the client stops, the connection fails or a
// limit is reached. It returns nil after a clean stop.
func Run(ctx context.Context, conn Conn, engine Engine, limits Limits, metrics *telemetry.Registry) error {
	ctx, cancel := context.WithTimeout(ctx, limits.Session)
	defer cancel()
	s := &session{conn: conn, engine: engine, limits: limits, metrics: metrics,
		finals: make(chan job, 8), partials: make(chan job, 1)}
	if err := s.handshake(ctx); err != nil {
		return err
	}
	metrics.Gauge("pehli_stream_active", "Open recognition streams.", 1)
	defer metrics.Gauge("pehli_stream_active", "Open recognition streams.", -1)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.work(ctx)
	}()
	err := s.read(ctx)
	if err == nil {
		s.handle(ctx, s.vad.Flush())
	}
	close(s.finals)
	wg.Wait()
	if err == nil {
		err = s.emit(ctx, Event{"type": "stopped", "utterances": s.utterance})
	} else {
		code := "STREAM_CLOSED"
		switch {
		case errors.Is(err, ErrIdle):
			code = "IDLE_TIMEOUT"
		case errors.Is(err, ErrTooLong), errors.Is(ctx.Err(), context.DeadlineExceeded):
			code, err = "SESSION_LIMIT", ErrTooLong
		case errors.Is(err, ErrProtocol):
			code = "PROTOCOL_ERROR"
		}
		_ = s.emit(context.WithoutCancel(ctx), Event{"type": "error", "code": code, "message": err.Error()})
	}
	return err
}

func (s *session) emit(ctx context.Context, e Event) error { return s.conn.Write(ctx, e) }

func (s *session) fail(ctx context.Context, code, message string) error {
	_ = s.emit(ctx, Event{"type": "error", "code": code, "message": message})
	return fmt.Errorf("%w: %s", ErrProtocol, message)
}

func (s *session) handshake(ctx context.Context) error {
	readCtx, cancel := context.WithTimeout(ctx, s.limits.Idle)
	defer cancel()
	isBinary, data, err := s.conn.Read(readCtx)
	if err != nil {
		return err
	}
	if isBinary {
		return s.fail(ctx, "START_REQUIRED", "Send a start message before audio.")
	}
	var start Start
	if err := json.Unmarshal(data, &start); err != nil || start.Type != "start" {
		return s.fail(ctx, "START_REQUIRED", "The first message must be {\"type\":\"start\",...}.")
	}
	if start.Language == "" {
		start.Language = "hi-IN"
	}
	if start.SampleRate == 0 {
		start.SampleRate = 16000
	}
	switch {
	case !speech.ValidLanguage(start.Language):
		return s.fail(ctx, "INVALID_OPTION", "Language is unsupported.")
	case !slices.Contains(SampleRates, start.SampleRate):
		return s.fail(ctx, "INVALID_SAMPLE_RATE", fmt.Sprintf("sampleRate must be one of %v.", SampleRates))
	case !input.ID(start.SessionID):
		return s.fail(ctx, "INVALID_ID", "Session ID must be a stable identifier.")
	case start.Mode != "" && start.Mode != "command" && start.Mode != "dictation":
		return s.fail(ctx, "INVALID_OPTION", "mode must be command or dictation.")
	case start.Mode == "dictation" && start.Interpret:
		return s.fail(ctx, "INVALID_OPTION", "Dictation is never interpreted; omit interpret.")
	}
	s.start = start
	cfg := DefaultVAD(start.SampleRate)
	s.vad = NewVAD(cfg)
	return s.emit(ctx, Event{"type": "ready", "sampleRate": start.SampleRate, "format": "pcm_s16le_mono",
		"language": start.Language, "interpret": start.Interpret, "maxUtteranceMs": cfg.MaxUtteranceMs,
		"endSilenceMs": cfg.EndSilenceMs, "sessionLimitSeconds": int(s.limits.Session.Seconds())})
}

// read consumes messages until stop; it never blocks on recognition except
// through the bounded final queue, which applies backpressure.
func (s *session) read(ctx context.Context) error {
	var odd []byte
	for {
		readCtx, cancel := context.WithTimeout(ctx, s.limits.Idle)
		isBinary, data, err := s.conn.Read(readCtx)
		idle := errors.Is(readCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil
		cancel()
		switch {
		case idle:
			return ErrIdle
		case ctx.Err() != nil:
			return ErrTooLong
		case err != nil:
			return err
		}
		if !isBinary {
			var msg struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(data, &msg) != nil || msg.Type != "stop" {
				return s.fail(ctx, "UNKNOWN_MESSAGE", "Only binary PCM frames and {\"type\":\"stop\"} are accepted.")
			}
			return nil
		}
		data = append(odd, data...)
		samples := make([]int16, len(data)/2)
		for i := range samples {
			samples[i] = int16(binary.LittleEndian.Uint16(data[2*i:]))
		}
		odd = append([]byte(nil), data[len(samples)*2:]...)
		s.handle(ctx, s.vad.Write(samples))
		s.maybePartial(ctx)
	}
}

func (s *session) handle(ctx context.Context, events []VADEvent) {
	for _, e := range events {
		switch e.Kind {
		case SpeechStart:
			s.utterance++
			s.lastPartialMs = 0
			_ = s.emit(ctx, Event{"type": "speech_start", "utterance": s.utterance, "atMs": e.AtMs})
		case Dropped:
			s.metrics.Inc("pehli_stream_segments_dropped_total", "Segments too short to be speech.")
			_ = s.emit(ctx, Event{"type": "speech_end", "utterance": s.utterance, "atMs": e.AtMs,
				"dropped": true, "reason": "too_short"})
		case SpeechEnd:
			_ = s.emit(ctx, Event{"type": "speech_end", "utterance": s.utterance, "atMs": e.AtMs,
				"dropped": false, "cut": e.Segment.Cut})
			s.finalised.Store(s.utterance, true)
			select {
			case s.finals <- job{utterance: s.utterance, seg: e.Segment}:
			case <-ctx.Done():
			}
		}
	}
}

func (s *session) maybePartial(ctx context.Context) {
	if s.start.Partials != nil && !*s.start.Partials || !s.vad.InSpeech() {
		return
	}
	voiced := s.vad.SpeechMs()
	if voiced < 1000 || voiced-s.lastPartialMs < int(s.limits.PartialEvery.Milliseconds()) {
		return
	}
	s.lastPartialMs = voiced
	if s.busy.Load() {
		s.metrics.Inc("pehli_stream_partials_skipped_total", "Partials skipped because recognition was busy.")
		return
	}
	select {
	case s.partials <- job{utterance: s.utterance, seg: &Segment{Samples: s.vad.Current()}, partial: true}:
	default:
		s.metrics.Inc("pehli_stream_partials_skipped_total", "Partials skipped because recognition was busy.")
	}
}

// work runs recognition one job at a time, finals first.
func (s *session) work(ctx context.Context) {
	for {
		select {
		case j, ok := <-s.finals:
			if !ok {
				return
			}
			s.final(ctx, j)
			continue
		default:
		}
		select {
		case j, ok := <-s.finals:
			if !ok {
				return
			}
			s.final(ctx, j)
		case j := <-s.partials:
			s.partial(ctx, j)
		}
	}
}

func (s *session) partial(ctx context.Context, j job) {
	s.busy.Store(true)
	defer s.busy.Store(false)
	t, err := s.engine.Transcribe(ctx, speech.EncodeWAV(j.seg.Samples, s.start.SampleRate), s.start.Language)
	if _, done := s.finalised.Load(j.utterance); err != nil || done {
		return // a partial is best-effort and stale once its final is queued
	}
	_ = s.emit(ctx, Event{"type": "partial", "utterance": j.utterance, "transcript": t.Transcript, "actionable": false})
}

// retryBusy repeats a call refused with VOICE_BUSY until BusyRetryUntil.
func retryBusy[T any](ctx context.Context, until time.Duration, call func() (T, error)) (T, error) {
	deadline := time.Now().Add(until)
	for {
		v, err := call()
		var f *fault.Error
		if err == nil || !errors.As(err, &f) || f.Code != "VOICE_BUSY" || time.Now().After(deadline) {
			return v, err
		}
		select {
		case <-ctx.Done():
			return v, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func (s *session) final(ctx context.Context, j job) {
	s.busy.Store(true)
	defer s.busy.Store(false)
	s.metrics.Inc("pehli_stream_utterances_total", "Utterances finalised by voice activity detection.")
	wav := speech.EncodeWAV(j.seg.Samples, s.start.SampleRate)
	timing := Event{"startMs": j.seg.StartMs, "endMs": j.seg.EndMs, "speechMs": j.seg.SpeechMs}
	if !s.start.Interpret {
		t, err := retryBusy(ctx, s.limits.BusyRetryUntil, func() (speech.Transcription, error) {
			return s.engine.Transcribe(ctx, wav, s.start.Language)
		})
		if s.finalEvent(ctx, j, t, timing, err) && s.start.Mode == "dictation" {
			_ = s.emit(ctx, Event{"type": "dictation", "utterance": j.utterance, "text": dictation.Format("", t.Transcript)})
		}
		return
	}
	type out struct {
		result any
		t      speech.Transcription
	}
	if s.streamID == "" {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		s.streamID = hex.EncodeToString(b)
	}
	key := fmt.Sprintf("%s-%s-u%d", s.start.SessionID, s.streamID, j.utterance)
	o, err := retryBusy(ctx, s.limits.BusyRetryUntil, func() (out, error) {
		r, t, err := s.engine.Command(ctx, key, wav, s.start)
		return out{r, t}, err
	})
	if s.finalEvent(ctx, j, o.t, timing, err) {
		_ = s.emit(ctx, Event{"type": "interpretation", "utterance": j.utterance, "idempotencyKey": key, "result": o.result})
	}
}

func (s *session) finalEvent(ctx context.Context, j job, t speech.Transcription, timing Event, err error) bool {
	if err != nil {
		code, message := "RECOGNITION_FAILED", "The utterance could not be recognised. Please repeat."
		var f *fault.Error
		if errors.As(err, &f) {
			code, message = f.Code, f.Message
		}
		_ = s.emit(ctx, Event{"type": "error", "utterance": j.utterance, "code": code, "message": message})
		return false
	}
	_ = s.emit(ctx, Event{"type": "final", "utterance": j.utterance, "transcript": t.Transcript,
		"transcription": t, "timing": timing, "cut": j.seg.Cut})
	return true
}
