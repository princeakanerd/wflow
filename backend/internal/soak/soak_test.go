package soak

import (
	"context"
	"testing"
	"time"
)

// TestShortSoak runs the harness for a few seconds with an outage, so the
// checks themselves are exercised on every test run.
func TestShortSoak(t *testing.T) {
	if testing.Short() {
		t.Skip("soak")
	}
	cfg := Config{Duration: 6 * time.Second, Workers: 4, Think: 20 * time.Millisecond, Seed: 3,
		SampleEvery: 500 * time.Millisecond, OutageEvery: 3 * time.Second, OutageFor: time.Second,
		ErrorRate: 0.1, SlowRate: 0.05}
	rep, err := Run(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rep.Checks {
		t.Logf("%-40s %v  %s", c.Name, c.Passed, c.Detail)
	}
	for name, n := range rep.Flows {
		t.Logf("flow %-30s %d", name, n)
	}
	if !rep.Passed() || rep.Confirmed == 0 || rep.Engine["primary"]["calls"] == 0 {
		t.Fatalf("soak failed: confirmed %d, engine %v", rep.Confirmed, rep.Engine)
	}
}
