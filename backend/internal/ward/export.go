package ward

import "strings"

// ExportRecord is everything an interoperability export needs about one
// encounter: current (latest, not voided) observations and review alerts
// [BFR-FHR].
type ExportRecord struct {
	Facility     string
	Timezone     string
	GeneratedAt  Instant
	Encounter    *Encounter
	Bed          int
	Birth        *StageEvent
	Observations []*Observation
	Alerts       []*Alert
}

// FacilityName is the ward name without the demonstration suffix.
func (s *State) FacilityName() string {
	name, _, _ := strings.Cut(s.Name, " · ")
	return strings.TrimSpace(name)
}

// ExportRecord gathers one encounter for export.
func (s *State) ExportRecord(encounterID string, now Instant) (ExportRecord, error) {
	e, err := s.encounter(encounterID)
	if err != nil {
		return ExportRecord{}, err
	}
	r := ExportRecord{Facility: s.FacilityName(), Timezone: s.Timezone, GeneratedAt: now, Encounter: e,
		Observations: s.currentObservations(e.ID, now), Alerts: []*Alert{}}
	if a := s.liveAssignment(e.ID); a != nil {
		r.Bed = a.Bed
	}
	for i := range e.StageHistory {
		if e.StageHistory[i].Stage == "birth" {
			r.Birth = &e.StageHistory[i]
		}
	}
	for _, a := range s.encounterAlerts(e.ID) {
		if a.Status != "invalidated" {
			r.Alerts = append(r.Alerts, a)
		}
	}
	return r, nil
}
