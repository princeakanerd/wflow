package service

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"pehli-saans/backend/internal/assistant"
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
	// TwilioToken and TwilioPublicURL verify WhatsApp webhooks from Twilio
	// [BFR-FUP-14].
	TwilioToken, TwilioPublicURL string
}

// TwilioWhatsAppConfigured reports whether Twilio WhatsApp webhooks can be
// verified: the auth token and the public base they are signed over.
func (app *Service) TwilioWhatsAppConfigured() (token, publicURL string) {
	cfg := app.followUpConfig()
	return cfg.TwilioToken, cfg.TwilioPublicURL
}

// TwilioWhatsAppWebhook applies one verified inbound Twilio WhatsApp
// message [BFR-FUP-14].
func (app *Service) TwilioWhatsAppWebhook(ctx context.Context, form url.Values) (map[string]int, error) {
	in, ok := messaging.ParseTwilioWhatsApp(form)
	if !ok {
		return map[string]int{"replies": 0, "unmatched": 1, "receipts": 0, "asha": 0}, nil
	}
	return app.applyInbound(ctx, []messaging.Inbound{in}, nil)
}

// TwilioWhatsAppReplies takes the messages waiting for the mother who
// wrote this webhook, to send in the webhook's reply [BFR-FUP-14].
func (app *Service) TwilioWhatsAppReplies(ctx context.Context, form url.Values) ([]string, error) {
	in, ok := messaging.ParseTwilioWhatsApp(form)
	if !ok {
		return nil, nil
	}
	var texts []string
	err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		for _, m := range s.TakeReplies(in.From, s.Now(app.clock())) {
			texts = append(texts, messaging.TwilioBody(m))
		}
		return len(texts) > 0, nil
	})
	return texts, err
}

