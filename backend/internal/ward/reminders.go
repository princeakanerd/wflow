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

// postpartumSchedule checks the mother every 15 minutes for the first two
// hours after birth [BFR-PPC-02]. It is a demonstration profile: a
// facility's own protocol replaces it.
var postpartumSchedule = []struct {
	field    string
	interval int
}{{"pulse", 15}, {"bp", 15}, {"blood_loss", 15}, {"uterine_tone", 15}}

const (
	postpartumWindow = 2 * time.Hour
	breastfeedingDue = 60 * time.Minute
)

func (s *State) reminders(e *Encounter, now Instant, latest map[string]*Observation) []Reminder {
	out := []Reminder{}
	type rule struct {
		field    string
		interval int
	}
	var rules []rule
	switch {
	case e.monitored():
		for _, r := range schedule {
			interval := r.first
			if e.Stage == "second" {
				interval = r.second
			}
			rules = append(rules, rule{r.field, interval})
		}
	case e.postpartum() && now.Sub(e.StageStartedAt.Time) <= postpartumWindow:
		for _, r := range postpartumSchedule {
			rules = append(rules, rule{r.field, r.interval})
		}
	}
	if e.postpartum() && latest["breastfeeding"] == nil {
		// Breastfeeding should start within an hour of birth; only 50.1% of
		// babies are (NFHS-6, 2023-24; 41.8% in NFHS-5).
		due := At(e.StageStartedAt.Add(breastfeedingDue))
		r := Reminder{Field: "breastfeeding", IntervalMinutes: int(breastfeedingDue.Minutes()), DueAt: due, Status: "upcoming"}
		if !now.Before(due.Time) {
			r.Status, r.OverdueMinutes = "overdue", now.Sub(due.Time).Minutes()
		}
		out = append(out, r)
	}
	for _, rule := range rules {
		interval := rule.interval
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
