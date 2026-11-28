package evaluation

import (
	"testing"
	"time"

	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func TestScoreOutcomes(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	c := Case{ID: "x", Intent: "record", Entries: []Expect{{4, "fhr", 104.0}}}
	high := 0.95
	cases := map[string]string{
		"Bed 4 FHR 104":           Exact,
		"Bed 4 FHR 108":           WrongValue,
		"Bed 3 FHR 104":           WrongBed,
		"dhadkan 104":             Clarified,
		"dard ho raha hai":        Missed,
		"kiski dhadkan baaki hai": WrongIntent,
	}
	for heard, want := range cases {
		got, _ := Score(c, speech.InterpretWith(heard, now, speech.Options{Speech: true, Confidence: &high}))
		if got != want {
			t.Errorf("%q: %s, want %s", heard, got, want)
		}
	}
	// "one forty" heard for 104 is wrong, but the read-back names 104.
	hinted, _ := Score(c, speech.InterpretWith("बेड चार, धड़कन एक सौ चालीस", now, speech.Options{Speech: true, Confidence: &high}))
	if hinted != CaughtHint || !Critical(hinted) {
		t.Fatalf("expected a hinted wrong value, got %s", hinted)
	}
	chatter := Case{ID: "c", Intent: "other"}
	if got, _ := Score(chatter, speech.Interpret("Bed 2 FHR 140", now)); got != Fabricated {
		t.Fatalf("a write from chatter must be fabricated, got %s", got)
	}
	multi := Case{ID: "m", Intent: "record", Entries: []Expect{{3, "fhr", 142.0}, {3, "pulse", 88.0}}}
	if got, _ := Score(multi, speech.Interpret("Bed 3 FHR 142", now)); got != Incomplete {
		t.Fatalf("missing field: %s", got)
	}
}

func TestEveryScriptedCaseIsExactWhenHeardPerfectly(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	for _, c := range Cases() {
		got, detail := Score(c, speech.Interpret(c.Text, now))
		if got != Exact {
			t.Errorf("%s %q: %s %s", c.ID, c.Text, got, detail)
		}
	}
}

func TestPercentile(t *testing.T) {
	v := []float64{5, 1, 3, 2, 4}
	if Percentile(v, 50) != 3 || Percentile(v, 95) != 5 || Percentile(nil, 50) != 0 {
		t.Fatal("percentile")
	}
}

// TestLanguageCasesAreExactWhenHeardPerfectly checks each language's script
// against its own front-end: a perfect recogniser must score every case
// exact, or the script and grammar disagree before any audio is involved.
func TestLanguageCasesAreExactWhenHeardPerfectly(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	for _, locale := range []string{"mr-IN", "bn-IN", "ta-IN"} {
		cases := LanguageCases(locale)
		if len(cases) < 25 {
			t.Fatalf("%s: only %d cases", locale, len(cases))
		}
		for _, c := range cases {
			got, detail := Score(c, speech.InterpretLocale(c.Text, locale, now, speech.Options{}))
			if got != Exact {
				t.Errorf("%s %s %q: %s %s", locale, c.ID, c.Text, got, detail)
			}
		}
	}
}
