package service

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// Talking with mothers and families in their own language [BFR-PAT,
// BFR-INT, BFR-REF]. Everything spoken is a fixed, catalogued text: a vetted
// phrase is safer at the bedside than free machine translation.

// Topic is one counselling script.
type Topic struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Counselling lists the scripts in a language.
func (app *Service) Counselling(language string) ([]Topic, error) {
	if !i18n.Has(language) {
		return nil, fault.Invalid("INVALID_OPTION", "Use a language from GET /languages.")
	}
	c := i18n.Get(language)
	ids := make([]string, 0, len(c.Counselling))
	for id := range c.Counselling {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := []Topic{}
	for _, id := range ids {
		out = append(out, Topic{id, c.Counselling[id]})
	}
	return out, nil
}

// CounselInput records counselling given to a mother or family.
type CounselInput struct {
	Topic    string `json:"topic"`
	Language string `json:"language,omitempty"` // defaults to the mother's language
}

// Counsel records that a script was given and returns its text.
func (app *Service) Counsel(ctx context.Context, actor ward.Actor, key, encounterID string, body []byte, in CounselInput) (any, error) {
	return app.store.Command(ctx, actor, key, "counsel:"+encounterID, body, func(s *ward.State, _ Tx) (map[string]any, error) {
		if err := actor.RequireWriter(); err != nil {
			return nil, err
		}
		e, err := s.EncounterByID(encounterID)
		if err != nil {
			return nil, err
		}
		language := in.Language
		if language == "" {
			language = e.Language
		}
		if language == "" {
			language = "hi-IN"
		}
		c := i18n.Get(language)
		text, ok := c.Counselling[in.Topic]
		if !ok || !i18n.Has(language) {
			return nil, fault.Invalid("INVALID_OPTION", "Unknown counselling topic or language.")
		}
		now := s.Now(app.clock())
		s.Record(actor, "counselling_given", e.ID, now, map[string]any{"topic": in.Topic, "language": language})
		return map[string]any{"topic": in.Topic, "language": language, "text": text, "reviewed": c.Reviewed}, nil
	})
}

// Phrasebook pairs each phrase in the nurse's language with the mother's.
func (app *Service) Phrasebook(from, to string) ([]map[string]string, error) {
	if !i18n.Has(from) || !i18n.Has(to) {
		return nil, fault.Invalid("INVALID_OPTION", "from and to must be languages from GET /languages.")
	}
	f, t := i18n.Get(from), i18n.Get(to)
	ids := make([]string, 0, len(f.Phrases))
	for id := range f.Phrases {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := []map[string]string{}
	for _, id := range ids {
		out = append(out, map[string]string{"id": id, "nurse": f.Phrases[id], "mother": t.Phrases[id]})
	}
	return out, nil
}

// phraseAliases are short spoken forms of phrases, in English and
// romanised Hindi, in addition to every catalogue's full text.
var phraseAliases = map[string]string{
	"push now": "push_now", "push": "push_now", "zor lagao": "push_now", "zor lagaiye": "push_now",
	"stop pushing": "stop_pushing", "zor mat lagao": "stop_pushing", "zor lagana band karo": "stop_pushing",
	"breathe slowly": "breathe_slowly", "dheere saans lo": "breathe_slowly", "gehri saans lo": "breathe_slowly",
	"do you have pain": "pain_question", "any pain": "pain_question", "dard ho raha hai kya": "pain_question",
	"urge to push": "urge_question", "examine you": "examine_consent", "jaanch karni hai": "examine_consent",
	"lie on your left side": "lie_left", "left side": "lie_left", "baayein karvat": "lie_left",
	"drink water": "drink_water", "paani piyo": "drink_water", "paani pijiye": "drink_water",
	"headache": "headache_question", "sir dard hai kya": "headache_question",
	"baby is born": "baby_born", "bachcha ho gaya": "baby_born",
}

func normalise(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || r == '।' || r == '॥' {
			return ' '
		}
		return unicode.ToLower(r)
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

var phraseIndex = func() map[string]string {
	idx := map[string]string{}
	for k, v := range phraseAliases {
		idx[normalise(k)] = v
	}
	for _, l := range i18n.Locales() {
		for id, text := range i18n.Get(l).Phrases {
			idx[normalise(text)] = id
		}
	}
	return idx
}()

// MatchPhrase finds the phrasebook entry a nurse spoke, in any language.
func MatchPhrase(transcript string) (string, bool) {
	id, ok := phraseIndex[normalise(transcript)]
	return id, ok
}

// Answer classifies a mother's spoken reply as yes, no or unclear, in her
// language. It never writes anything.
func Answer(text, language string) (string, speech.Command) {
	cmd := speech.InterpretLocale(text, language, ward.Instant{}, speech.Options{Speech: true})
	switch cmd.Intent {
	case "confirm":
		return "yes", cmd
	case "cancel":
		return "no", cmd
	}
	return "unclear", cmd
}

// Referral builds the referral summary for an encounter.
func (app *Service) Referral(ctx context.Context, encounterID string) (ward.Referral, error) {
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return ward.Referral{}, err
	}
	return s.Referral(encounterID, now, app.clock())
}

// AnswerAudio transcribes a mother's spoken reply and classifies it.
func (app *Service) AnswerAudio(ctx context.Context, actor ward.Actor, audio []byte, mime, language string) (map[string]any, error) {
	t, err := app.Transcribe(ctx, actor, audio, mime, language, false)
	if err != nil {
		return nil, err
	}
	answer, _ := Answer(t.Transcript, language)
	return map[string]any{"answer": answer, "heard": t.Transcript, "language": language, "transcription": t}, nil
}
