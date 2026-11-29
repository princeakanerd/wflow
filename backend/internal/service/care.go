package service

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"slices"
	"strings"
	"time"
	"unicode"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/fhir"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/messaging"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// Care continuity after the labour room [BFR-SEN, BFR-FHR, BFR-ABD, BFR-FUP]:
// the Labour Sentinel's look-ahead, the FHIR export, and postpartum
// follow-up with the mother's ASHA.

// FollowUpConfig configures postpartum follow-up messaging.
type FollowUpConfig struct {
	Channel messaging.Channel
	// Voice places calls to mothers enrolled for calls; nil disables them.
	Voice           messaging.Channel
	Facility        string // overrides the ward name in greetings
	EmergencyNumber string // spoken in danger advice, e.g. 108
	// WebhookSecret verifies inbound WhatsApp webhooks; VerifyToken answers
	// Meta's subscription challenge.
	WebhookSecret, VerifyToken string
}

// WithFollowUps attaches follow-up messaging. Without it the simulator is used.
func (app *Service) WithFollowUps(cfg FollowUpConfig) *Service {
	if cfg.Channel == nil {
		cfg.Channel = messaging.Simulator{}
	}
	if cfg.EmergencyNumber == "" {
		cfg.EmergencyNumber = "108"
	}
	app.followUps = cfg
	return app
}

func (app *Service) followUpConfig() FollowUpConfig {
	if app.followUps.Channel == nil {
		return FollowUpConfig{Channel: messaging.Simulator{}, EmergencyNumber: "108"}
	}
	return app.followUps
}

// webhookActor records replies that arrive from the messaging provider.
var webhookActor = ward.Actor{ID: "whatsapp", Initials: "WA", Role: "system", DeviceID: "webhook"}

// Insights lists the sentinel's countdowns and prepared referral packets.
func (app *Service) Insights(ctx context.Context) (map[string]any, error) {
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"asOf": now, "insights": s.Insights(now)}, nil
}

// FHIR exports an encounter as an HL7 FHIR R4 document Bundle.
func (app *Service) FHIR(ctx context.Context, encounterID string) (fhir.Bundle, error) {
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return fhir.Bundle{}, err
	}
	rec, err := s.ExportRecord(encounterID, now)
	if err != nil {
		return fhir.Bundle{}, err
	}
	return fhir.Build(rec), nil
}

// ProfileForABDM profiles a bundle for ABDM exchange, with the facility's
// Health Facility Registry ID when configured.
func (app *Service) ProfileForABDM(b fhir.Bundle) fhir.Bundle {
	return fhir.ProfileABDM(b, fhir.Facility{HFRID: app.hfrID})
}

// WithFacilityRegistryID sets the facility's ABDM Health Facility Registry ID.
func (app *Service) WithFacilityRegistryID(id string) *Service {
	app.hfrID = id
	return app
}

// FollowUps lists follow-ups and ASHA tasks.
func (app *Service) FollowUps(ctx context.Context) (map[string]any, error) {
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	followUps, tasks := s.FollowUps, s.CommunityTasks
	if followUps == nil {
		followUps = []*ward.FollowUp{}
	}
	if tasks == nil {
		tasks = []*ward.CommunityTask{}
	}
	return map[string]any{"asOf": now, "channel": app.followUpConfig().Channel.Name(), "calls": app.followUpConfig().Voice != nil, "followUps": followUps,
		"tasks": tasks, "questions": ward.FollowUpQuestions}, nil
}

// EnrollFollowUp schedules postpartum check-ins for a mother.
func (app *Service) EnrollFollowUp(ctx context.Context, actor ward.Actor, key, encounterID string, body []byte) (any, error) {
	in, err := input.Decode[ward.FollowUpInput](body)
	if err != nil {
		return nil, err
	}
	cfg := app.followUpConfig()
	return app.store.Command(ctx, actor, key, "followup-enroll:"+encounterID, body, func(s *ward.State, _ Tx) (map[string]any, error) {
		facility := cfg.Facility
		if facility == "" {
			facility = s.FacilityName()
		}
		settings := ward.FollowUpSettings{Channel: cfg.Channel.Name(), Facility: facility, EmergencyNumber: cfg.EmergencyNumber,
			Calls: cfg.Voice != nil}
		f, err := s.EnrollFollowUp(actor, encounterID, in, settings, s.Now(app.clock()))
		return map[string]any{"followUp": f}, err
	})
}

// classifyReply turns a mother's typed or spoken reply into yes, no or
// unclear: the catalogue's own Yes/No words first, then the speech grammar.
func classifyReply(text, language string) string {
	if a := exactReply(text, language); a != "unclear" {
		return a
	}
	// Mothers answer in sentences: "हाँ, बहुत खून आ रहा है", "नहीं, सब ठीक है".
	// A reply that starts with a yes or no word, and contains no word of
	// the opposite answer, is that answer; a mixed reply stays unclear.
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r) || r == '।' || r == '۔'
	})
	if len(words) < 2 {
		return "unclear"
	}
	first := exactReply(words[0], language)
	if first == "unclear" {
		return "unclear"
	}
	for _, w := range words[1:] {
		if a := exactReply(w, language); a != "unclear" && a != first {
			return "unclear"
		}
	}
	return first
}

