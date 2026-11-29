package service

import (
	"context"
	"net/url"
	"strconv"
	"sync"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/messaging"
	"pehli-saans/backend/internal/ward"
)

// Voice-call follow-up [BFR-FUP-09]: the call's webhooks. The outbox places
// a call per check-in or reminder; once she answers, every further question
// and piece of advice is spoken on that call, never by a new one.

// voiceActor records answers given on a call.
var voiceActor = ward.Actor{ID: "voice-call", Initials: "VC", Role: "system", DeviceID: "phone-call"}

// callAudio keeps the text of prompts that the server speaks itself (for
// languages Twilio has no voice for) until Twilio fetches them.
type callAudio struct {
	mu   sync.Mutex
	byID map[string]callPrompt
}

type callPrompt struct {
	text, locale string
	expires      time.Time
}

const callAudioTTL = 15 * time.Minute

func (c *callAudio) put(text, locale string, now time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byID == nil {
		c.byID = map[string]callPrompt{}
	}
	for id, p := range c.byID {
		if now.After(p.expires) {
			delete(c.byID, id)
		}
	}
	id := ward.NewID()
	c.byID[id] = callPrompt{text, locale, now.Add(callAudioTTL)}
	return id
}

func (c *callAudio) get(id string, now time.Time) (callPrompt, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.byID[id]
	return p, ok && !now.After(p.expires)
}

// twilio returns the configured Twilio channel, if calls go through it.
func (app *Service) twilio() (*messaging.Twilio, bool) {
	t, ok := app.followUpConfig().Voice.(*messaging.Twilio)
	return t, ok
}

// VoiceWebhookConfigured reports the auth token and public base URL used
// to verify Twilio's signatures; empty when calls are not on Twilio.
func (app *Service) VoiceWebhookConfigured() (token, publicURL string) {
	t, ok := app.twilio()
	if !ok {
		return "", ""
	}
	return t.AuthToken, t.PublicURL
}

// CallAnswered returns the first TwiML of a call placed for a message.
func (app *Service) CallAnswered(ctx context.Context, followUpID, messageID, callID string) ([]byte, error) {
	var turn ward.CallTurn
	err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		var err error
		turn, err = s.AnswerCall(followUpID, messageID, callID, s.Now(app.clock()))
		return err == nil, err
	})
	if err != nil {
		return nil, err
	}
	app.metrics.Inc("pehli_followup_calls_total", "Follow-up call events.", "event", "answered")
	if turn.Menu == "language" {
		return app.languageConfirm(followUpID, messageID, turn.Language), nil
	}
	return app.renderTurn(followUpID, turn, 0), nil
}

// languageConfirm opens a call by naming its language [BFR-FUP-11]: 1 (or
// silence) continues in it, 9 lists the others.
func (app *Service) languageConfirm(followUpID, messageID, locale string) []byte {
	c := i18n.Get(locale)
	g := &messaging.Gather{}
	if t, ok := app.twilio(); ok {
		g.Action = t.CallbackURL("/webhooks/voice/language", url.Values{"f": {followUpID}, "m": {messageID}, "step": {"confirm"}})
	}
	return messaging.TwiML([]messaging.Prompt{app.prompt(c.FollowUpText("callLanguage", c.Native), locale)}, g)
}

// languageMenu offers every language, each named in its own voice.
func (app *Service) languageMenu(followUpID, messageID string) []byte {
	var prompts []messaging.Prompt
	for i, l := range ward.CallLanguages {
		prompts = append(prompts, app.prompt(i18n.Get(l).FollowUpText("callPick", i+1), l))
	}
	g := &messaging.Gather{Digits: 2}
	if t, ok := app.twilio(); ok {
		g.Action = t.CallbackURL("/webhooks/voice/language", url.Values{"f": {followUpID}, "m": {messageID}, "step": {"pick"}})
	}
	return messaging.TwiML(prompts, g)
}

// CallLanguage applies the mother's answer to the language question, then
// carries on with the call in the language now set.
func (app *Service) CallLanguage(ctx context.Context, followUpID, messageID, step, callID, digits string) ([]byte, error) {
	if step == "confirm" && digits == "9" {
		return app.languageMenu(followUpID, messageID), nil
	}
	var turn ward.CallTurn
	err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		f, err := s.FollowUpByID(followUpID)
		if err != nil {
			return false, err
		}
		locale := f.Language
		if n, err := strconv.Atoi(digits); step == "pick" && err == nil && n >= 1 && n <= len(ward.CallLanguages) {
			locale = ward.CallLanguages[n-1]
		}
		now := s.Now(app.clock())
		if err := s.ChooseCallLanguage(followUpID, messageID, locale, now); err != nil {
			return false, err
		}
		turn, err = s.AnswerCall(followUpID, messageID, callID, now)
		return true, err
	})
	if err != nil {
		return nil, err
	}
	app.metrics.Inc("pehli_followup_calls_total", "Follow-up call events.", "event", "language_"+step)
	return app.renderTurn(followUpID, turn, 0), nil
}

