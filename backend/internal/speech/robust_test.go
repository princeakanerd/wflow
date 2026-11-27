package speech

import (
	"reflect"
	"testing"
	"time"

	"pehli-saans/backend/internal/ward"
)

// Every transcript below is real whisper large-v3-turbo output for Hindi
// commands synthesised with Piper's hi_IN-pratham-medium voice (27 Nov 2026).
// The expected result is the safe interpretation, which for a garbled
// number or a missing bed is a clarification, never a guess.
func TestRealRecogniserTranscripts(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	bp := func(s, d float64) map[string]any { return map[string]any{"systolic": s, "diastolic": d} }
	tests := []struct {
		spoken, heard string
		intent, code  string
		bed           int
		field         string
		value         any
	}{
		{"बेड तीन, धड़कन एक सौ चालीस", "बेड, तीन, धड़कन, एकसो चालीस", "record", "", 3, "fhr", 140.0},
		{"बेड तीन, धड़कन एक सौ चालीस", "बेड तीम, धरकन 140.", "clarify", "BED_REQUIRED", 0, "", nil},
		{"बेड चार, धड़कन एक सौ चार", "बेड़ चार, धड़कन 104.", "record", "", 4, "fhr", 104.0},
		{"बेड चार, धड़कन एक सौ चार", "बेड़ चार, धड़कन, एक सौचार.", "record", "", 4, "fhr", 104.0},
		{"बेड चार, धड़कन एक सौ चार", "बेड़ चार, धड़कन, एक साचार.", "clarify", "UNRESOLVED_MEASUREMENT", 4, "", nil},
		{"बेड एक, बीपी एक सौ चालीस बटा नब्बे", "बेड एक, बीपी, एक सौचालीस बटा नब्बे।", "record", "", 1, "bp", bp(140, 90)},
		{"बेड एक, बीपी एक सौ चालीस बटा नब्बे", "बेट एक, बीपी 140 बटा नब्वे", "record", "", 1, "bp", bp(140, 90)},
		{"बेड दो, धड़कन एक सौ बत्तीस", "बेरदो, धरकन 132.", "record", "", 2, "fhr", 132.0},
		{"बेड दो, धड़कन एक सौ बत्तीस", "बेर दो, धड़कन 132।", "record", "", 2, "fhr", 132.0},
		{"बेड तीन, धड़कन एक सौ चालीस", "बेड, धड़कन, 140", "clarify", "BED_REQUIRED", 0, "", nil},
		{"बेड पाँच, नाड़ी नब्बे", "B5, नारी नबे", "clarify", "BED_REQUIRED", 0, "", nil},
		{"बेड छह, तापमान सैंतीस दशमलव पाँच", "बेर चह तापमान 27.5", "clarify", "BED_REQUIRED", 0, "", nil},
		{"किसकी धड़कन बाकी है", "किसकी धड़कन बाकी है।", "due", "", 0, "", nil},
	}
	for _, tc := range tests {
		got := Interpret(tc.heard, now)
		if got.Intent != tc.intent || got.Code != tc.code {
			t.Errorf("heard %q (spoken %q): %s/%s, want %s/%s; normalised %q",
				tc.heard, tc.spoken, got.Intent, got.Code, tc.intent, tc.code, normalizeSpeech(tc.heard))
			continue
		}
		if tc.intent == "record" {
			e := got.Entries[0]
			o := e.Observations[0]
			if e.Bed != tc.bed || o.Field != tc.field || !reflect.DeepEqual(o.Value, tc.value) {
				t.Errorf("heard %q: bed %d %s %v, want bed %d %s %v", tc.heard, e.Bed, o.Field, o.Value, tc.bed, tc.field, tc.value)
			}
		}
		if tc.intent == "clarify" && tc.bed != 0 && got.Bed != tc.bed {
			t.Errorf("heard %q: clarification should name bed %d, got %d", tc.heard, tc.bed, got.Bed)
		}
	}
}

func TestNumbersAreNeverFuzzilyRepaired(t *testing.T) {
	for _, garbled := range []string{"साचार", "तीम", "चह", "सेंटीस", "शाली"} {
		if _, isNumber := wordNumber(garbled); isNumber {
			t.Fatalf("%q must not be a number", garbled)
		}
		if out, repairs := normalizeDetailed(garbled); len(repairs) != 0 && out != garbled {
			t.Fatalf("%q was repaired to %q", garbled, out)
		}
	}
}

func TestKeywordRepairsAreRecorded(t *testing.T) {
	out, repairs := normalizeDetailed("बेरदो, धरकन एकसो चालीस")
	if out != "bed 2 , dhadkan 140" {
		t.Fatalf("normalised %q", out)
	}
	kinds := map[string]bool{}
	for _, r := range repairs {
		kinds[r.Kind] = true
	}
	if !kinds["compound"] || !kinds["keyword"] {
		t.Fatalf("repairs not recorded: %+v", repairs)
	}
}

// सो means "hundred" only after a number; "सो रहा था" (was sleeping) must
// keep its meaning so a narrative cannot become a measurement.
func TestSoIsOnlyHundredAfterANumber(t *testing.T) {
	if out := normalizeSpeech("बेटा सो रहा था"); out != "बेटा सो रहा था" {
		t.Fatalf("got %q", out)
	}
	if out := normalizeSpeech("एक सो चार"); out != "104" {
		t.Fatalf("got %q", out)
	}
}

func TestBetaIsNotBed(t *testing.T) {
	if got := Interpret("बेटा तीन, धड़कन 140", ward.DemoState().Now(time.Now())); got.Intent == "record" {
		t.Fatalf("son was routed as bed: %+v", got)
	}
}

func TestCommaSafetyBetweenNumbers(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	got := Interpret("Bed 3, FHR one forty, three contractions in ten minutes", now)
	if got.Intent != "record" {
		t.Fatalf("got %+v", got)
	}
	obs := got.Entries[0].Observations
	if obs[0].Value != 140.0 || obs[1].Field != "contractions" || obs[1].Value != 3.0 {
		t.Fatalf("comma boundary lost, numbers merged: %+v", obs)
	}
}