// exactReply classifies a reply that is only a yes or no.
func exactReply(text, language string) string {
	t := strings.ToLower(strings.Trim(strings.TrimSpace(text), ".!?।۔"))
	c := i18n.Get(language)
	switch t {
	case strings.ToLower(c.FollowUpText("yes")), "yes", "y", "haan", "ha", "han":
		return "yes"
	case strings.ToLower(c.FollowUpText("no")), "no", "n", "nahi", "nahin", "na":
		return "no"
	}
	answer, _ := Answer(text, language)
	return answer
}

// FollowUpReply applies a reply posted through the API (the simulator, or a
// health worker relaying a phone call).
func (app *Service) FollowUpReply(ctx context.Context, actor ward.Actor, key, followUpID string, body []byte) (any, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	in, err := input.Decode[ward.ReplyInput](body)
	if err != nil {
		return nil, err
	}
	return app.store.Command(ctx, actor, key, "followup-reply:"+followUpID, body, func(s *ward.State, _ Tx) (map[string]any, error) {
		f, err := s.FollowUpByID(followUpID)
		if err != nil {
			return nil, err
		}
		f, err = s.ReceiveFollowUpReply(actor, followUpID, in, classifyReply(in.Text, f.Language), s.Now(app.clock()))
		return map[string]any{"followUp": f}, err
	})
}

// FollowUpVoiceReply transcribes a spoken reply in the mother's language
// and applies it, for the voice channel.
func (app *Service) FollowUpVoiceReply(ctx context.Context, actor ward.Actor, followUpID string, audio []byte, mime string) (map[string]any, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	s, _, err := app.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	f, err := s.FollowUpByID(followUpID)
	if err != nil {
		return nil, err
	}
	t, err := app.Transcribe(ctx, actor, audio, mime, f.Language, false)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(t.Transcript) == "" {
		return nil, fault.Invalid("NO_SPEECH", "No speech was heard in the reply.")
	}
	var updated *ward.FollowUp
	err = app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		updated, err = s.ReceiveFollowUpReply(actor, followUpID, ward.ReplyInput{Text: t.Transcript},
			classifyReply(t.Transcript, f.Language), s.Now(app.clock()))
		return err == nil, err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"followUp": updated, "heard": t.Transcript}, nil
}

// RunFollowUps performs one pass: advance check-ins, then send what is
// queued. Sending happens outside the ward transaction; each result is
// recorded in its own short transaction.
func (app *Service) RunFollowUps(ctx context.Context) error {
	cfg := app.followUpConfig()
	err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		return s.FollowUpWork(s.Now(app.clock())), nil
	})
	if err != nil {
		return err
	}
	var claimed []ward.Outbound
	if err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		claimed = s.ClaimOutbound(app.clock().UnixMilli(), 20)
		return len(claimed) > 0, nil
	}); err != nil {
		return err
	}
	var errs []error
	for _, o := range claimed {
		channel := cfg.Channel
		if o.Channel == "voice" && cfg.Voice != nil {
			channel = cfg.Voice
		}
		var providerID string
		var sendErr error
		if o.Channel == "voice" && cfg.Voice == nil {
			// Never fall back to text: she chose calls.
			sendErr = errors.New("voice calls are no longer configured")
		} else {
			sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			providerID, sendErr = channel.Send(sendCtx, o)
			cancel()
		}
		outcome, reason := "sent", ""
		if sendErr != nil {
			outcome, reason = "error", sendErr.Error()
		}
		app.metrics.Inc("pehli_followup_messages_total", "Follow-up messages by channel and outcome.",
			"channel", channel.Name(), "outcome", outcome)
		if err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
			return s.RecordSend(o.FollowUpID, o.Message.ID, providerID, reason, app.clock().UnixMilli(), s.Now(app.clock())), nil
		}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// WhatsAppWebhookConfigured reports whether inbound webhooks can be verified.
func (app *Service) WhatsAppWebhookConfigured() (secret, verify string) {
	cfg := app.followUpConfig()
	return cfg.WebhookSecret, cfg.VerifyToken
}

