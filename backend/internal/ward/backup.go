package ward

import (
	"fmt"
	"sort"
	"time"

	"pehli-saans/backend/internal/fault"
)

const BackupSchema = "pehli-saans-ward"
const BackupSchemaVersion = 1

// Backup is the portable, schema-versioned export of a ward [EXP-005]. It
// never contains audio.
type Backup struct {
	Schema        string  `json:"schema"`
	SchemaVersion int     `json:"schemaVersion"`
	ServerVersion string  `json:"serverVersion"`
	GeneratedAt   Instant `json:"generatedAt"`
	Synthetic     bool    `json:"synthetic"`
	ClockMode     string  `json:"clockMode"`
	State         *State  `json:"state"`
}

// Validation reports whether a ward snapshot is internally consistent.
type Validation struct {
	Valid    bool           `json:"valid"`
	Counts   map[string]int `json:"counts"`
	Problems []string       `json:"problems"`
}

// Validate checks IDs, references and bed occupancy without changing
// anything, so a restore can be previewed safely [EXP-010, AC-107].
func Validate(s *State) Validation {
	v := Validation{Counts: map[string]int{}, Problems: []string{}}
	problem := func(format string, args ...any) {
		if len(v.Problems) < 50 {
			v.Problems = append(v.Problems, fmt.Sprintf(format, args...))
		}
	}
	if s == nil {
		problem("backup has no ward state")
		return v
	}
	if s.Name == "" || s.Timezone == "" {
		problem("ward name or timezone missing")
	}
	if _, err := time.LoadLocation(s.Timezone); s.Timezone != "" && err != nil {
		problem("unknown timezone %q", s.Timezone)
	}
	seen := map[string]string{}
	id := func(kind, value string) {
		if value == "" {
			problem("%s with an empty ID", kind)
			return
		}
		if previous, ok := seen[value]; ok {
			problem("duplicate ID %s (%s and %s)", value, previous, kind)
		}
		seen[value] = kind
	}
	encounters := map[string]bool{}
	for _, e := range s.Encounters {
		id("encounter", e.ID)
		encounters[e.ID] = true
	}
	observations := map[string]bool{}
	for _, o := range s.Observations {
		id("observation", o.ID)
		observations[o.ID] = true
		if !encounters[o.EncounterID] {
			problem("observation %s references a missing encounter", o.ID)
		}
	}
	for _, o := range s.Observations {
		if o.PreviousID != nil && !observations[*o.PreviousID] {
			problem("observation %s revises a missing observation", o.ID)
		}
	}
	for _, a := range s.Alerts {
		id("alert", a.ID)
		if !encounters[a.EncounterID] {
			problem("alert %s references a missing encounter", a.ID)
		}
	}
	for _, p := range s.Proposals {
		id("proposal", p.ID)
	}
	byBed := map[int][]*Assignment{}
	for _, a := range s.Assignments {
		id("assignment", a.ID)
		if !encounters[a.EncounterID] {
			problem("assignment %s references a missing encounter", a.ID)
		}
		if a.Bed < 1 || a.Bed > BedCount {
			problem("assignment %s uses bed %d", a.ID, a.Bed)
		}
		byBed[a.Bed] = append(byBed[a.Bed], a)
	}
	for bed, list := range byBed {
		sort.Slice(list, func(i, j int) bool { return list[i].StartedAt.Before(list[j].StartedAt.Time) })
		for i := 1; i < len(list); i++ {
			prev := list[i-1]
			if prev.EndedAt == nil || prev.EndedAt.After(list[i].StartedAt.Time) {
				problem("bed %d has overlapping assignments %s and %s", bed, prev.ID, list[i].ID)
			}
		}
	}
	v.Counts = map[string]int{"encounters": len(s.Encounters), "assignments": len(s.Assignments),
		"observations": len(s.Observations), "proposals": len(s.Proposals), "alerts": len(s.Alerts), "audit": len(s.Audit)}
	v.Valid = len(v.Problems) == 0
	return v
}

// CancelPending marks every pending proposal cancelled with an audit row. A
// restored backup must not revive an old reply context [EXP-011].
func (s *State) CancelPending(reason string, now Instant) int {
	n := 0
	for _, p := range s.Proposals {
		if p.Status == "pending" {
			p.Status = "cancelled"
			n++
			s.audit(systemActor, "proposal_cancelled", "", now, map[string]any{"proposalId": p.ID, "reason": reason})
		}
	}
	return n
}

// AuditFilter selects audit rows [COR-010].
type AuditFilter struct {
	EncounterID, ActorID, DeviceID, Type string
	From, To                             *Instant
	Limit                                int
}

// AuditQuery returns matching rows, newest first.
func (s *State) AuditQuery(f AuditFilter) ([]map[string]any, error) {
	if f.Limit == 0 {
		f.Limit = 200
	}
	if f.Limit < 1 || f.Limit > 1000 {
		return nil, fault.Invalid("INVALID_NUMBER", "Limit must be from 1 to 1000.")
	}
	out := []map[string]any{}
	for i := len(s.Audit) - 1; i >= 0 && len(out) < f.Limit; i-- {
		row := s.Audit[i]
		if f.EncounterID != "" && row["encounterId"] != f.EncounterID || f.ActorID != "" && row["actorId"] != f.ActorID ||
			f.Type != "" && row["type"] != f.Type || f.DeviceID != "" && row["deviceId"] != f.DeviceID {
			continue
		}
		if f.From != nil || f.To != nil {
			at, ok := auditTime(row["at"])
			if !ok || f.From != nil && at.Before(f.From.Time) || f.To != nil && at.After(f.To.Time) {
				continue
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// auditTime reads the "at" field, which is an Instant before persistence and
// an ISO string after a round trip through JSON.
func auditTime(v any) (time.Time, bool) {
	switch at := v.(type) {
	case Instant:
		return at.Time, true
	case string:
		t, err := time.Parse(time.RFC3339Nano, at)
		return t, err == nil
	}
	return time.Time{}, false
}
