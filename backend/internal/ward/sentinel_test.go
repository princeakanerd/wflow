package ward

import (
	"strings"
	"testing"
	"time"
)

func insightFor(s *State, now Instant, code string, bed int) *Insight {
	for _, in := range s.Insights(now) {
		if in.Code == code && in.Bed == bed {
			return &in
		}
	}
	return nil
}

func requireAllLocales(t *testing.T, messages map[string]string) {
	t.Helper()
	if len(messages) != 15 {
		t.Fatalf("messages in %d locales, want 15", len(messages))
	}
	for locale, text := range messages {
		if text == "" || strings.Contains(text, "%!") {
			t.Errorf("%s: malformed %q", locale, text)
		}
	}
}

func advance(t *testing.T, s *State, minutes int, wall time.Time) Instant {
	t.Helper()
	now, _, err := s.Advance(minutes, wall)
	if err != nil {
		t.Fatal(err)
	}
	return now
}

// Meena (bed 3) has 7 cm documented 70 minutes before the demo clock. The
// Labour Care Guide lag time at 7 cm is 3 h, so the countdown starts at
// 135 min (75%) and hands over to the DILATION_LAG alert at 180 min.
func TestSentinelCervixCountdownHandsOverToAlert(t *testing.T) {
	s := DemoState()
	wall := time.Now()
	if insightFor(s, s.Now(wall), "CERVIX_WATCH", 3) != nil {
		t.Fatal("countdown before 75% of the threshold")
	}
	now := advance(t, s, 64, wall) // 134 min
	if insightFor(s, now, "CERVIX_WATCH", 3) != nil {
		t.Fatal("countdown one minute early")
	}
	now = advance(t, s, 1, wall) // 135 min
	w := insightFor(s, now, "CERVIX_WATCH", 3)
	if w == nil || w.ThresholdMinutes != 180 || w.RemainingMinutes != 45 || w.Level != "watch" || w.Source != cervixSource {
		t.Fatalf("countdown: %+v", w)
	}
	if got := w.Messages["en-IN"]; got != "Cervix 7 cm for 2 h 15 min; review threshold in 45 min" {
		t.Fatalf("english: %q", got)
	}
	requireAllLocales(t, w.Messages)
	now = advance(t, s, 45, wall) // 180 min: threshold reached
	if insightFor(s, now, "CERVIX_WATCH", 3) != nil {
		t.Fatal("countdown must stop once the alert owns the finding")
	}
	ready := insightFor(s, now, "REFERRAL_READY", 3)
	if ready == nil || len(ready.AlertIDs) != 1 {
		t.Fatalf("stalled progress must prepare the referral packet at once: %+v", ready)
	}
	requireAllLocales(t, ready.Messages)
}

func TestSecondStageReviewFollowsParity(t *testing.T) {
	zero, two := 0, 2
	for _, tc := range []struct {
		parity *int
		limit  int
		basis  string
	}{
		{&zero, 180, "nulliparous"},
		{&two, 120, "multiparous"},
		{nil, 120, "parity not recorded: shorter threshold applied"},
	} {
		s := DemoState()
		wall := time.Now()
		e := s.Encounters[2] // Meena, bed 3
		e.Parity = tc.parity
		event, err := preparingStage(e, nurse, StageInput{Stage: "second"}, s.Now(wall))
		if err != nil {
			t.Fatal(err)
		}
		s.applyStage(e, nurse, event, s.Now(wall))
		watchAt := int(watchFraction * float64(tc.limit))
		now := advance(t, s, watchAt, wall)
		w := insightFor(s, now, "SECOND_STAGE_WATCH", 3)
		if w == nil || w.Basis != tc.basis || w.ThresholdMinutes != tc.limit || w.Source != secondStageSource {
			t.Fatalf("parity %v: countdown %+v", tc.parity, w)
		}
		requireAllLocales(t, w.Messages)
		now = advance(t, s, tc.limit-watchAt-1, wall)
		if secondStageAlert(s) != nil {
			t.Fatalf("parity %v: alert one minute early", tc.parity)
		}
		now = advance(t, s, 1, wall)
		a := secondStageAlert(s)
		if a == nil || !a.Current || a.Status != "open" || a.Source.ThresholdMinutes != tc.limit {
			t.Fatalf("parity %v: alert %+v", tc.parity, a)
		}
		var spoken string
		for _, n := range s.Notifications(now) {
			if n.AlertID == a.ID {
				spoken = n.Message
				requireAllLocales(t, n.Messages)
			}
		}
		want := "Bed 3. Second stage for " + map[int]string{180: "3 h", 120: "2 h"}[tc.limit] + ". Senior clinician review requested."
		if spoken != want {
			t.Fatalf("announcement %q, want %q", spoken, want)
		}
		if insightFor(s, now, "REFERRAL_READY", 3) == nil {
			t.Fatal("second-stage review must prepare the referral packet")
		}
		// Birth ends the stage: the alert is history, not corrected data.
		event, err = preparingStage(e, nurse, StageInput{Stage: "birth"}, now)
		if err != nil {
			t.Fatal(err)
		}
		s.applyStage(e, nurse, event, now)
		s.RefreshAlerts(now)
		if a.Current || a.Status == "invalidated" {
			t.Fatalf("after birth: current=%v status=%s", a.Current, a.Status)
		}
	}
}

func secondStageAlert(s *State) *Alert {
	for _, a := range s.Alerts {
		if a.Code == "SECOND_STAGE_LONG" {
			return a
		}
	}
	return nil
}

// Other review alerts prepare the packet only after staying unresolved for
// the configured interval; resolving one removes the packet.
func TestReferralPacketAfterUnresolvedAlert(t *testing.T) {
	s := DemoState()
	wall := time.Now()
	s.Observations[5].Value = float64(104) // Meena's FHR
	now := s.Now(wall)
	s.RefreshAlerts(now)
	if insightFor(s, now, "REFERRAL_READY", 3) != nil {
		t.Fatal("packet prepared before the alert stayed open")
	}
	now = advance(t, s, 15, wall)
	ready := insightFor(s, now, "REFERRAL_READY", 3)
	if ready == nil {
		t.Fatal("packet not prepared after 15 minutes")
	}
	for _, a := range s.Alerts {
		if a.ID == ready.AlertIDs[0] {
			a.Status = "resolved"
		}
	}
	if insightFor(s, now, "REFERRAL_READY", 3) != nil {
		t.Fatal("a resolved alert still prepared a packet")
	}
}

func TestInsightsAppearOnTheWardView(t *testing.T) {
	s := DemoState()
	now := s.Now(time.Now())
	s.RefreshAlerts(now) // the store does this on every read
	view := s.View(now)
	// Pooja (bed 4) has been at 6 cm for over 5 h: the alert is open and the
	// packet is ready from the first look at the ward.
	bed := view.Beds[3]
	if bed.BedDetails == nil || len(bed.Insights) != 1 || bed.Insights[0].Code != "REFERRAL_READY" {
		t.Fatalf("bed 4 insights: %+v", bed.BedDetails)
	}
	if view.Beds[4].BedDetails != nil {
		t.Fatal("an empty bed has no details")
	}
}
