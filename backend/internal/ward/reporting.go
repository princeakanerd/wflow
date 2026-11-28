package ward

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
)

type BedView struct {
	Bed          int        `json:"bed"`
	AssignmentID string     `json:"assignmentId,omitempty"`
	Encounter    *Encounter `json:"encounter"`
	*BedDetails
}

type BedDetails struct {
	Latest            map[string]*Observation `json:"latest"`
	ConflictingFields []string                `json:"conflictingFields"`
	Progress          *Progress               `json:"progress"`
	Reminders         []Reminder              `json:"reminders"`
	Alerts            []*Alert                `json:"alerts"`
	PendingCount      *int                    `json:"pendingCount,omitempty"`
	// Insights are the Labour Sentinel's countdowns and prepared referral
	// packets for this bed [BFR-SEN].
	Insights []Insight `json:"insights"`
}

type WardView struct {
	Name      string    `json:"name"`
	Timezone  string    `json:"timezone"`
	AsOf      Instant   `json:"asOf"`
	Simulated bool      `json:"simulated"`
	Revision  int       `json:"revision"`
	ProfileID string    `json:"profileId"`
	Beds      []BedView `json:"beds"`
}

func (s *State) View(now Instant) WardView {
	view := WardView{s.Name, s.Timezone, now, s.DemoNow != nil, s.Revision, profileID, make([]BedView, BedCount)}
	for i := range view.Beds {
		bed := &view.Beds[i]
		bed.Bed = i + 1
		a := s.AssignmentAt(bed.Bed, now)
		if a == nil {
			continue
		}
		e, err := s.encounter(a.EncounterID)
		if err != nil {
			continue
		}
		bed.AssignmentID, bed.Encounter = a.ID, e
		rows := s.currentObservations(e.ID, now)
		last := latestRows(rows)
		conflicts := []string{}
		for _, row := range rows {
			newest := last[row.Field]
			if row.ObservedAt.Equal(newest.ObservedAt.Time) && !reflect.DeepEqual(row.Value, newest.Value) &&
				!slices.Contains(conflicts, row.Field) {
				conflicts = append(conflicts, row.Field)
			}
		}
		bed.BedDetails = &BedDetails{Latest: last, ConflictingFields: conflicts,
			Progress: dilationProgress(rows, now), Reminders: s.reminders(e, now, last), Alerts: s.encounterAlerts(e.ID),
			Insights: s.insights(bed.Bed, e, rows, now)}
	}
	return view
}

func (s *State) encounterAlerts(encounter string) []*Alert {
	list := []*Alert{}
	for _, alert := range s.Alerts {
		if alert.EncounterID == encounter {
			list = append(list, alert)
		}
	}
	return list
}

type DueTask struct {
	Bed int `json:"bed"`
	Reminder
}

func DueList(view WardView) []DueTask {
	tasks := []DueTask{}
	for _, bed := range view.Beds {
		if bed.BedDetails == nil {
			continue
		}
		for _, task := range bed.Reminders {
			if task.Field == "fhr" && slices.Contains([]string{"initial_required", "due", "overdue"}, task.Status) {
				tasks = append(tasks, DueTask{bed.Bed, task})
			}
		}
	}
	slices.SortStableFunc(tasks, func(a, b DueTask) int {
		if a.OverdueMinutes > b.OverdueMinutes {
			return -1
		}
		if a.OverdueMinutes < b.OverdueMinutes {
			return 1
		}
		return a.Bed - b.Bed
	})
	return tasks
}

