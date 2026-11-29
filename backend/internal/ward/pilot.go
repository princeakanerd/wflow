package ward

import (
	"math"
	"sort"
	"time"
)

// Pilot metrics are de-identified: no names, only a short encounter
// reference and the bed [MET-009]. Definitions are returned with the numbers
// so a percentage is never read without its denominator [MET-001].

type EncounterCompleteness struct {
	Ref          string  `json:"ref"`
	Bed          int     `json:"bed,omitempty"`
	Stage        string  `json:"stage"`
	FHRSlots     int     `json:"fhrSlots"`
	FHRCovered   int     `json:"fhrCovered"`
	Completeness float64 `json:"completeness"`
}

type Distribution struct {
	N      int     `json:"n"`
	Median float64 `json:"median"`
	P90    float64 `json:"p90"`
}

type PilotMetrics struct {
	AsOf                Instant                 `json:"asOf"`
	Definitions         map[string]string       `json:"definitions"`
	Encounters          []EncounterCompleteness `json:"encounters"`
	WardFHRCompleteness float64                 `json:"wardFhrCompleteness"`
	EntryDelayMinutes   Distribution            `json:"entryDelayMinutes"`
	RetrospectiveShare  float64                 `json:"retrospectiveShare"`
	AlertResponse       Distribution            `json:"alertResponseMinutes"`
	AlertsUnanswered    int                     `json:"alertsUnanswered"`
	Proposals           map[string]int          `json:"proposals"`
	EntriesBySource     map[string]int          `json:"entriesBySource"`
}

func distribution(values []float64) Distribution {
	if len(values) == 0 {
		return Distribution{}
	}
	sort.Float64s(values)
	at := func(p float64) float64 {
		return values[max(0, min(len(values)-1, int(math.Ceil(p*float64(len(values))))-1))]
	}
	return Distribution{N: len(values), Median: at(0.5), P90: at(0.9)}
}

type interval struct {
	from, to time.Time
	minutes  int
}

// monitoredIntervals derives first- and second-stage periods from the
// encounter's stage history.
func monitoredIntervals(e *Encounter, now Instant) []interval {
	var out []interval
	for i, ev := range e.StageHistory {
		minutes := map[string]int{"first": 30, "second": 5}[ev.Stage]
		if minutes == 0 {
			continue
		}
		end := now.Time
		if i+1 < len(e.StageHistory) {
			end = e.StageHistory[i+1].EffectiveAt.Time
		}
		if end.After(ev.EffectiveAt.Time) {
			out = append(out, interval{ev.EffectiveAt.Time, end, minutes})
		}
	}
	return out
}

func (s *State) Pilot(now Instant) PilotMetrics {
	m := PilotMetrics{AsOf: now, Encounters: []EncounterCompleteness{}, Proposals: map[string]int{}, EntriesBySource: map[string]int{},
		Definitions: map[string]string{
			"fhrCompleteness":    "Monitored time from the stage history is split into consecutive slots of the stage's FHR interval (30 min first stage, 5 min second stage); a slot is covered when a confirmed, active FHR observation falls inside it. Incomplete trailing slots are not counted.",
			"entryDelayMinutes":  "recordedAt − observedAt for original (revision 1) clinician entries; seeded fixtures excluded. A short delay does not prove bedside measurement.",
			"alertResponse":      "Minutes from alert detection to the first documented action (acknowledge, doctor informed, reassessment, resolve). A documented action is not proof that care occurred.",
			"entriesBySource":    "Observation revisions by source: speech, typed, manual, offline_manual or seed.",
			"retrospectiveShare": "Share of original clinician entries recorded with an observation time before capture.",
		}}
	var covered, slots int
	for _, e := range s.Encounters {
		var fhr []time.Time
		for _, o := range s.currentObservations(e.ID, now) {
			if o.Field == "fhr" {
				fhr = append(fhr, o.ObservedAt.Time)
			}
		}
		c := EncounterCompleteness{Ref: e.ID[:8], Stage: e.Stage}
		if a := s.liveAssignment(e.ID); a != nil {
			c.Bed = a.Bed
		}
		for _, iv := range monitoredIntervals(e, now) {
			width := time.Duration(iv.minutes) * time.Minute
			for start := iv.from; !start.Add(width).After(iv.to); start = start.Add(width) {
				c.FHRSlots++
				for _, t := range fhr {
					if !t.Before(start) && t.Before(start.Add(width)) {
						c.FHRCovered++
						break
					}
				}
			}
		}
		if c.FHRSlots == 0 {
			continue
		}
		c.Completeness = float64(c.FHRCovered) / float64(c.FHRSlots)
		covered += c.FHRCovered
		slots += c.FHRSlots
		m.Encounters = append(m.Encounters, c)
	}
	if slots > 0 {
		m.WardFHRCompleteness = float64(covered) / float64(slots)
	}
	var delays []float64
	retro := 0
	for _, o := range s.Observations {
		m.EntriesBySource[o.Source.Kind]++
		if o.Revision == 1 && o.Source.Kind != "seed" {
			delays = append(delays, o.RecordedAt.Sub(o.ObservedAt.Time).Minutes())
			if o.Retrospective {
				retro++
			}
		}
	}
	m.EntryDelayMinutes = distribution(delays)
	if len(delays) > 0 {
		m.RetrospectiveShare = float64(retro) / float64(len(delays))
	}
	var responses []float64
	for _, a := range s.Alerts {
		if a.Status == "invalidated" {
			continue
		}
		if len(a.Actions) == 0 {
			m.AlertsUnanswered++
			continue
		}
		for _, act := range a.Actions {
			if act.Type != "mute" && act.Type != "unmute" {
				responses = append(responses, act.RecordedAt.Sub(a.DetectedAt.Time).Minutes())
				break
			}
		}
	}
	m.AlertResponse = distribution(responses)
	for _, p := range s.Proposals {
		m.Proposals[p.Status]++
		m.Proposals["source:"+p.Source.Kind]++
	}
	for k, n := range s.ArchivedProposals {
		m.Proposals[k] += n
	}
	return m
}
