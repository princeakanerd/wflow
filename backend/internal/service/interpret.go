package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

type voiceInput struct {
	Transcript      string         `json:"transcript"`
	Language        string         `json:"language"`
	Kind            string         `json:"kind"`
	Provider        *string        `json:"provider"`
	CapturedAt      *ward.Instant  `json:"capturedAt"`
	SessionID       string         `json:"sessionId"`
	ProposalID      string         `json:"proposalId"`
	ProposalVersion int            `json:"proposalVersion"`
	AudioClipID     string         `json:"audioClipId"`
	BedAssignments  map[int]string `json:"bedAssignments"`
	// Confidence is the recogniser's score for kind "speech", if known.
	Confidence *float64 `json:"confidence"`
}

func (app *Service) Interpret(ctx context.Context, actor ward.Actor, key string, body []byte) (any, error) {
	in, err := input.Decode[voiceInput](body)
	if err != nil {
		return nil, err
	}
	return app.interpret(ctx, actor, key, "voice", body, in, nil)
}

// interpret validates a transcript and turns it into a read-only answer or a
// proposal. fingerprint is the request representation used for idempotency;
// extra is merged into a stored mutation response (for example the
// transcription that produced it) so a replay returns the same content.
func (app *Service) interpret(ctx context.Context, actor ward.Actor, key, operation string, fingerprint []byte,
	in voiceInput, extra map[string]any) (any, error) {
	if in.Language == "" {
		in.Language = "hi-IN"
	}
	if in.Kind == "" {
		in.Kind = "typed"
	}
	if !speech.SupportedLocale(in.Language) || !slices.Contains([]string{"typed", "speech", "fixture"}, in.Kind) {
		return nil, fault.Invalid("INVALID_OPTION", "Language or source is unsupported.")
	}
	if !input.Label(in.Transcript, 1200) {
		return nil, fault.Invalid("INVALID_TEXT", "Enter a short command transcript.")
	}
	in.Transcript = strings.TrimSpace(in.Transcript)
	state, err := app.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	wall := app.clock()
	now := state.Now(wall)
	captured := now
	if in.CapturedAt != nil {
		captured = *in.CapturedAt
	}
	if captured.After(now.Time) {
		return nil, fault.Invalid("INVALID_TIME", "Capture time is in the future.")
	}
	if in.Confidence != nil && (*in.Confidence < 0 || *in.Confidence > 1) {
		return nil, fault.Invalid("INVALID_NUMBER", "Confidence must be between 0 and 1.")
	}
	cmd := speech.InterpretWith(in.Transcript, captured, speech.Options{Speech: in.Kind == "speech", Confidence: in.Confidence})
	app.metrics.Inc("pehli_interpretations_total", "Transcripts interpreted by resulting intent.", "intent", cmd.Intent)
	switch cmd.Intent {
	case "due":
		data := dueData(state, now)
		data["intent"] = cmd.Intent
		data["answer"] = ward.DueSummary(state.View(now))
		if cmd.Classifier != nil {
			// The answer was inferred: let the client say "I think you asked…".
			data["classifier"] = cmd.Classifier
		}
		return data, nil
	case "query", "handover":
		snapshot, err := state.Handover(now, cmd.Bed, wall)
		if err != nil {
			return nil, err
		}
		reply := map[string]any{"intent": cmd.Intent, "snapshot": snapshot}
		if cmd.Intent == "query" && cmd.Bed != 0 {
			if answer, err := state.BedSummary(cmd.Bed, now); err == nil {
				reply["answer"] = answer
			}
		}
		if cmd.Classifier != nil {
			reply["classifier"] = cmd.Classifier
		}
		if cmd.Bed != 0 {
			reply["bed"] = cmd.Bed
		}
		return reply, nil
	case "record", "stage", "confirm", "cancel", "correct", "doctor_informed", "undo":
		if err := actor.RequireWriter(); err != nil {
			return nil, err
		}
		data, err := app.store.Command(ctx, actor, key, operation, fingerprint,
			func(s *ward.State, audio Tx) (map[string]any, error) {
				wall := app.clock()
				if err := verifyVoiceAssignments(cmd, in.BedAssignments, state, s, captured); err != nil {
					return nil, err
				}
				data, err := voiceMutation(ctx, audio, s, actor, cmd, in, captured, s.Now(wall), wall)
				for k, v := range extra {
					if data != nil {
						data[k] = v
					}
				}
				return data, err
			})
		app.countCommand("voice:"+cmd.Intent, err)
		return data, err
	default:
		return cmd, nil
	}
}

