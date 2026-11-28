package ward

import (
	"slices"
	"strings"

	"pehli-saans/backend/internal/fault"
)

// Note is free text about an encounter: dictated or typed in any language
// [BFR-DIC-01]. Notes are never parsed into observations; only confirmed
// proposals write chart values.
type Note struct {
	ID          string  `json:"id"`
	EncounterID string  `json:"encounterId"`
	Kind        string  `json:"kind"`
	Text        string  `json:"text"`
	Language    string  `json:"language"`
	Source      string  `json:"source"` // typed or dictated
	ActorID     string  `json:"actorId"`
	DeviceID    string  `json:"deviceId"`
	CreatedAt   Instant `json:"createdAt"`
	// Translations are machine-made and labelled so (see internal/translate).
	Translations map[string]NoteTranslation `json:"translations,omitempty"`
}

// NoteTranslation is one labelled machine translation.
type NoteTranslation struct {
	Text              string `json:"text"`
	Engine            string `json:"engine"`
	MachineTranslated bool   `json:"machineTranslated"`
	NumbersPreserved  bool   `json:"numbersPreserved"`
}

// NoteInput is the request body for a note.
type NoteInput struct {
	Text     string `json:"text"`
	Language string `json:"language"`
	Kind     string `json:"kind"`
	Source   string `json:"source,omitempty"`
	// TranslateTo lists locales to translate the note into when saving.
	TranslateTo []string `json:"translateTo,omitempty"`
}

// NoteKinds are the accepted kinds.
var NoteKinds = []string{"progress", "handover", "counselling", "referral", "other"}

// AddNote stores a note. Translations were made before the transaction.
func (s *State) AddNote(actor Actor, encounterID string, in NoteInput, translations map[string]NoteTranslation,
	now Instant) (*Note, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	e, err := s.encounter(encounterID)
	if err != nil {
		return nil, err
	}
	if e.Stage == "closed" || e.Stage == "entered_in_error" {
		return nil, fault.Conflict("ENCOUNTER_CLOSED", "Notes can only be added to an open encounter.")
	}
	text := strings.TrimSpace(in.Text)
	switch {
	case text == "" || len([]rune(text)) > 4000:
		return nil, fault.Invalid("INVALID_TEXT", "A note must be 1 to 4000 characters.")
	case !slices.Contains(NoteKinds, in.Kind):
		return nil, fault.Invalid("INVALID_OPTION", "kind must be one of "+strings.Join(NoteKinds, ", ")+".")
	case in.Source != "" && in.Source != "typed" && in.Source != "dictated":
		return nil, fault.Invalid("INVALID_OPTION", "source must be typed or dictated.")
	}
	source := in.Source
	if source == "" {
		source = "typed"
	}
	device, _ := s.device(actor)
	n := &Note{ID: NewID(), EncounterID: e.ID, Kind: in.Kind, Text: text, Language: in.Language, Source: source,
		ActorID: actor.ID, DeviceID: device, CreatedAt: now, Translations: translations}
	s.Notes = append(s.Notes, n)
	// The audit row records that a note exists, never its text.
	s.audit(actor, "note_added", e.ID, now, map[string]any{"noteId": n.ID, "kind": n.Kind, "language": n.Language,
		"source": source, "translations": len(translations)})
	return n, nil
}

// EncounterNotes returns an encounter's notes, oldest first.
func (s *State) EncounterNotes(encounterID string) ([]*Note, error) {
	if _, err := s.encounter(encounterID); err != nil {
		return nil, err
	}
	out := []*Note{}
	for _, n := range s.Notes {
		if n.EncounterID == encounterID {
			out = append(out, n)
		}
	}
	return out, nil
}