// CallGathered applies a key press or a spoken answer and returns the next
// TwiML. Silence asks again once, then ends the call; the check-in's
// reminder calls back later.
func (app *Service) CallGathered(ctx context.Context, followUpID, checkInID, question string, attempt, seq int, callID, digits, speech string) ([]byte, error) {
	if digits == "" && speech == "" {
		if attempt < 1 {
			var turn ward.CallTurn
			err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
				var err error
				turn, err = s.ContinueCall(followUpID, callID, s.Now(app.clock()))
				return err == nil && len(turn.Say) > 0 && turn.Say[0].ID != "", err
			})
			if err != nil {
				return nil, err
			}
			return app.renderTurn(followUpID, turn, attempt+1), nil
		}
		app.metrics.Inc("pehli_followup_calls_total", "Follow-up call events.", "event", "silent")
		s, _, err := app.snapshot(ctx)
		if err != nil {
			return nil, err
		}
		f, err := s.FollowUpByID(followUpID)
		if err != nil {
			return nil, err
		}
		return messaging.TwiML([]messaging.Prompt{app.prompt(i18n.Get(f.Language).FollowUpText("callAgain"), f.Language)}, nil), nil
	}
	var turn ward.CallTurn
	err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		f, err := s.FollowUpByID(followUpID)
		if err != nil {
			return false, err
		}
		now := s.Now(app.clock())
		// One provider ID per asking, so a redelivered webhook does not
		// answer twice.
		in := ward.ReplyInput{ProviderID: callID + ":" + checkInID + ":" + question + ":" + strconv.Itoa(seq)}
		answer := "unclear"
		switch digits {
		case "1":
			in.ButtonID = checkInID + ":" + question + ":yes"
		case "2":
			in.ButtonID = checkInID + ":" + question + ":no"
		case "":
			// Twilio's own recognition of her words. As with voice notes,
			// a spoken "yes" counts and a spoken "no" is asked again.
			in.Text = truncateReply("[spoken] " + speech)
			answer = voiceNoteAnswer(classifyReply(speech, f.Language))
		default:
			in.Text = "[key " + digits + "]"
		}
		if _, err := s.ReceiveFollowUpReply(voiceActor, followUpID, in, answer, now); err != nil {
			return false, err
		}
		turn, err = s.ContinueCall(followUpID, callID, now)
		return err == nil, err
	})
	if err != nil {
		return nil, err
	}
	return app.renderTurn(followUpID, turn, 0), nil
}

// CallStatus records a call's final status against its message.
func (app *Service) CallStatus(ctx context.Context, callID, status string) error {
	delivery, ok := messaging.CallStatus(status)
	if !ok || callID == "" {
		return nil
	}
	app.metrics.Inc("pehli_followup_calls_total", "Follow-up call events.", "event", status)
	return app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		return s.RecordDeliveryStatus(callID, delivery), nil
	})
}

// CallAudio synthesizes a prompt for a language Twilio cannot speak.
func (app *Service) CallAudio(ctx context.Context, id string) ([]byte, error) {
	p, ok := app.callAudio.get(id, app.clock())
	if !ok {
		return nil, fault.New(404, "AUDIO_NOT_FOUND", "Prompt expired or unknown.")
	}
	return app.synthesize(ctx, p.text, p.locale)
}

// prompt speaks text with Twilio's voice for the language, or with the
// server's own engine from a short-lived, unguessable URL.
func (app *Service) prompt(text, locale string) messaging.Prompt {
	if _, ok := messaging.TwilioVoices[locale]; ok {
		return messaging.Prompt{Text: text, Locale: locale}
	}
	t, ok := app.twilio()
	if !ok {
		return messaging.Prompt{Text: text, Locale: locale}
	}
	id := app.callAudio.put(text, locale, app.clock())
	return messaging.Prompt{Text: text, Locale: locale, AudioURL: t.CallbackURL("/webhooks/voice/audio/"+id, nil)}
}

func (app *Service) renderTurn(followUpID string, turn ward.CallTurn, attempt int) []byte {
	c := i18n.Get(turn.Language)
	var prompts []messaging.Prompt
	for _, m := range turn.Say {
		prompts = append(prompts, app.prompt(m.Text, turn.Language))
	}
	if turn.Question == "" {
		return messaging.TwiML(prompts, nil)
	}
	prompts = append(prompts, app.prompt(c.FollowUpText("press"), turn.Language))
	t, _ := app.twilio()
	g := &messaging.Gather{}
	if t != nil {
		g.Action = t.CallbackURL("/webhooks/voice/gather", url.Values{"f": {followUpID}, "c": {turn.CheckInID},
			"q": {turn.Question}, "n": {strconv.Itoa(attempt)}, "s": {strconv.Itoa(turn.Seq)}})
	}
	if _, ok := messaging.TwilioVoices[turn.Language]; ok {
		g.SpeechLocale = turn.Language
	}
	return messaging.TwiML(prompts, g)
}
