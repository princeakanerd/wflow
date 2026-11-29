package service_test

import (
	"path/filepath"
	"testing"
	"time"

	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

// TestWatchWardRaisesTimeBasedAlertsUnattended covers BFR-SEN-05: with no
// request in flight, the background watch raises the cervical-lag alert
// when the threshold passes, stamped with the time it passed rather than
// the time someone next looked.
func TestWatchWardRaisesTimeBasedAlertsUnattended(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "ward.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	wall := time.Date(2026, 11, 29, 6, 0, 0, 0, time.UTC)
	app := service.New(store, sarvam.New(""), func() time.Time { return wall })
	ctx := t.Context()

	// Simulated time flows with the (fake) wall clock.
	if err := store.Mutate(ctx, func(s *ward.State) (bool, error) {
		_, _, err := s.SetClock("running", wall)
		return true, err
	}); err != nil {
		t.Fatal(err)
	}
	lagAlerts := func() []*ward.Alert {
		s, err := store.Load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var meena string
		for _, e := range s.Encounters {
			if e.Name == "Meena" {
				meena = e.ID
			}
		}
		var out []*ward.Alert
		for _, a := range s.Alerts {
			if a.EncounterID == meena && a.Code == "DILATION_LAG" && a.Current {
				out = append(out, a)
			}
		}
		return out
	}
	if n, err := app.WatchWard(ctx); err != nil || n != 0 || len(lagAlerts()) != 0 {
		t.Fatalf("nothing is due yet: raised %d, err %v", n, err)
	}

	// Meena's 7 cm lag threshold passes 110 minutes from now (the seed
	// counts it down from 65 minutes, with 45 left). Nobody opens the ward.
	wall = wall.Add(111 * time.Minute)
	if errs := app.SweepOnce(ctx); len(errs) != 0 {
		t.Fatalf("sweep: %v", errs)
	}
	got := lagAlerts()
	if len(got) != 1 {
		t.Fatalf("the watch should raise one cervical-lag alert, got %d", len(got))
	}
	s, _ := store.Load(ctx)
	if want := s.Now(wall); !got[0].DetectedAt.Equal(want.Time) {
		t.Errorf("detected at %v, want the sweep time %v", got[0].DetectedAt, want)
	}

	// Later passes, and a reader, do not raise it again.
	if n, _ := app.WatchWard(ctx); n != 0 {
		t.Errorf("second pass raised %d more", n)
	}
	if _, _, err := store.Snapshot(ctx, func() time.Time { return wall }); err != nil {
		t.Fatal(err)
	}
	if len(lagAlerts()) != 1 {
		t.Error("reading the ward must not duplicate the alert")
	}
}
