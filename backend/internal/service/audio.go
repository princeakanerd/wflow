package service

import (
	"context"
	"slices"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func (app *Service) reserveVoice(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case app.voiceSlots <- struct{}{}:
		return func() { <-app.voiceSlots }, nil
	default:
		return nil, fault.New(429, "VOICE_BUSY", "Voice service is busy. Try again shortly.")
	}
}

func (app *Service) Transcribe(ctx context.Context, actor ward.Actor, payload []byte, kind, locale string, retain bool) (speech.Transcription, error) {
	release, err := app.reserveVoice(ctx)
	if err != nil {
		return speech.Transcription{}, err
	}
	defer release()
	if err := checkAudio(payload, kind); err != nil {
		return speech.Transcription{}, err
	}
	result, err := app.voice.Transcribe(ctx, payload, kind, locale)
	if err != nil {
		return speech.Transcription{}, err
	}
	if retain {
		s, err := app.store.Load(ctx)
		if err != nil {
			return speech.Transcription{}, err
		}
		wall := app.clock()
		intent := speech.InterpretLocale(result.Transcript, locale, s.Now(wall), speech.Options{}).Intent
		if slices.Contains([]string{"record", "stage", "correct"}, intent) {
			result.AudioClipID, err = app.store.StageClip(ctx, actor.ID, result.Transcript, kind, payload, wall)
			if err != nil {
				return speech.Transcription{}, err
			}
		}
	}
	return result, nil
}

type SpeakInput struct {
	ProposalID string `json:"proposalId"`
	AlertID    string `json:"alertId"`
	ward.ProposalRef
	Language string `json:"language"`
	Bed      int    `json:"bed"`
	// NarrationID speaks a narration chunk (the current one unless Chunk
	// is set) [BFR-ACC-02]. The server only ever speaks its own text.
	NarrationID string `json:"narrationId,omitempty"`
	Chunk       *int   `json:"chunk,omitempty"`
	// Rate is the speaking rate, 0.6–1.6; 0 keeps the default.
	Rate float64 `json:"rate,omitempty"`
	// Counselling or Phrase speaks a catalogued script or phrasebook line in
	// Language, for the mother or family [BFR-PAT-01, BFR-INT-01].
	Counselling string `json:"counselling,omitempty"`
	Phrase      string `json:"phrase,omitempty"`
	// Prompt speaks a short line of the app's own wording in Language: a
	// question back to the nurse ("Which bed?"), a chart answer, an error.
	// It is never a read-back, so nothing is saved from it; read-backs and
	// alerts are always spoken from the server's own text.
	Prompt string `json:"prompt,omitempty"`
}

