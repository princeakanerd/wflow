package service

import (
	"context"
	"slices"
	"time"

	"pehli-saans/backend/internal/fault"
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
}

func (app *Service) Speak(ctx context.Context, actor ward.Actor, in SpeakInput) ([]byte, error) {
	if !speech.SupportedLocale(in.Language) {
		return nil, fault.Invalid("INVALID_OPTION", "Language is unsupported.")
	}
	in.Language = speech.ReadbackLocale(in.Language)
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
				message = item.Message
				if in.Language == "hi-IN" {
					message = item.MessageHindi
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
	release, err := app.reserveVoice(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return app.voice.Synthesize(ctx, message, in.Language)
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
