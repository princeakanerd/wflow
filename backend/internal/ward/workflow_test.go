package ward

import (
	"strings"
	"testing"
	"time"
)

func TestClockModes(t *testing.T) {
	s := DemoState()
	sim := s.Now(time.Now())
	wall := sim.Add(-time.Hour) // a wall clock earlier than the simulated one
	if _, _, err := s.SetClock("real", wall); err == nil {
		t.Fatal("switching to real time must not move time backwards")
	}
	if _, _, err := s.SetClock("running", wall); err != nil || s.ClockMode() != "running" {
		t.Fatalf("running: %v %s", err, s.ClockMode())
	}
	if got := s.Now(wall.Add(10 * time.Minute)); !got.Equal(sim.Add(10 * time.Minute)) {
		t.Fatalf("running clock did not advance with wall time: %v", got)
	}
	if _, _, err := s.SetClock("paused", wall.Add(10*time.Minute)); err != nil || s.ClockMode() != "paused" {
		t.Fatal("pause")
	}
	if got := s.Now(wall.Add(time.Hour)); !got.Equal(sim.Add(10 * time.Minute)) {
		t.Fatalf("paused clock moved: %v", got)
	}
	if _, _, err := s.SetClock("real", sim.Add(2*time.Hour)); err != nil || s.ClockMode() != "real" {
		t.Fatalf("real: %v", err)
	}
	if _, _, err := s.SetClock("sideways", time.Now()); err == nil {
		t.Fatal("accepted unknown mode")
	}
}

