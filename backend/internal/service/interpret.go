package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"pehli-saans/backend/internal/assistant"
	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/langid"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func (app *Service) Interpret(ctx context.Context, actor ward.Actor, key string, body []byte) (any, error) {
	in, err := input.Decode[VoiceInput](body)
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
	in VoiceInput, extra map[string]any) (any, error) {
	if in.Language == "" {
		in.Language = "hi-IN"
	}
	if in.Kind == "" {
		in.Kind = "typed"
	}
	detection := langid.Result{}
	if in.Language == speech.Auto {
		fallback := "hi-IN"
		if speech.TextLocale(in.FallbackLanguage) {
			fallback = in.FallbackLanguage
		}
		in.Language, detection = speech.ResolveLanguage(speech.Auto, "", in.Transcript, fallback)
	}
	// tag records how the language was chosen on every reply.
	tag := func(m map[string]any) map[string]any {
		if detection.Method != "" && m != nil {
			m["language"], m["languageDetection"] = in.Language, detection
		}
		return m
	}
	if detection.Method != "" {
		merged := map[string]any{"language": in.Language, "languageDetection": detection}
		for k, v := range extra {
			merged[k] = v
		}
		extra = merged
	}
	if !speech.TextLocale(in.Language) || !slices.Contains([]string{"typed", "speech", "dictation", "fixture"}, in.Kind) {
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
	if in.Kind == "dictation" {
		// Text a dictation app (Wispr Flow, a keyboard microphone) typed into
		// the box: speech, through a recogniser whose confidence we never
		// see. It is read back as unverified, whatever the client claims
		// [BFR-LNG-17].
		in.Confidence = nil
	}
	opts := speech.Options{Speech: in.Kind == "speech" || in.Kind == "dictation", Confidence: in.Confidence,
		Unvalidated: in.Kind == "speech" && !speech.SupportedLocale(in.Language)}
	var cmd speech.Command
	var reading *assistant.CommandReading
	understood := false
	if in.ProposalID != "" {
		// A read-back is waiting: a bare yes or no in any language answers
		// it at once, whatever language the nurse selected.
		if intent := universalReply(in.Transcript); intent != "" {
			cmd, understood = speech.Command{Intent: intent}, true
		}
	}
	if !understood && in.Kind != "fixture" {
		// The language model reads the command and asks only for what is
		// missing [BFR-LNG-21]; without it, the grammar below decides.
		var reply map[string]any
		cmd, reply, understood, reading = app.understandCommand(ctx, state, &in, captured, now, opts)
		if reply != nil {
			return tag(reply), nil
		}
	}
	if !understood {
		cmd = speech.InterpretLocale(in.Transcript, in.Language, captured, opts)
		if in.ProposalID != "" && cmd.Intent != "confirm" && cmd.Intent != "cancel" {
			if intent := universalReply(in.Transcript); intent != "" {
				cmd = speech.Command{Intent: intent}
			}
		}
		if cmd.Intent == "record" {
			app.pendingCommands.clear(in.SessionID)
		}
	}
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
		return tag(data), nil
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
		return tag(reply), nil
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
		if cmd.Intent == "other" {
			// A phrasebook line for the mother is a read-only answer.
			if id, ok := MatchPhrase(in.Transcript); ok {
				texts := map[string]string{}
				for _, l := range i18n.Locales() {
					texts[l] = i18n.Get(l).Phrases[id]
				}
				return tag(map[string]any{"intent": "phrase", "phrase": id, "texts": texts}), nil
			}
		}
		if reading != nil && (cmd.Intent == "other" || cmd.Intent == "clarify" && (reading.Intent == "note" || cmd.Code == "REPEAT_COMMAND")) {
			// Not a chart command: answer what she said instead of
			// "that is not on the chart" [BFR-LNG-22].
			if reply := assistantReply(state, in, *reading, now); reply != nil {
				return tag(reply), nil
			}
		}
		if detection.Method == "" {
			return cmd, nil
		}
		raw, err := json.Marshal(cmd)
		if err != nil {
			return nil, err
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, err
		}
		return tag(m), nil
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

func voiceMutation(ctx context.Context, audio Tx, s *ward.State, actor ward.Actor, cmd speech.Command, in VoiceInput,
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

// romanReplies are the yes and no words nurses type or say in Latin script
// across Indian languages.
var romanReplies = map[string]string{
	"ha": "confirm", "haa": "confirm", "haan": "confirm", "han": "confirm", "hanji": "confirm", "haanji": "confirm",
	"ha ji": "confirm", "haan ji": "confirm", "ji": "confirm", "ji haan": "confirm", "yes": "confirm", "yeah": "confirm",
	"yep": "confirm", "ok": "confirm", "okay": "confirm", "theek hai": "confirm", "thik hai": "confirm", "sahi": "confirm",
	"sahi hai": "confirm", "correct": "confirm", "right": "confirm", "save": "confirm", "save it": "confirm", "ho": "confirm", "confirm": "confirm", "confirmed": "confirm",
	"aam": "confirm", "avunu": "confirm", "houdu": "confirm", "athe": "confirm", "hoy": "confirm",
	"na": "cancel", "naa": "cancel", "nahi": "cancel", "nahin": "cancel", "nahi ji": "cancel", "no": "cancel", "nope": "cancel",
	"galat": "cancel", "galat hai": "cancel", "wrong": "cancel", "cancel": "cancel", "mat karo": "cancel", "illai": "cancel",
	"kadu": "cancel", "illa": "cancel", "nako": "cancel",
}

// replyFillers are words said around a yes or no that do not change it.
var replyFillers = map[string]bool{"confirm": true, "confirmed": true, "please": true, "it": true, "that": true, "is": true,
	"karo": true, "kar": true, "do": true, "dijiye": true, "kijiye": true, "hai": true, "ji": true, "bilkul": true,
	"sister": true, "ma'am": true, "madam": true, "go": true, "ahead": true, "this": true, "save": true, "yes": true,
	"sahi": true, "theek": true, "thik": true}

// universalReply recognises a bare yes or no in any of the fifteen
// languages: the catalogues' own Yes and No, and romanReplies. It is only
// consulted while a read-back is waiting, so a lone "ha" cannot become a
// command anywhere else.
func universalReply(text string) string {
	t := strings.ToLower(strings.Trim(strings.TrimSpace(text), ".!?।۔,؟ "))
	t = strings.Join(strings.Fields(strings.NewReplacer(",", " ", "!", " ", ".", " ").Replace(t)), " ")
	if intent, ok := romanReplies[t]; ok {
		return intent
	}
	// A yes or no with the usual words around it ("yes, confirm", "haan
	// save karo", "no, cancel it"): every word is a reply word or a filler,
	// and all the reply words agree.
	got := ""
	for _, w := range strings.Fields(t) {
		intent, reply := romanReplies[w]
		switch {
		case reply && (got == "" || got == intent):
			got = intent
		case reply:
			return "" // "yes no": ask again
		case !replyFillers[w]:
			return ""
		}
	}
	if got != "" {
		return got
	}
	for _, l := range i18n.Locales() {
		c := i18n.Get(l)
		switch t {
		case strings.ToLower(c.FollowUpText("yes")):
			return "confirm"
		case strings.ToLower(c.FollowUpText("no")):
			return "cancel"
		}
	}
	return ""
}