// WhatsAppWebhook applies a verified Cloud API webhook: replies and
// delivery receipts. A reply from an unknown number is dropped, not stored.
func (app *Service) WhatsAppWebhook(ctx context.Context, body []byte) (map[string]int, error) {
	inbound, statuses, err := messaging.ParseWebhook(body)
	if err != nil {
		return nil, fault.Invalid("INVALID_WEBHOOK", err.Error())
	}
	counts := map[string]int{"replies": 0, "unmatched": 0, "receipts": 0, "asha": 0}
	// Voice notes are downloaded and transcribed before the write
	// transaction, never inside it.
	heard := app.transcribeVoiceNotes(ctx, inbound)
	err = app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		changed := false
		now := s.Now(app.clock())
		for _, m := range inbound {
			// An ASHA's "I am going" button acknowledges her task.
			if taskID, ok := ward.ParseTaskButton(m.ButtonID); ok {
				done, err := s.ASHAResponds(m.From, taskID, now)
				switch {
				case err != nil:
					counts["unmatched"]++
				case done:
					counts["asha"]++
					changed = true
				}
				continue
			}
			f, err := s.ActiveFollowUpByPhone(m.From)
			if err != nil {
				counts["unmatched"]++
				continue
			}
			in := ward.ReplyInput{Text: m.Text, ButtonID: m.ButtonID, ProviderID: m.ProviderID}
			answer := "unclear"
			switch {
			case m.MediaID != "":
				in.Text = "[voice note]"
				if t, ok := heard[m.ProviderID]; ok {
					in.Text = truncateReply("[voice note] " + t)
					answer = voiceNoteAnswer(classifyReply(t, f.Language))
				}
			case m.Unsupported:
				in.Text = "[attachment]"
			case m.ButtonID == "":
				answer = classifyReply(m.Text, f.Language)
			}
			if _, err := s.ReceiveFollowUpReply(webhookActor, f.ID, in, answer, now); err != nil {
				return false, err
			}
			counts["replies"]++
			changed = true
		}
		for _, st := range statuses {
			if s.RecordDeliveryStatus(st.ProviderID, st.Status) {
				counts["receipts"]++
				changed = true
			}
		}
		return changed, nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

// voiceNoteAnswer accepts a spoken "yes" (it escalates a danger sign) but
// turns a spoken "no" into "unclear", so the question is asked again with
// buttons. A misheard "yes" only costs an ASHA visit; a misheard "no" would
// hide a danger sign [BFR-FUP-06].
func voiceNoteAnswer(answer string) string {
	if answer == "yes" {
		return "yes"
	}
	return "unclear"
}

func truncateReply(s string) string {
	if r := []rune(s); len(r) > 900 {
		return string(r[:900])
	}
	return s
}

// transcribeVoiceNotes downloads and transcribes voice notes from mothers
// with an active follow-up, in her language. A note already recorded (a
// redelivered webhook) is skipped. Failures leave the note unheard, and the
// question is asked again.
func (app *Service) transcribeVoiceNotes(ctx context.Context, inbound []messaging.Inbound) map[string]string {
	out := map[string]string{}
	downloader, ok := app.followUpConfig().Channel.(messaging.MediaDownloader)
	if !ok {
		return out
	}
	var s *ward.State
	for _, m := range inbound {
		if m.MediaID == "" {
			continue
		}
		if s == nil {
			var err error
			if s, err = app.store.Load(ctx); err != nil {
				return out
			}
		}
		f, err := s.ActiveFollowUpByPhone(m.From)
		if err != nil || slices.ContainsFunc(f.Messages, func(x *ward.FollowUpMessage) bool { return x.ProviderID == m.ProviderID }) {
			continue
		}
		mctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		text, err := app.transcribeVoiceNote(mctx, downloader, m.MediaID, f.Language)
		cancel()
		outcome := "transcribed"
		if err != nil {
			outcome = "failed"
		} else {
			out[m.ProviderID] = text
		}
		app.metrics.Inc("pehli_followup_voice_notes_total", "WhatsApp voice notes by outcome.", "outcome", outcome)
	}
	return out
}

func (app *Service) transcribeVoiceNote(ctx context.Context, d messaging.MediaDownloader, mediaID, language string) (string, error) {
	audio, kind, err := d.DownloadMedia(ctx, mediaID)
	if err != nil {
		return "", err
	}
	kind, _, _ = mime.ParseMediaType(kind)
	if _, ok := speech.AudioExtension(kind); !ok {
		return "", fault.New(415, "UNSUPPORTED_AUDIO", "Unsupported voice note format.")
	}
	release, err := app.reserveVoice(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	t, err := app.voice.Transcribe(ctx, audio, kind, language)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(t.Transcript), nil
}

// careOperation handles the care-continuity commands routed through Execute.
func careOperation(s *ward.State, actor ward.Actor, op, target string, body []byte, now ward.Instant) (map[string]any, bool, error) {
	switch op {
	case "link-abha":
		in, err := input.Decode[ward.ABHAInput](body)
		if err != nil {
			return nil, true, err
		}
		e, err := s.LinkABHA(actor, target, in, now)
		return map[string]any{"encounter": e}, true, err
	case "followup-stop":
		in, err := input.Decode[ward.StopInput](body)
		if err != nil {
			return nil, true, err
		}
		f, err := s.StopFollowUp(actor, target, in, now)
		return map[string]any{"followUp": f}, true, err
	case "task-event":
		in, err := input.Decode[ward.TaskEventInput](body)
		if err != nil {
			return nil, true, err
		}
		t, err := s.RecordTaskEvent(actor, target, in, now)
		return map[string]any{"task": t}, true, err
	}
	return nil, false, fmt.Errorf("not a care operation: %s", op)
}
