package service

import (
	"context"
	"slices"

	"pehli-saans/backend/internal/dictation"
	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/translate"
	"pehli-saans/backend/internal/ward"
)

// AddNote saves a typed or dictated note, translating it first when asked.
// Translation happens outside the write transaction, and a retry with the
// same idempotency key replays the stored note without translating again.
func (app *Service) AddNote(ctx context.Context, actor ward.Actor, key, encounterID string, body []byte) (any, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	in, err := input.Decode[ward.NoteInput](body)
	if err != nil {
		return nil, err
	}
	if stored, ok, err := app.store.Replay(ctx, actor, key, "note:"+encounterID, body); err != nil || ok {
		return stored, err
	}
	if in.Language == "" || in.Language == speech.Auto {
		in.Language, _ = speech.ResolveLanguage(speech.Auto, "", in.Text, "hi-IN")
		if !i18n.Has(in.Language) {
			in.Language = "hi-IN"
		}
	}
	if !i18n.Has(in.Language) || len(in.TranslateTo) > 4 {
		return nil, fault.Invalid("INVALID_OPTION", "Use a language from GET /languages and at most four translations.")
	}
	translations := map[string]ward.NoteTranslation{}
	for _, to := range in.TranslateTo {
		if !i18n.Has(to) || to == in.Language {
			return nil, fault.Invalid("INVALID_OPTION", "translateTo must list other languages from GET /languages.")
		}
		r, err := translate.Do(ctx, app.translator, in.Text, in.Language, to)
		if err != nil {
			return nil, err
		}
		translations[to] = ward.NoteTranslation{Text: r.Text, Engine: r.Engine, MachineTranslated: r.MachineTranslated,
			NumbersPreserved: r.NumbersPreserved}
	}
	if len(translations) == 0 {
		translations = nil
	}
	return app.store.Command(ctx, actor, key, "note:"+encounterID, body, func(s *ward.State, _ Tx) (map[string]any, error) {
		n, err := s.AddNote(actor, encounterID, in, translations, s.Now(app.clock()))
		return map[string]any{"note": n}, err
	})
}

// Notes lists an encounter's notes, translating any missing language on
// request without storing the result.
func (app *Service) Notes(ctx context.Context, encounterID, language string) (map[string]any, error) {
	s, err := app.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	notes, err := s.EncounterNotes(encounterID)
	if err != nil {
		return nil, err
	}
	if language != "" && !i18n.Has(language) {
		return nil, fault.Invalid("INVALID_OPTION", "Use a language from GET /languages.")
	}
	type view struct {
		*ward.Note
		Display *ward.NoteTranslation `json:"display,omitempty"`
	}
	out := []view{}
	for _, n := range notes {
		v := view{Note: n}
		if language != "" && language != n.Language {
			if t, ok := n.Translations[language]; ok {
				v.Display = &t
			} else if app.translator != nil {
				if r, err := translate.Do(ctx, app.translator, n.Text, n.Language, language); err == nil {
					v.Display = &ward.NoteTranslation{Text: r.Text, Engine: r.Engine, MachineTranslated: true,
						NumbersPreserved: r.NumbersPreserved}
				}
			}
		}
		out = append(out, v)
	}
	return map[string]any{"encounterId": encounterID, "notes": out}, nil
}

// DictateInput configures a dictation.
type DictateInput struct {
	Language string
	Previous string // note text so far, for "scratch that"
}

// Dictate transcribes audio into a note draft. It never writes: the draft is
// read back or shown, and saved with AddNote.
func (app *Service) Dictate(ctx context.Context, actor ward.Actor, audio []byte, mime string, in DictateInput) (map[string]any, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	if !speech.ValidLanguage(in.Language) && !slices.Contains(i18n.Locales(), in.Language) {
		return nil, fault.Invalid("INVALID_OPTION", "Language is unsupported.")
	}
	t, err := app.Transcribe(ctx, actor, audio, mime, in.Language, false)
	if err != nil {
		return nil, err
	}
	language := in.Language
	if language == speech.Auto {
		language = t.Language
	}
	return map[string]any{"draft": dictation.Format(in.Previous, t.Transcript), "language": language,
		"transcription": t, "saved": false}, nil
}
