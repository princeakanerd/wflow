package ward

import (
	"time"

	"pehli-saans/backend/internal/i18n"
)

// Referral is the summary a receiving hospital needs at once, with a plain
// explanation for the family in their language [BFR-REF-01]. It addresses
// the third delay (in receiving care) of the three-delays model.
type Referral struct {
	Title        string            `json:"title"`
	GeneratedAt  Instant           `json:"generatedAt"`
	Encounter    *Encounter        `json:"encounter"`
	Bed          int               `json:"bed,omitempty"`
	Summary      []string          `json:"summary"`      // English, for the receiving team
	Latest       []*Observation    `json:"latest"`       // newest reading of each field
	OpenAlerts   []*Alert          `json:"openAlerts"`   // with their documented actions
	Medications  []*Observation    `json:"medications"`  // oxytocin doses
	Notes        []*Note           `json:"notes"`        // referral and handover notes
	Family       map[string]string `json:"family"`       // explanation for the family
	FamilyLocale string            `json:"familyLocale"` // the mother's language
}

// Referral builds the summary for an encounter.
func (s *State) Referral(encounterID string, now Instant, wall time.Time) (Referral, error) {
	e, err := s.encounter(encounterID)
	if err != nil {
		return Referral{}, err
	}
	en := i18n.English()
	r := Referral{Title: en.Msg("referralTitle"), GeneratedAt: now, Encounter: e, Latest: []*Observation{},
		OpenAlerts: []*Alert{}, Medications: []*Observation{}, Notes: []*Note{}, Family: map[string]string{}}
	view := s.View(now)
	for _, b := range view.Beds {
		if b.Encounter != nil && b.Encounter.ID == e.ID {
			r.Bed = b.Bed
			r.Summary = append(r.Summary, bedSentence(b, now, s.location(), en))
		}
	}
	r.Summary = append(r.Summary, s.Trends(e.ID, now, en)...)
	rows := s.currentObservations(e.ID, now)
	for _, o := range latestRows(rows) {
		r.Latest = append(r.Latest, o)
	}
	for _, o := range rows {
		if o.Field == "oxytocin" {
			r.Medications = append(r.Medications, o)
		}
	}
	for _, a := range s.encounterAlerts(e.ID) {
		if a.Current && a.Status != "resolved" && a.Status != "invalidated" {
			r.OpenAlerts = append(r.OpenAlerts, a)
		}
	}
	notes, _ := s.EncounterNotes(e.ID)
	for _, n := range notes {
		if n.Kind == "referral" || n.Kind == "handover" {
			r.Notes = append(r.Notes, n)
		}
	}
	r.FamilyLocale = e.Language
	if r.FamilyLocale == "" {
		r.FamilyLocale = "hi-IN"
	}
	for _, l := range []string{r.FamilyLocale, "en-IN"} {
		r.Family[l] = i18n.Get(l).Msg("referralFamily")
	}
	return r, nil
}