func (app *Service) Speak(ctx context.Context, actor ward.Actor, in SpeakInput) ([]byte, error) {
	// Speech output exists in every catalogue language, even those whose
	// commands are not yet interpreted.
	if !i18n.Has(in.Language) {
		return nil, fault.Invalid("INVALID_OPTION", "Language is unsupported.")
	}
	in.Language = speech.ReadbackLocale(in.Language)
	if in.Prompt != "" {
		if in.ProposalID != "" || in.AlertID != "" || in.NarrationID != "" || in.Counselling != "" || in.Phrase != "" {
			return nil, fault.Invalid("INVALID_FIELDS", "A prompt is spoken on its own.")
		}
		if !input.Label(in.Prompt, 2500) {
			return nil, fault.Invalid("INVALID_TEXT", "The prompt is empty or too long.")
		}
		return app.synthesize(speech.WithRate(ctx, in.Rate), in.Prompt, in.Language)
	}
	if in.Rate != 0 && (in.Rate < speech.MinRate || in.Rate > speech.MaxRate) {
		return nil, fault.Invalid("INVALID_NUMBER", "rate must be from 0.6 to 1.6.")
	}
	ctx = speech.WithRate(ctx, in.Rate)
	if in.Counselling != "" || in.Phrase != "" {
		c := i18n.Get(in.Language)
		text := c.Counselling[in.Counselling]
		if in.Phrase != "" {
			text = c.Phrases[in.Phrase]
		}
		if text == "" || in.Counselling != "" && in.Phrase != "" {
			return nil, fault.Invalid("INVALID_OPTION", "Select one known counselling topic or phrase.")
		}
		return app.synthesize(ctx, text, in.Language)
	}
	if in.NarrationID != "" {
		if in.AlertID != "" || in.ProposalID != "" {
			return nil, fault.Invalid("INVALID_FIELDS", "Select one narration, alert or proposal read-back.")
		}
		text, locale, err := app.narrationText(actor, in.NarrationID, in.Chunk)
		if err != nil {
			return nil, err
		}
		return app.synthesize(ctx, text, locale)
	}
	var message string
	if in.AlertID != "" {
		if in.ProposalID != "" || in.SessionID != "" || in.Version != 0 || in.Bed != 0 {
			return nil, fault.Invalid("INVALID_FIELDS", "Select one alert or one proposal read-back.")
		}
		s, now, err := app.store.Snapshot(ctx, app.clock)
		if err != nil {
			return nil, err
		}
		for _, item := range s.Notifications(now) {
			if item.AlertID == in.AlertID {
				message = item.Messages[in.Language]
				if message == "" {
					message = item.Message
				}
				break
			}
		}
		if message == "" {
			return nil, fault.Conflict("ALERT_NOT_READY", "This alert is not waiting for audio playback.")
		}
	} else {
		s, err := app.store.Load(ctx)
		if err != nil {
			return nil, err
		}
		p, err := s.PendingProposal(actor, in.ProposalID, in.ProposalRef, app.clock())
		if err != nil {
			return nil, err
		}
		for _, line := range ward.Readback(p, in.Language) {
			if line.Bed == in.Bed {
				message = line.Text
				break
			}
		}
		if message == "" {
			return nil, fault.Invalid("BED_NOT_IN_PROPOSAL", "This bed is not in the read-back.")
		}
	}
	return app.synthesize(ctx, message, in.Language)
}

func (app *Service) synthesize(ctx context.Context, text, locale string) ([]byte, error) {
	release, err := app.reserveVoice(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return app.voice.Synthesize(ctx, text, locale)
}

func bindClip(ctx context.Context, audio Tx, p *ward.Proposal, src *ward.Source, clipID string, now time.Time) error {
	if clipID == "" {
		return nil
	}
	if src.Kind != "speech" || src.Transcript == nil || !input.ID(clipID) {
		return fault.Invalid("INVALID_SOURCE", "An audio clip requires a speech source.")
	}
	bound, err := audio.BindClip(ctx, clipID, p.ID, p.ActorID, *src.Transcript, now)
	if err != nil {
		return err
	}
	if !bound {
		return fault.Conflict("AUDIO_CLIP_UNAVAILABLE", "The source clip is unavailable or does not match.")
	}
	src.AudioClipID = clipID
	return nil
}

func retainClips(ctx context.Context, audio Tx, result ward.RecordResult, now time.Time) error {
	sources := []*ward.Source{&result.Proposal.Source}
	for _, o := range result.Observations {
		sources = append(sources, &o.Source)
		if o.RevisionSource != nil {
			sources = append(sources, o.RevisionSource)
		}
	}
	retained := map[string]bool{}
	for _, src := range sources {
		if src.AudioClipID == "" {
			continue
		}
		ok, known := retained[src.AudioClipID]
		if !known {
			var err error
			ok, err = audio.RetainClip(ctx, src.AudioClipID, result.Proposal.ID, now)
			if err != nil {
				return err
			}
			retained[src.AudioClipID] = ok
		}
		src.AudioAvailable = ok
	}
	return nil
}

// MaxUtteranceSeconds bounds one spoken command [AUD-007].
const MaxUtteranceSeconds = 30

// checkAudio validates WAV uploads before any engine is called. Compressed
// formats are bounded by the upload size limit instead.
func checkAudio(payload []byte, mime string) error {
	if mime != "audio/wav" && mime != "audio/x-wav" && mime != "audio/wave" {
		return nil
	}
	info, err := speech.InspectWAV(payload)
	if err != nil {
		return fault.Invalid("INVALID_AUDIO", "The WAV upload is malformed.")
	}
	if info.Seconds > MaxUtteranceSeconds {
		return fault.New(413, "AUDIO_TOO_LONG", "Please repeat in a shorter phrase (30 seconds at most).")
	}
	if info.Seconds < 0.2 {
		return fault.Invalid("NO_SPEECH", "The recording is too short. Please repeat.")
	}
	return nil
}