func TestShiftLifecycle(t *testing.T) {
	s := DemoState()
	wall := time.Now()
	now := s.Now(wall)
	sh, err := s.StartShift(nurse, "tablet-1", now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.StartShift(nurse, "tablet-2", now)
	requireFault(t, err, "SHIFT_ACTIVE")
	_, err = s.ChangeShift(Actor{ID: "other", Initials: "OT", Role: "nurse"}, sh.ID, "end", now, wall)
	requireFault(t, err, "SHIFT_NOT_OWNED")
	if _, err := s.Propose(nurse, ProposalInput{Kind: "record", SessionID: "sh", Entries: []EntryInput{
		{Bed: 1, Observations: []ObservationInput{{Field: "fhr", Value: 140.0}}}}}, now, wall); err != nil {
		t.Fatal(err)
	}
	_, err = s.ChangeShift(nurse, sh.ID, "end", now, wall)
	requireFault(t, err, "CONFIRMATION_PENDING")
	later := wall.Add(3 * time.Minute) // the proposal has expired
	if _, err := s.ChangeShift(nurse, sh.ID, "pause", now, later); err != nil || sh.Status != "paused" {
		t.Fatalf("pause: %v", err)
	}
	_, err = s.ChangeShift(nurse, sh.ID, "pause", now, later)
	requireFault(t, err, "INVALID_SHIFT_CHANGE")
	alerts := len(s.Alerts)
	if _, err := s.ChangeShift(nurse, sh.ID, "end", now, later); err != nil || sh.EndedAt == nil {
		t.Fatalf("end: %v", err)
	}
	if s.CurrentShift(nurse.ID) != nil || len(s.Alerts) != alerts || len(s.Encounters) != 4 {
		t.Fatal("ending a shift must not touch encounters or alerts")
	}
	_, err = s.StartShift(nurse, "bad id!", now)
	requireFault(t, err, "INVALID_ID")
}

func TestMuteKeepsVisualAlert(t *testing.T) {
	s := DemoState()
	now := s.Now(time.Now())
	s.RefreshAlerts(now)
	notes := s.Notifications(now)
	if len(notes) == 0 {
		t.Fatal("fixture should have a review alert (Bed 4 cervical lag)")
	}
	a := notes[0]
	_, err := s.RecordAlertEvent(nurse, a.AlertID, AlertInput{Type: "mute", ExpectedVersion: a.AlertVersion, Minutes: 31}, now)
	requireFault(t, err, "INVALID_NUMBER")
	alert, err := s.RecordAlertEvent(nurse, a.AlertID, AlertInput{Type: "mute", ExpectedVersion: a.AlertVersion, Minutes: 10}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range s.Notifications(now) {
		if n.AlertID == a.AlertID {
			t.Fatal("muted alert still queued for audio")
		}
	}
	if !alert.Current || alert.Status != "open" {
		t.Fatal("mute must not acknowledge or close the alert")
	}
	found := false
	for _, n := range s.Notifications(At(now.Add(11 * time.Minute))) {
		found = found || n.AlertID == a.AlertID
	}
	if !found {
		t.Fatal("mute did not expire")
	}
}

func TestSpokenAnswers(t *testing.T) {
	s := DemoState()
	now := s.Now(time.Now())
	s.RefreshAlerts(now)
	bed4, err := s.BedSummary(4, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Bed 4, Pooja, first stage", "Cervix 6 cm, first documented at 05:30, 5 h 10 min ago",
		"last checked 10:40", "FHR 138, 35 min ago", "FHR overdue by 5 min", "Open review: cervical progress review"} {
		if !strings.Contains(bed4["en-IN"], want) {
			t.Errorf("English answer lacks %q: %s", want, bed4["en-IN"])
		}
	}
	if !strings.Contains(bed4["hi-IN"], "5 घंटे 10 मिनट") || !strings.Contains(bed4["hi-IN"], "बेड 4") {
		t.Errorf("Hindi answer: %s", bed4["hi-IN"])
	}
	due := DueSummary(s.View(now))
	if !strings.HasPrefix(due["en-IN"], "Bed 2: FHR overdue by 20 min, last reading 50 min ago. Bed 4: FHR overdue by 5 min") ||
		!strings.Contains(due["en-IN"], "Bed 1: FHR due now") || strings.Contains(due["en-IN"], "Bed 3") {
		t.Errorf("due answer must keep overdue and age distinct and omit Bed 3: %s", due["en-IN"])
	}
	if _, err := s.BedSummary(6, now); err == nil {
		t.Fatal("empty bed must not get a summary")
	}
	chunks, err := s.HandoverSpeech(now, 0, "hi-IN", time.Now())
	if err != nil || len(chunks) != 4 || chunks[0].Bed != 1 {
		t.Fatalf("handover chunks: %v %v", len(chunks), err)
	}
	all := DueTasks(s.View(now), true)
	fields := map[string]bool{}
	for _, task := range all {
		fields[task.Field] = true
	}
	if !fields["fhr"] || !fields["pulse"] || len(all) <= len(DueList(s.View(now))) {
		t.Fatalf("all-field due list should include more than FHR: %v", fields)
	}
}

func TestValidateBackup(t *testing.T) {
	s := DemoState()
	if v := Validate(s); !v.Valid || v.Counts["encounters"] != 4 {
		t.Fatalf("fixture invalid: %+v", v)
	}
	s.Observations[1].ID = s.Observations[0].ID
	if v := Validate(s); v.Valid || !strings.Contains(strings.Join(v.Problems, ";"), "duplicate ID") {
		t.Fatalf("duplicate not found: %+v", v)
	}
	s = DemoState()
	clone := *s.Assignments[0]
	clone.ID = NewID()
	s.Assignments = append(s.Assignments, &clone)
	if v := Validate(s); v.Valid || !strings.Contains(strings.Join(v.Problems, ";"), "overlapping") {
		t.Fatalf("overlap not found: %+v", v)
	}
	if v := Validate(nil); v.Valid {
		t.Fatal("nil state accepted")
	}
}

func TestAuditQueryAndPilot(t *testing.T) {
	s := DemoState()
	now := s.Now(time.Now())
	rows, err := s.AuditQuery(AuditFilter{Type: "encounter_admitted", Limit: 2})
	if err != nil || len(rows) != 2 || rows[0]["type"] != "encounter_admitted" {
		t.Fatalf("audit filter: %v %v", rows, err)
	}
	if _, err := s.AuditQuery(AuditFilter{Limit: 5000}); err == nil {
		t.Fatal("limit not bounded")
	}
	future := At(now.Add(time.Hour))
	if rows, _ := s.AuditQuery(AuditFilter{From: &future}); len(rows) != 0 {
		t.Fatal("time filter ignored")
	}
	p := s.Pilot(now)
	slots := map[int][2]int{}
	for _, e := range p.Encounters {
		slots[e.Bed] = [2]int{e.FHRCovered, e.FHRSlots}
		if strings.Contains(e.Ref, "Pooja") {
			t.Fatal("pilot metrics must not contain names")
		}
	}
	// Bed 2: first stage from 09:50, one complete 30-minute slot, covered by
	// the 09:50 reading. Bed 4: ten complete slots since 05:30, one covered.
	if slots[2] != [2]int{1, 1} || slots[4] != [2]int{1, 10} {
		t.Fatalf("unexpected completeness: %v", slots)
	}
	if p.EntryDelayMinutes.N != 0 || p.EntriesBySource["seed"] == 0 || p.Definitions["fhrCompleteness"] == "" {
		t.Fatalf("seed entries must not count as clinician entries: %+v", p.EntryDelayMinutes)
	}
}

func TestNarrationInEveryLanguage(t *testing.T) {
	s := DemoState()
	now := s.Now(time.Now())
	for _, locale := range []string{"en-IN", "hi-IN", "te-IN", "ur-IN"} {
		for _, view := range NarrationViews {
			chunks, err := s.Narrate(view, 4, now, time.Now(), locale)
			if err != nil || len(chunks) < 2 || chunks[len(chunks)-1].Kind != "end" {
				t.Fatalf("%s %s: %v %+v", locale, view, err, chunks)
			}
		}
	}
	ward, _ := s.Narrate("ward", 0, now, time.Now(), "en-IN")
	if !strings.HasPrefix(ward[0].Text, "4 of 6 beds occupied.") {
		t.Fatalf("overview: %q", ward[0].Text)
	}
	bed, _ := s.Narrate("bed", 4, now, time.Now(), "en-IN")
	var trends []string
	for _, c := range bed {
		if c.Kind == "trend" {
			trends = append(trends, c.Text)
		}
	}
	if len(trends) == 0 || !strings.Contains(strings.Join(trends, " "), "Cervix from") {
		t.Fatalf("bed 4 trends: %v", trends)
	}
	if _, err := s.Narrate("calendar", 0, now, time.Now(), "en-IN"); err == nil {
		t.Fatal("unknown view accepted")
	}
	empty, _ := s.Narrate("bed", 6, now, time.Now(), "hi-IN")
	if empty[0].Text != "बेड 6 खाली है।" {
		t.Fatalf("empty bed: %q", empty[0].Text)
	}
}
