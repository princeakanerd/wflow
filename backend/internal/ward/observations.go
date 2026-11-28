package ward

import (
	"sort"
	"strings"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
)

type Source struct {
	Kind              string   `json:"kind"`
	Transcript        *string  `json:"transcript,omitempty"`
	Language          *string  `json:"language,omitempty"`
	Provider          *string  `json:"provider,omitempty"`
	AudioAvailable    bool     `json:"audioAvailable"`
	AudioClipID       string   `json:"audioClipId,omitempty"`
	ClientConfirmedAt *Instant `json:"clientConfirmedAt,omitempty"`
}

type SourceInput struct {
	Kind       string   `json:"kind"`
	Transcript *string  `json:"transcript"`
	Language   *string  `json:"language"`
	Provider   *string  `json:"provider"`
	CapturedAt *Instant `json:"capturedAt"`
}

type Observation struct {
	Reading
	ID            string   `json:"id"`
	RootID        string   `json:"rootId"`
	Revision      int      `json:"revision"`
	EncounterID   string   `json:"encounterId"`
	Bed           int      `json:"bed"`
	ObservedAt    Instant  `json:"observedAt"`
	RecordedAt    Instant  `json:"recordedAt"`
	CapturedAt    *Instant `json:"capturedAt,omitempty"`
	Retrospective bool     `json:"retrospective"`
	ActorID       string   `json:"actorId"`
	Source        Source   `json:"source"`
	Status        string   `json:"status"`
	PreviousID    *string  `json:"previousId"`
	ProposalID    string   `json:"proposalId,omitempty"`
	Reason        string   `json:"reason,omitempty"`
}

func sourceFrom(in *SourceInput) (Source, error) {
	if in == nil {
		return Source{Kind: "manual"}, nil
	}
	s := Source{Kind: in.Kind, Transcript: in.Transcript, Language: in.Language, Provider: in.Provider}
	switch s.Kind {
	case "manual":
		if s.Transcript != nil {
			return Source{}, fault.Invalid("INVALID_SOURCE", "Manual input cannot claim a transcript.")
		}
	case "speech", "typed", "dictation", "fixture":
		if s.Transcript == nil || !input.Label(*s.Transcript, 1200) {
			return Source{}, fault.Invalid("INVALID_SOURCE", "A source transcript is required.")
		}
		text := strings.TrimSpace(*s.Transcript)
		s.Transcript = &text
	default:
		return Source{}, fault.Invalid("INVALID_OPTION", "Source is unsupported.")
	}
	if s.Language != nil && !input.Label(*s.Language, 20) || s.Provider != nil && !input.Label(*s.Provider, 80) {
		return Source{}, fault.Invalid("INVALID_TEXT", "Invalid language or provider.")
	}
	return s, nil
}

func (s *State) currentObservations(encounter string, now Instant) []*Observation {
	positions := make(map[string]int)
	rows := []*Observation{}
	for _, o := range s.Observations {
		if o.EncounterID != encounter || o.ObservedAt.After(now.Time) {
			continue
		}
		if i, ok := positions[o.RootID]; ok {
			rows[i] = o
		} else {
			positions[o.RootID] = len(rows)
			rows = append(rows, o)
		}
	}
	active := []*Observation{}
	for _, o := range rows {
		if o.Status == "active" {
			active = append(active, o)
		}
	}
	sort.SliceStable(active, func(i, j int) bool { return active[i].ObservedAt.Before(active[j].ObservedAt.Time) })
	return active
}

func (s *State) needsRepeat(encounter string, r Reading, at Instant, excludedRoot string) bool {
	v, _ := number(r.Value)
	switch r.Field {
	case "fhr":
		return v < 50 || v > 220
	case "contractions":
		return v > 7
	case "dilation":
		rows := s.currentObservations(encounter, at)
		for i := len(rows) - 1; i >= 0; i-- {
			if rows[i].Field == "dilation" && rows[i].RootID != excludedRoot {
				prior, _ := number(rows[i].Value)
				return v < prior
			}
		}
	}
	return false
}

func (s *State) observation(id string) *Observation {
	for _, row := range s.Observations {
		if row.ID == id {
			return row
		}
	}
	return nil
}

func saveReadings(s *State, e ProposalEntry, p *Proposal, actor Actor, now Instant) []*Observation {
	if p.Kind != "record" {
		orig := s.observation(e.OriginalID)
		r := *orig
		r.ID, r.Revision, r.PreviousID = NewID(), orig.Revision+1, &orig.ID
		r.ActorID, r.RecordedAt, r.Source = actor.ID, now, p.Source
		r.CapturedAt, r.ProposalID, r.Reason = &p.CapturedAt, p.ID, e.Reason
		if e.Reading != nil {
			r.Reading = *e.Reading
			r.RequiresRepeat = e.RequiresRepeat
		} else {
			r.Status = "voided"
		}
		return []*Observation{&r}
	}
	out := make([]*Observation, 0, len(e.Readings))
	for _, r := range e.Readings {
		src := p.Source
		if r.RevisionSource != nil {
			src = *r.RevisionSource
		}
		root := NewID()
		out = append(out, &Observation{Reading: r, ID: root, RootID: root,
			EncounterID: e.EncounterID, Revision: 1, Bed: e.Bed, ObservedAt: *e.ObservedAt,
			RecordedAt: now, CapturedAt: &p.CapturedAt, Retrospective: e.Retrospective,
			ActorID: actor.ID, Source: src, Status: "active", ProposalID: p.ID})
	}
	return out
}
