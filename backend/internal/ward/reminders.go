package ward

import (
	"reflect"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
)

type Deferral struct {
	EncounterID       string  `json:"encounterId"`
	Field             string  `json:"field"`
	Until             Instant `json:"until"`
	Reason            string  `json:"reason"`
	LastObservationID *string `json:"lastObservationId"`
	StageStartedAt    Instant `json:"stageStartedAt"`
	ActorID           string  `json:"actorId"`
	RecordedAt        Instant `json:"recordedAt"`
}

type Reminder struct {
	Field             string    `json:"field"`
	IntervalMinutes   int       `json:"intervalMinutes"`
	Status            string    `json:"status"`
	DueAt             Instant   `json:"dueAt"`
	LastObservedAt    *Instant  `json:"lastObservedAt"`
	LastObservationID *string   `json:"lastObservationId"`
	AgeMinutes        *float64  `json:"ageMinutes"`
	OverdueMinutes    float64   `json:"overdueMinutes"`
	Deferral          *Deferral `json:"deferral"`
}

type DeferInput struct {
	Field  string  `json:"field"`
	Until  Instant `json:"until"`
	Reason string  `json:"reason"`
}

var schedule = []struct {
	field         string
	first, second int
}{
	{"fhr", 30, 5}, {"contractions", 30, 15}, {"dilation", 240, 0},
	{"pulse", 240, 240}, {"bp", 240, 240}, {"temperature", 240, 240},
}

func latestRows(rows []*Observation) map[string]*Observation {
	last := map[string]*Observation{}
	for _, row := range rows {
		last[row.Field] = row
	}
	return last
}

func (s *State) reminders(e *Encounter, now Instant, latest map[string]*Observation) []Reminder {
	out := []Reminder{}
	if !e.monitored() {
		return out
	}
	for _, rule := range schedule {
		interval := rule.first
		if e.Stage == "second" {
			interval = rule.second
		}
		if interval == 0 {
			continue
		}
		last := latest[rule.field]
		r := Reminder{Field: rule.field, IntervalMinutes: interval, DueAt: e.StageStartedAt}
		if last != nil {
			r.DueAt = At(last.ObservedAt.Add(time.Duration(interval) * time.Minute))
			r.LastObservedAt, r.LastObservationID = &last.ObservedAt, &last.ID
			age := now.Sub(last.ObservedAt.Time).Minutes()
			r.AgeMinutes = &age
		}
		for i := len(s.Deferrals) - 1; i >= 0; i-- {
			d := &s.Deferrals[i]
			if d.EncounterID == e.ID && d.Field == r.Field && reflect.DeepEqual(d.LastObservationID, r.LastObservationID) &&
				d.StageStartedAt.Equal(e.StageStartedAt.Time) {
				r.Deferral, r.DueAt = d, d.Until
				break
			}
		}
		r.Status = "upcoming"
		switch {
		case r.Deferral != nil && now.Before(r.DueAt.Time):
			r.Status = "deferred"
		case last == nil && r.Deferral == nil:
			r.Status = "initial_required"
		case now.Equal(r.DueAt.Time):
			r.Status = "due"
		case now.After(r.DueAt.Time):
			r.Status = "overdue"
		}
		r.OverdueMinutes = max(0, now.Sub(r.DueAt.Time).Minutes())
		out = append(out, r)
	}
	return out
}

func (s *State) Defer(actor Actor, encounterID string, in DeferInput, now Instant) (Deferral, error) {
	e, err := s.encounter(encounterID)
	if err != nil {
		return Deferral{}, err
	}
	if !in.Until.After(now.Time) || in.Until.After(now.Add(24*time.Hour)) {
		return Deferral{}, fault.Invalid("INVALID_TIME", "Follow-up must be within the next 24 hours.")
	}
	if !input.Label(in.Reason, 400) {
		return Deferral{}, fault.Invalid("INVALID_TEXT", "Enter a reason for follow-up.")
	}
	for _, r := range s.reminders(e, now, latestRows(s.currentObservations(e.ID, now))) {
		if r.Field == in.Field {
			d := Deferral{e.ID, in.Field, in.Until, in.Reason, r.LastObservationID, e.StageStartedAt, actor.ID, now}
			s.Deferrals = append(s.Deferrals, d)
			s.audit(actor, "reminder_deferred", e.ID, now, map[string]any{"deferral": d})
			return d, nil
		}
	}
	return Deferral{}, fault.New(404, "REMINDER_NOT_FOUND", "This observation schedule is unavailable.")
}