func (s *State) Handover(now Instant, bedNumber int, wall time.Time) (map[string]any, error) {
	list := []BedView{}
	for _, bed := range s.View(now).Beds {
		if bed.Encounter == nil || bedNumber != 0 && bed.Bed != bedNumber {
			continue
		}
		alerts := []*Alert{}
		for _, a := range bed.Alerts {
			if a.Status != "resolved" && a.Status != "invalidated" {
				alerts = append(alerts, a)
			}
		}
		count := 0
		for _, p := range s.Proposals {
			if p.Status == "pending" && p.ExpiresAtMS >= wall.UnixMilli() &&
				slices.ContainsFunc(p.Entries, func(e ProposalEntry) bool { return e.EncounterID == bed.Encounter.ID }) {
				count++
			}
		}
		bed.Alerts, bed.PendingCount = alerts, &count
		list = append(list, bed)
	}
	if bedNumber != 0 && len(list) == 0 {
		return nil, fault.New(404, "BED_EMPTY", "No active encounter at this bed.")
	}
	return map[string]any{"asOf": now, "wardRevision": s.Revision, "timezone": s.Timezone,
		"synthetic": true, "beds": list}, nil
}

type EncounterReport struct {
	Encounter    *Encounter       `json:"encounter"`
	AsOf         Instant          `json:"asOf"`
	Timezone     string           `json:"timezone"`
	ProfileID    string           `json:"profileId"`
	Synthetic    bool             `json:"synthetic"`
	Coverage     string           `json:"coverage"`
	WardRevision int              `json:"wardRevision"`
	Observations []*Observation   `json:"observations"`
	Revisions    []*Observation   `json:"revisions"`
	Assignments  []*Assignment    `json:"assignments"`
	Audit        []map[string]any `json:"audit"`
	Alerts       []*Alert         `json:"alerts"`
	Notes        []*Note          `json:"notes"`
}

func (s *State) Report(encounter string, now Instant) (EncounterReport, error) {
	e, err := s.encounter(encounter)
	if err != nil {
		return EncounterReport{}, err
	}
	report := EncounterReport{Encounter: e, AsOf: now, Timezone: s.Timezone, ProfileID: profileID, Synthetic: true,
		Coverage: "Core observations only", WardRevision: s.Revision,
		Observations: s.currentObservations(e.ID, now), Revisions: []*Observation{}, Assignments: []*Assignment{},
		Audit: []map[string]any{}, Alerts: s.encounterAlerts(e.ID)}
	report.Notes, _ = s.EncounterNotes(e.ID)
	for _, o := range s.Observations {
		if o.EncounterID == e.ID {
			report.Revisions = append(report.Revisions, o)
		}
	}
	for _, a := range s.Assignments {
		if a.EncounterID == e.ID {
			report.Assignments = append(report.Assignments, a)
		}
	}
	for _, a := range s.Audit {
		if a["encounterId"] == e.ID {
			report.Audit = append(report.Audit, a)
		}
	}
	return report, nil
}

func csvText(value string) string {
	trimmed := strings.TrimLeft(value, " \r\n\t\ufeff")
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") ||
		trimmed != "" && strings.ContainsRune("=+@-", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func csvPointer(p *string) string {
	if p == nil {
		return ""
	}
	return csvText(*p)
}

func (r EncounterReport) CSV() ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	rows := [][]string{{"synthetic", "encounter_id", "observation_id", "previous_id", "revision", "bed",
		"field", "value", "unit", "observed_at_utc", "recorded_at_utc", "recorder", "source", "status", "reason"}}
	for _, o := range r.Revisions {
		var value string
		if v, ok := o.Value.(string); ok {
			value = csvText(v)
		} else {
			raw, err := json.Marshal(o.Value)
			if err != nil {
				return nil, err
			}
			value = string(raw)
		}
		rows = append(rows, []string{"true", o.EncounterID, o.ID, csvPointer(o.PreviousID), strconv.Itoa(o.Revision),
			strconv.Itoa(o.Bed), o.Field, value, csvPointer(o.Unit), o.ObservedAt.Format(timestampLayout),
			o.RecordedAt.Format(timestampLayout), o.ActorID, o.Source.Kind, o.Status, csvText(o.Reason)})
	}
	if err := w.WriteAll(rows); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