// TwilioWhatsAppStatus applies a verified Twilio delivery receipt.
func (app *Service) TwilioWhatsAppStatus(ctx context.Context, form url.Values) (map[string]int, error) {
	status := messaging.TwilioStatus(form.Get("MessageStatus"))
	if status == "" || form.Get("MessageSid") == "" {
		return map[string]int{"receipts": 0}, nil
	}
	return app.applyInbound(ctx, nil, []messaging.Status{{ProviderID: form.Get("MessageSid"), Status: status}})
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
	answer := ""
	if in.ButtonID == "" && in.Text != "" {
		snap, err := app.store.Load(ctx)
		if err != nil {
			return nil, err
		}
		f, err := snap.FollowUpByID(followUpID)
		if err != nil {
			return nil, err
		}
		if waiting(f) {
			answer, in.AnswerSource, in.AssistantText = app.readReply(ctx, f, in.Text, false)
		} else {
			in.Chat = app.chatReply(ctx, f, in.Text, false)
		}
	}
	return app.store.Command(ctx, actor, key, "followup-reply:"+followUpID, body, func(s *ward.State, _ Tx) (map[string]any, error) {
		f, err := s.ReceiveFollowUpReply(actor, followUpID, in, answer, s.Now(app.clock()))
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
	answer, source, said := app.readReply(ctx, f, t.Transcript, true)
	var updated *ward.FollowUp
	err = app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		updated, err = s.ReceiveFollowUpReply(actor, followUpID, ward.ReplyInput{Text: t.Transcript, AnswerSource: source, AssistantText: said},
			answer, s.Now(app.clock()))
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
	return app.applyInbound(ctx, inbound, statuses)
}

// numberedReplies maps a reply of 1 or 2 (in Western or Indian digits) to
// the first or second button of the question she was asked, for channels
// without reply buttons.
var numberedReplies = map[string]int{"1": 0, "2": 1, "१": 0, "२": 1, "১": 0, "২": 1, "੧": 0, "੨": 1, "૧": 0, "૨": 1,
	"୧": 0, "୨": 1, "௧": 0, "௨": 1, "౧": 0, "౨": 1, "೧": 0, "೨": 1, "൧": 0, "൨": 1, "۱": 0, "۲": 1, "١": 0, "٢": 1}

func (app *Service) numberedButtons(ctx context.Context, inbound []messaging.Inbound) {
	var s *ward.State
	for i := range inbound {
		m := &inbound[i]
		n, ok := numberedReplies[strings.TrimSpace(m.Text)]
		if !ok || m.ButtonID != "" {
			continue
		}
		if s == nil {
			var err error
			if s, err = app.store.Load(ctx); err != nil {
				return
			}
		}
		f, err := s.ActiveFollowUpByPhone(m.From)
		if err != nil || !waiting(f) {
			continue
		}
		for j := len(f.Messages) - 1; j >= 0; j-- {
			if o := f.Messages[j]; o.Direction == "out" && o.Recipient == "" && len(o.Buttons) > n {
				m.ButtonID, m.Text = o.Buttons[n].ID, o.Buttons[n].Title
				break
			}
		}
	}
}

// applyInbound applies replies and delivery receipts from any WhatsApp
// provider.
func (app *Service) applyInbound(ctx context.Context, inbound []messaging.Inbound, statuses []messaging.Status) (map[string]int, error) {
	app.numberedButtons(ctx, inbound)
	counts := map[string]int{"replies": 0, "unmatched": 0, "receipts": 0, "asha": 0}
	// Voice notes are downloaded and transcribed before the write
	// transaction, never inside it.
	heard := app.transcribeVoiceNotes(ctx, inbound)
	decided := app.readInbound(ctx, inbound, heard)
	err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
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
				}
			case m.Unsupported:
				in.Text = "[attachment]"
			}
			if d, ok := decided[m.ProviderID]; ok {
				answer, in.AnswerSource, in.AssistantText, in.Chat = d.answer, d.source, d.said, d.chat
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

// assistantClient is the follow-up language model, if one is set up
// (System → Assistant, or PEHLI_LLM_URL).
func (app *Service) assistantClient() *assistant.Client {
	st := app.currentSettings()
	if st.LLMURL == "" {
		return nil
	}
	return &assistant.Client{URL: st.LLMURL, Key: st.LLMKey, Model: st.LLMModel, Reasoning: app.llmReasoning}
}

// readReply decides a typed or spoken reply [BFR-FUP-07, BFR-FUP-10]. The
// rules decide a bare yes or no and every button. The assistant reads what
// they cannot (a sentence, a question, another way of saying it) and can
// only move towards caution: it may turn a reply into a danger sign, or
// read an unclear typed reply as "no"; it never clears a "yes", and a
// spoken "no" is still asked again (BFR-FUP-06). When she asked something,
// it returns a short answer in her language from the hospital's own
// counselling text.
func (app *Service) readReply(ctx context.Context, f *ward.FollowUp, text string, spoken bool) (answer, source, said string) {
	answer, source = classifyReply(text, f.Language), "rules"
	if spoken {
		answer = voiceNoteAnswer(answer)
	}
	a := app.assistantClient()
	if a == nil || answer == "yes" || strings.TrimSpace(text) == "" || len(strings.Fields(text)) <= 1 && answer != "unclear" {
		return answer, source, ""
	}
	var question string
	for _, c := range f.CheckIns {
		if c.Status == "in_progress" && c.Current < len(ward.FollowUpQuestions) {
			question = i18n.Get(f.Language).FollowUpText(ward.FollowUpQuestions[c.Current])
		}
	}
	if question == "" {
		return answer, source, ""
	}
	cat := i18n.Get(f.Language)
	advice := cat.Counselling["postpartum_danger"] + " " + cat.Counselling["newborn_danger"] + " " + cat.Counselling["breastfeeding"]
	actx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	u, err := a.Understand(actx, assistant.Turn{Language: f.Language, LanguageName: cat.Name, Question: question,
		Reply: text, Counselling: advice, Emergency: f.EmergencyNumber})
	if err != nil {
		app.metrics.Inc("pehli_assistant_total", "Follow-up assistant readings by outcome.", "outcome", "error")
		return answer, source, ""
	}
	app.metrics.Inc("pehli_assistant_total", "Follow-up assistant readings by outcome.", "outcome", u.Answer)
	switch {
	case u.Answer == "yes" || u.Urgent:
		// Anything urgent counts as a danger sign: she is told to come in
		// and her ASHA is alerted, even if it was not what was asked.
		answer, source = "yes", "assistant"
	case u.Answer == "no" && answer == "unclear" && !spoken && !u.Asked:
		// A question is not an answer: "can I bathe?" says nothing about
		// bleeding, so it is answered and the question asked again.
		answer, source = "no", "assistant"
	}
	return answer, source, u.Reply
}

type decision struct {
	answer, source, said string
	chat                 *ward.ChatDecision
}

// waiting reports whether a check-in is waiting for her answer.
func waiting(f *ward.FollowUp) bool {
	for _, c := range f.CheckIns {
		if c.Status == "in_progress" {
			return true
		}
	}
	return false
}

// chatReply asks the WhatsApp assistant about a message sent outside a
// check-in [BFR-FUP-13]. nil without the assistant (she is then thanked
// and staff read it). A reply not in her script is not sent; an urgent
// message without a usable reply still raises the danger sign.
func (app *Service) chatReply(ctx context.Context, f *ward.FollowUp, text string, spoken bool) *ward.ChatDecision {
	a := app.assistantClient()
	if a == nil || strings.TrimSpace(text) == "" {
		return nil
	}
	var recent []string
	msgs := f.Messages
	if len(msgs) > 6 {
		msgs = msgs[len(msgs)-6:]
	}
	for _, m := range msgs {
		if m.Recipient != "" {
			continue
		}
		who := "Hospital"
		if m.Direction == "in" {
			who = "Mother"
		}
		recent = append(recent, who+": "+strings.ReplaceAll(m.Text, "\n", " "))
	}
	var langs []string
	for _, l := range i18n.Locales() {
		langs = append(langs, l+" "+i18n.Get(l).Name)
	}
	cat := i18n.Get(f.Language)
	actx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	r, err := a.Chat(actx, assistant.ChatTurn{Language: f.Language, LanguageName: cat.Name, Name: f.MotherName, Message: text,
		Recent: recent, Emergency: f.EmergencyNumber, Languages: strings.Join(langs, ", ")})
	if err != nil {
		app.metrics.Inc("pehli_chat_total", "WhatsApp assistant messages by outcome.", "outcome", "error")
		return nil
	}
	outcome := "answered"
	if r.Urgent {
		outcome = "urgent"
	}
	app.metrics.Inc("pehli_chat_total", "WhatsApp assistant messages by outcome.", "outcome", outcome)
	d := &ward.ChatDecision{Reply: r.Reply, ReplyEnglish: r.ReplyEnglish, English: r.English, Urgent: r.Urgent, Signs: r.Signs}
	lang := f.Language
	if r.Language != "" && r.Language != f.Language && i18n.Has(r.Language) {
		d.Language, lang = r.Language, r.Language
	}
	if d.Reply != "" && !assistant.InScript(d.Reply, lang) {
		d.Reply, d.ReplyEnglish = "", ""
	}
	_ = spoken // a voice note is answered like text; "urgent" only ever escalates
	return d
}

// readInbound decides each WhatsApp text or transcribed voice note before
// the write transaction, since the assistant is a network call.
func (app *Service) readInbound(ctx context.Context, inbound []messaging.Inbound, heard map[string]string) map[string]decision {
	out := map[string]decision{}
	var s *ward.State
	for _, m := range inbound {
		if m.ButtonID != "" || m.Unsupported {
			continue
		}
		text, spoken := m.Text, false
		if m.MediaID != "" {
			t, ok := heard[m.ProviderID]
			if !ok {
				continue
			}
			text, spoken = t, true
		}
		if s == nil {
			var err error
			if s, err = app.store.Load(ctx); err != nil {
				return out
			}
		}
		f, err := s.ActiveFollowUpByPhone(m.From)
		if err != nil {
			continue
		}
		if !waiting(f) {
			out[m.ProviderID] = decision{chat: app.chatReply(ctx, f, text, spoken)}
			continue
		}
		a, src, said := app.readReply(ctx, f, text, spoken)
		out[m.ProviderID] = decision{answer: a, source: src, said: said}
	}
	return out
}

// FollowUpLanguageInput changes the language of a follow-up.
type FollowUpLanguageInput struct {
	Language string `json:"language"`
}

// SetFollowUpLanguage applies a language chosen on the call simulator (as
// pressing 9 does on a real call) or by staff.
func (app *Service) SetFollowUpLanguage(ctx context.Context, actor ward.Actor, followUpID string, body []byte) (map[string]any, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	in, err := input.Decode[FollowUpLanguageInput](body)
	if err != nil {
		return nil, err
	}
	var f *ward.FollowUp
	err = app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		if err := s.ChooseCallLanguage(followUpID, "", in.Language, s.Now(app.clock())); err != nil {
			return false, err
		}
		f, err = s.FollowUpByID(followUpID)
		return true, err
	})
	return map[string]any{"followUp": f}, err
}

// FollowUpTranslation shows a follow-up conversation in the staff
// member's language [BFR-FUP-12].
func (app *Service) FollowUpTranslation(ctx context.Context, followUpID, language string) (map[string]any, error) {
	s, _, err := app.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	if !i18n.Has(language) {
		return nil, fault.Invalid("INVALID_OPTION", "Use a language from GET /languages.")
	}
	f, err := s.FollowUpByID(followUpID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"followUpId": f.ID, "language": language, "messages": f.Translations(language)}, nil
}