func verifyVoiceAssignments(cmd speech.Command, expected map[int]string, before, after *ward.State, at ward.Instant) error {
	var beds []int
	if cmd.Intent == "record" {
		for _, entry := range cmd.Entries {
			beds = append(beds, entry.Bed)
		}
	} else if cmd.Bed != 0 && (cmd.Intent == "stage" || cmd.Intent == "undo" || cmd.Intent == "doctor_informed") {
		beds = append(beds, cmd.Bed)
	}
	for _, bed := range beds {
		original, current := before.AssignmentAt(bed, at), after.AssignmentAt(bed, at)
		if original != nil && (current == nil || original.ID != current.ID) || original == nil && current != nil ||
			expected != nil && (current == nil || expected[bed] != current.ID) {
			return fault.Conflict("STALE_ASSIGNMENT", "The bed assignment changed. Verify the patient.")
		}
	}
	return nil
}

func voiceMutation(ctx context.Context, audio Tx, s *ward.State, actor ward.Actor, cmd speech.Command, in voiceInput,
	captured, now ward.Instant, wall time.Time) (map[string]any, error) {
	src := &ward.SourceInput{Kind: in.Kind, Transcript: &in.Transcript,
		Language: &in.Language, Provider: in.Provider, CapturedAt: &captured}
	if cmd.Intent == "record" || cmd.Intent == "stage" || cmd.Intent == "undo" {
		pInput := ward.ProposalInput{Kind: cmd.Intent, SessionID: in.SessionID, Source: src,
			Entries: cmd.Entries, Bed: cmd.Bed, StageChange: cmd.StageChange, Ambiguities: cmd.Ambiguities}
		if cmd.Intent == "undo" {
			if err := s.PrepareVoiceUndo(actor, cmd.Bed, now, &pInput); err != nil {
				return nil, err
			}
		}
		p, err := s.Propose(actor, pInput, now, wall)
		if err != nil {
			return nil, err
		}
		if err := bindClip(ctx, audio, p, &p.Source, in.AudioClipID, wall); err != nil {
			return nil, err
		}
		data := ward.Preview(p, in.Language)
		data["intent"] = cmd.Intent
		return data, nil
	}
	if cmd.Intent == "doctor_informed" {
		a, err := s.VoiceAlert(cmd.Bed)
		if err != nil {
			return nil, err
		}
		item, err := s.RecordAlertEvent(actor, a.ID, ward.AlertInput{Type: cmd.Intent, ExpectedVersion: a.Version}, now)
		return map[string]any{"intent": cmd.Intent, "alert": item}, err
	}
	if !input.ID(in.ProposalID) {
		return nil, fault.Invalid("INVALID_ID", "Proposal ID must identify the pending read-back.")
	}
	ref := ward.ProposalRef{SessionID: in.SessionID, Version: in.ProposalVersion}
	p, err := s.PendingProposal(actor, in.ProposalID, ref, wall)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	switch cmd.Intent {
	case "confirm":
		data, err = commitResult(ctx, audio, s, actor, p, false, now, wall)
	case "cancel":
		p.Status = "cancelled"
		data = map[string]any{"proposal": p}
	case "correct":
		var updated *ward.Source
		updated, err = s.ReviseProposal(p, ward.RevisionInput{ProposalRef: ref, Value: *cmd.Value, Source: src}, now, wall)
		if err == nil {
			err = bindClip(ctx, audio, p, updated, in.AudioClipID, wall)
		}
		if err == nil {
			data = ward.Preview(p, in.Language)
		}
	}
	if err != nil {
		return nil, err
	}
	data["intent"] = cmd.Intent
	return data, nil
}
