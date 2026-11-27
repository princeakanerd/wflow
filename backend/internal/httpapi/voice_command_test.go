package httpapi_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// countingVoice returns a fixed transcript and counts recogniser calls.
type countingVoice struct {
	transcript string
	calls      *atomic.Int32
}

func (v countingVoice) Status() speech.Status {
	return speech.Status{Available: true, Provider: "fixture", Languages: []string{"hi-IN"},
		Providers: []speech.ProviderStatus{{Name: "fixture", Capability: "stt", Breaker: "closed"}}}
}

func (v countingVoice) Transcribe(context.Context, []byte, string, string) (speech.Transcription, error) {
	v.calls.Add(1)
	c := 0.91
	return speech.Transcription{Transcript: v.transcript, Language: "hi-IN", Provider: "fixture", Model: "m",
		Confidence: &c, ConfidenceScope: "fixture"}, nil
}

func (v countingVoice) Synthesize(context.Context, string, string) ([]byte, error) {
	return nil, fault.New(503, "VOICE_UNCONFIGURED", "no tts")
}

func TestVoiceCommandTranscribesOnceAndProposes(t *testing.T) {
	calls := &atomic.Int32{}
	a := newTestAPI(t, countingVoice{transcript: "बेड तीन, धड़कन एक सौ चालीस", calls: calls}, nil)
	headers := map[string]string{"Content-Type": "audio/wav", "Idempotency-Key": "cmd-1"}
	first := a.send(t, "POST", "/voice/command?sessionId=vc&language=hi-IN", fixtureWAV, headers)
	first.require(t, 200)
	body := first.object(t)
	p := asProposal(t, first)
	transcription, _ := body["transcription"].(map[string]any)
	if body["intent"] != "record" || len(p.Entries) != 1 || p.Entries[0].Bed != 3 ||
		p.Entries[0].Readings[0].Value != 140.0 || transcription["provider"] != "fixture" {
		t.Fatalf("unexpected voice command result: %s", first.body)
	}
	if p.Source.Kind != "speech" || p.Source.Provider == nil || *p.Source.Provider != "fixture:m" {
		t.Fatalf("speech provenance missing: %+v", p.Source)
	}
	// A retry with the same key and audio replays without transcribing again.
	again := a.send(t, "POST", "/voice/command?sessionId=vc&language=hi-IN", fixtureWAV, headers)
	again.require(t, 200)
	if calls.Load() != 1 || asProposal(t, again).ID != p.ID {
		t.Fatalf("retry re-transcribed (%d calls) or changed the proposal", calls.Load())
	}
	// The same key with different audio is a conflict, not a new command.
	other := append([]byte{}, fixtureWAV...)
	other[len(other)-1] = 1
	conflict := a.send(t, "POST", "/voice/command?sessionId=vc&language=hi-IN", other, headers)
	conflict.require(t, 409)
	if conflict.errorCode(t) != "IDEMPOTENCY_CONFLICT" || calls.Load() != 1 {
		t.Fatal("conflicting retry must not transcribe")
	}
}

func TestVoiceCommandGuards(t *testing.T) {
	calls := &atomic.Int32{}
	a := newTestAPI(t, countingVoice{transcript: "bed 3 fhr 140", calls: calls}, nil)
	h := func(key string) map[string]string {
		return map[string]string{"Content-Type": "audio/wav", "Idempotency-Key": key}
	}
	long := a.send(t, "POST", "/voice/command?sessionId=g1", silentWAV(16000*31), h("g1"))
	long.require(t, 413)
	if long.errorCode(t) != "AUDIO_TOO_LONG" {
		t.Fatal("31 s utterance accepted")
	}
	bad := a.send(t, "POST", "/voice/command?sessionId=g2", []byte("not a wav file at all, honestly"), h("g2"))
	bad.require(t, 422)
	a.send(t, "POST", "/voice/command?sessionId=g3&language=fr-FR", fixtureWAV, h("g3")).require(t, 422)
	a.send(t, "POST", "/voice/command?sessionId=", fixtureWAV, h("g4")).require(t, 422)
	a.send(t, "POST", "/voice/command?sessionId=g5&capturedAt=yesterday", fixtureWAV, h("g5")).require(t, 422)
	if calls.Load() != 0 {
		t.Fatalf("invalid requests reached the recogniser %d times", calls.Load())
	}
	observer := a.send(t, "POST", "/voice/command?sessionId=g6", fixtureWAV,
		map[string]string{"Content-Type": "audio/wav", "Idempotency-Key": "g6", "Authorization": "Bearer observer-test"})
	observer.require(t, 403)
}

func TestVoiceCommandReadOnlyQueryAttachesTranscript(t *testing.T) {
	calls := &atomic.Int32{}
	a := newTestAPI(t, countingVoice{transcript: "kiski dhadkan baaki hai", calls: calls}, nil)
	res := a.send(t, "POST", "/voice/command?sessionId=q1", fixtureWAV,
		map[string]string{"Content-Type": "audio/wav", "Idempotency-Key": "q1"})
	res.require(t, 200)
	body := res.object(t)
	if body["intent"] != "due" || body["transcription"] == nil || body["tasks"] == nil {
		t.Fatalf("unexpected query result: %s", res.body)
	}
}

func TestVoiceProvidersEndpoint(t *testing.T) {
	a := newTestAPI(t, countingVoice{calls: &atomic.Int32{}}, nil)
	res := a.get(t, "/voice/providers")
	res.require(t, 200)
	status, _ := res.object(t)["status"].(map[string]any)
	if status["provider"] != "fixture" {
		t.Fatalf("unexpected providers body: %s", res.body)
	}
	_ = ward.Actor{}
}

func TestAmbiguityThroughInterpret(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	res := a.post(t, "/voice/interpret", map[string]any{"sessionId": "amb", "kind": "speech",
		"transcript": "बेड चार, धड़कन एक सौ चार", "confidence": 0.42, "language": "hi-IN"})
	res.require(t, 200)
	p := asProposal(t, res)
	found := map[string]bool{}
	for _, amb := range p.Ambiguities {
		found[amb.Code] = true
	}
	if !found["LOW_CONFIDENCE"] || !found["CONFUSABLE_NUMBER"] {
		t.Fatalf("ambiguities not stored: %+v", p.Ambiguities)
	}
	readback, _ := res.object(t)["readback"].(map[string]any)
	hindi, _ := readback["hi-IN"].([]any)
	line, _ := hindi[0].(map[string]any)
	if text, _ := line["text"].(string); !strings.Contains(text, "जाँचें") || !strings.Contains(text, "Pooja") {
		t.Fatalf("read-back lacks verification or identity cue: %v", line)
	}
	bad := a.post(t, "/voice/interpret", map[string]any{"sessionId": "amb2", "kind": "speech",
		"transcript": "Bed 4 FHR 140", "confidence": 1.5})
	bad.require(t, 422)
}
