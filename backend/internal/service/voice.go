package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/langid"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// checker is implemented by voice providers that can probe their engines.
type checker interface {
	Check(context.Context) map[string]bool
}

// VoiceProviders reports each engine's configuration, breaker state and,
// where supported, a live reachability probe.
func (app *Service) VoiceProviders(ctx context.Context) map[string]any {
	out := map[string]any{"status": app.voice.Status()}
	if c, ok := app.voice.(checker); ok {
		out["reachable"] = c.Check(ctx)
	}
	return out
}

// VoiceCommandInput carries the non-audio parts of a voice command.
type VoiceCommandInput struct {
	Language       string
	SessionID      string
	Retain         bool
	CapturedAt     *ward.Instant
	BedAssignments map[int]string
}

// VoiceCommand transcribes one utterance and interprets it through the same
// proposal path as typed input. A retry with the same idempotency key and
// audio replays the stored result without transcribing again, so a retry can
// never yield a different transcript for an already-recorded command.
func (app *Service) VoiceCommand(ctx context.Context, actor ward.Actor, key string, audio []byte, mime string,
	in VoiceCommandInput) (any, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	if !input.ID(in.SessionID) {
		return nil, fault.Invalid("INVALID_ID", "Session ID must be a stable identifier.")
	}
	sum := sha256.Sum256(audio)
	fingerprint, err := json.Marshal(map[string]any{"audioSha256": hex.EncodeToString(sum[:]), "mime": mime,
		"language": in.Language, "sessionId": in.SessionID, "retain": in.Retain,
		"capturedAt": in.CapturedAt, "bedAssignments": in.BedAssignments})
	if err != nil {
		return nil, err
	}
	if stored, ok, err := app.store.Replay(ctx, actor, key, "voice-command", fingerprint); err != nil || ok {
		return stored, err
	}
	t, err := app.Transcribe(ctx, actor, audio, mime, in.Language, in.Retain)
	if err != nil {
		return nil, err
	}
	language := in.Language
	extra := map[string]any{"transcription": t}
	if language == speech.Auto {
		// The recogniser's own detection wins; the text detector backs it up.
		var det langid.Result
		language, det = speech.ResolveLanguage(speech.Auto, t.Language, t.Transcript, "hi-IN")
		extra["language"], extra["languageDetection"] = language, det
	}
	if !speech.SupportedLocale(t.Language) {
		// The engine heard another language: interpret with the requested
		// grammar but keep the detected language visible in the response.
		t.Language = language
	}
	provider := t.Provider + ":" + t.Model
	vi := VoiceInput{Transcript: t.Transcript, Language: language, Kind: "speech", Provider: &provider,
		CapturedAt: in.CapturedAt, SessionID: in.SessionID, AudioClipID: t.AudioClipID, BedAssignments: in.BedAssignments,
		Confidence: t.Confidence}
	result, err := app.interpret(ctx, actor, key, "voice-command", fingerprint, vi, extra)
	if err != nil {
		return nil, err
	}
	if raw, ok := result.(json.RawMessage); ok {
		return raw, nil
	}
	// Read-only answers are not stored as receipts; attach the transcript.
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := json.Unmarshal(encoded, &data); err != nil {
		return nil, err
	}
	for k, v := range extra {
		data[k] = v
	}
	return data, nil
}
