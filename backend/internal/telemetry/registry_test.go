package telemetry

import (
	"strings"
	"sync"
	"testing"
)

func TestCountersAndHistograms(t *testing.T) {
	r := New()
	r.Inc("requests_total", "Requests.", "route", "/ward", "status", "200")
	r.Inc("requests_total", "Requests.", "status", "200", "route", "/ward") // label order must not matter
	r.Observe("latency_seconds", "Latency.", 0.02, "route", "/ward")
	r.Observe("latency_seconds", "Latency.", 3, "route", "/ward")
	if got := r.Value("requests_total", "route", "/ward", "status", "200"); got != 2 {
		t.Fatalf("counter = %v", got)
	}
	var out strings.Builder
	if err := r.Write(&out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		`# TYPE requests_total counter`,
		`requests_total{route="/ward",status="200"} 2`,
		`latency_seconds_bucket{route="/ward",le="0.025"} 1`,
		`latency_seconds_bucket{route="/ward",le="5"} 2`,
		`latency_seconds_bucket{route="/ward",le="+Inf"} 2`,
		`latency_seconds_count{route="/ward"} 2`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
}

func TestEscapingAndNil(t *testing.T) {
	r := New()
	r.Inc("x_total", "X.", "code", "a\"b\\c\nd")
	var out strings.Builder
	_ = r.Write(&out)
	if !strings.Contains(out.String(), `code="a\"b\\c\nd"`) {
		t.Fatalf("label not escaped: %s", out.String())
	}
	var none *Registry
	none.Inc("x_total", "X.")
	none.Observe("y", "Y.", 1)
	if none.Value("x_total") != 0 || none.Write(&out) != nil {
		t.Fatal("nil registry must be a no-op")
	}
}

func TestConcurrentUse(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				r.Inc("c_total", "C.")
				r.Observe("h_seconds", "H.", 0.001)
			}
		}()
	}
	wg.Wait()
	if r.Value("c_total") != 5000 || r.Value("h_seconds") != 5000 {
		t.Fatalf("lost updates: %v %v", r.Value("c_total"), r.Value("h_seconds"))
	}
}
