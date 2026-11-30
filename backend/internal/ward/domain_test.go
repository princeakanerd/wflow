package ward

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"pehli-saans/backend/internal/fault"
)

var nurse = Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}

func requireFault(t *testing.T, err error, code string) {
	t.Helper()
	var problem *fault.Error
	if !errors.As(err, &problem) || problem.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestWardAssignmentsAndStageLifecycle(t *testing.T) {
	s := DemoState()
	now := s.Now(time.Now())
	meena := s.Encounters[2]
	_, _, err := s.Admit(nurse, AdmitInput{Name: "Overlap", Bed: 3}, now)
	requireFault(t, err, "BED_OCCUPIED")
	_, move, err := s.Move(nurse, meena.ID, 5, 1, now)
	if err != nil || move.EncounterID != meena.ID || s.AssignmentAt(3, now) != nil {
		t.Fatalf("move: %+v %v", move, err)
	}
	if a := s.AssignmentAt(3, At(now.Add(-time.Second))); a == nil || a.EncounterID != meena.ID {
		t.Fatal("prior assignment lost")
	}
	_, _, err = s.Move(nurse, meena.ID, 6, 1, now)
	requireFault(t, err, "STALE_ENCOUNTER")
	for _, stage := range []StageInput{{Stage: "second", Pushing: true},
		{Stage: "birth", Birth: &Birth{Cry: "cried"}}, {Stage: "closed"}} {
		event, err := preparingStage(meena, nurse, stage, now)
		if err != nil {
			t.Fatal(err)
		}
		s.applyStage(meena, nurse, event, now)
	}
	if meena.Stage != "closed" || meena.PushingStartedAt == nil || s.AssignmentAt(5, now) != nil {
		t.Fatal("unexpected encounter lifecycle")
	}
}

func TestObservationConfirmationAndAtomicRouting(t *testing.T) {
	s := DemoState()
	wall := time.Now()
	now := s.Now(wall)
	input := ProposalInput{Kind: "record", SessionID: "test", Entries: []EntryInput{
		{Bed: 1, Observations: []ObservationInput{{Field: "fhr", Value: 138}}},
		{Bed: 3, Observations: []ObservationInput{{Field: "fhr", Value: 104}}},
	}}
	p, err := s.Propose(nurse, input, now, wall)
	if err != nil {
		t.Fatal(err)
	}
	count := len(s.Observations)
	_, err = s.ConfirmProposal(p, nurse, false, now)
	requireFault(t, err, "READBACK_REQUIRED")
	if err = p.Arm(wall); err != nil {
		t.Fatal(err)
	}
	_, err = s.PendingProposal(nurse, p.ID, ProposalRef{"test", 1}, wall.Add(ArmWindow+time.Second))
	requireFault(t, err, "PROPOSAL_EXPIRED")
	if _, _, err = s.Move(nurse, s.Encounters[2].ID, 5, 1, now); err != nil {
		t.Fatal(err)
	}
	_, err = s.ConfirmProposal(p, nurse, false, now)
	requireFault(t, err, "STALE_ASSIGNMENT")
	if count != len(s.Observations) {
		t.Fatal("partial write")
	}
	p.Status = "cancelled"
	input.Entries[1].Bed = 5
	p, err = s.Propose(nurse, input, now, wall)
	if err != nil {
		t.Fatal(err)
	}
	p.Arm(wall)
	result, err := s.ConfirmProposal(p, nurse, false, now)
	if err != nil || len(result.Observations) != 2 || result.Observations[1].Bed != 5 {
		t.Fatalf("confirmation: %+v %v", result, err)
	}
}

func TestObservationValidationAndReviewBoundaries(t *testing.T) {
	f := "°F"
	r, err := reading(ObservationInput{Field: "temperature", Value: 99.5, Unit: &f})
	if err != nil || r.Value != 37.5 {
		t.Fatalf("conversion: %+v %v", r, err)
	}
	_, err = reading(ObservationInput{Field: "bp", Value: map[string]any{"systolic": 90, "diastolic": 140}})
	requireFault(t, err, "AMBIGUOUS_BP")
	tests := []struct {
		field string
		value any
		codes []string
	}{
		{"fhr", 109, []string{"FHR_LOW"}}, {"fhr", 110, nil}, {"fhr", 159, nil}, {"fhr", 160, []string{"FHR_HIGH"}},
		{"pulse", 59, []string{"PULSE_LOW"}}, {"pulse", 60, nil}, {"pulse", 119, nil}, {"pulse", 120, []string{"PULSE_HIGH"}},
		{"temperature", 34.9, []string{"TEMPERATURE_LOW"}}, {"temperature", 35, nil}, {"temperature", 37.4, nil}, {"temperature", 37.5, []string{"TEMPERATURE_HIGH"}},
		{"contractions", 2, []string{"CONTRACTIONS_LOW"}}, {"contractions", 3, nil}, {"contractions", 5, nil}, {"contractions", 6, []string{"CONTRACTIONS_HIGH"}},
		{"duration", 19, []string{"DURATION_LOW"}}, {"duration", 20, nil}, {"duration", 60, nil}, {"duration", 61, []string{"DURATION_HIGH"}},
		{"liquor", "green_ungraded", nil}, {"liquor", "blood", []string{"LIQUOR_BLOOD"}}, {"liquor", "meconium_3", []string{"LIQUOR_MECONIUM_3"}},
		{"bp", map[string]any{"systolic": 79, "diastolic": 60}, []string{"BP_SYSTOLIC_LOW"}},
		{"bp", map[string]any{"systolic": 80, "diastolic": 60}, []string{}},
		{"bp", map[string]any{"systolic": 139, "diastolic": 90}, []string{"BP_DIASTOLIC_HIGH"}},
		{"bp", map[string]any{"systolic": 140, "diastolic": 90}, []string{"BP_SYSTOLIC_HIGH", "BP_DIASTOLIC_HIGH"}},
	}
	for _, pair := range tests {
		if actual := reviewCodes(pair.field, pair.value); !reflect.DeepEqual(actual, pair.codes) {
			t.Errorf("%s %v gave %v, want %v", pair.field, pair.value, actual, pair.codes)
		}
	}
}

func TestPacedCervicalReviewAndCorrection(t *testing.T) {
	for cm, minutes := range lagLimits {
		s := DemoState()
		now := s.Now(time.Now())
		e := s.Encounters[2]
		start := At(now.Add(-time.Duration(minutes) * time.Minute))
		entry := &Observation{ID: "first", RootID: "first", EncounterID: e.ID, Status: "active", ObservedAt: start,
			Reading: Reading{Field: "dilation", Value: cm}}
		latest := &Observation{ID: "latest", RootID: "latest", EncounterID: e.ID, Status: "active",
			ObservedAt: At(now.Add(-time.Minute)), Reading: Reading{Field: "dilation", Value: cm}}
		rows := []*Observation{entry, latest}
		hasLag := func(rows []*Observation, at Instant) bool {
			for _, finding := range currentFindings(e, rows, at) {
				if finding.Code == "DILATION_LAG" {
					return true
				}
			}
			return false
		}
		if hasLag(rows, At(now.Add(-time.Millisecond))) || !hasLag(rows, now) {
			t.Errorf("%g cm: incorrect boundary at %d min", cm, minutes)
		}
		if minutes >= 240 && hasLag(rows[:1], now) {
			t.Errorf("%g cm: stale measurement triggered a new lag alert", cm)
		}
	}
	s := DemoState()
	now := s.Now(time.Now())
	parent := s.Observations[5]
	parent.Value = float64(104)
	s.RefreshAlerts(now)
	var focal *Alert
	for _, a := range s.Alerts {
		if a.Code == "FHR_LOW" {
			focal = a
			break
		}
	}
	if focal == nil {
		t.Fatal("expected a source alert")
	}
	next := *parent
	next.ID, next.Revision, next.Value = "corrected", 2, float64(140)
	s.Observations = append(s.Observations, &next)
	s.RefreshAlerts(now)
	if focal.Status != "invalidated" || focal.Source.Value != float64(104) {
		t.Fatalf("source alert history lost: %+v", focal)
	}
}

func TestUnusualReadingRequiresVerificationAndIgnoresIncompleteBP(t *testing.T) {
	s := DemoState()
	wall := time.Now()
	now := s.Now(wall)
	p, err := s.Propose(nurse, ProposalInput{Kind: "record", SessionID: "exception", Entries: []EntryInput{
		{Bed: 3, Observations: []ObservationInput{{Field: "fhr", Value: 14}}},
	}}, now, wall)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Arm(wall); err != nil {
		t.Fatal(err)
	}
	_, err = s.ConfirmProposal(p, nurse, false, now)
	requireFault(t, err, "RECHECK_REQUIRED")
	res, err := s.ConfirmProposal(p, nurse, true, now)
	if err != nil || len(res.Observations) != 1 || res.Observations[0].Value != float64(14) {
		t.Fatalf("exception: %+v %v", res, err)
	}
	_, err = reading(ObservationInput{Field: "bp", Value: map[string]any{"systolic": 140}})
	requireFault(t, err, "INVALID_OBSERVATION")
}
