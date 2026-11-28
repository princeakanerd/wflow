package evaluation

import (
	"testing"

	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// TestDictatedTextInEveryLanguage scores the scripted cases as a dictation
// app such as Wispr Flow writes them: digits, "140/90", "37.5", punctuation
// and capitals, native-script digits, and Hinglish. Every case must be
// exact and none critical, as for typed text [BFR-LNG-17].
func TestDictatedTextInEveryLanguage(t *testing.T) {
	variants := FlowVariants()
	if len(variants) < 25 {
		t.Fatalf("%d written forms, want every language with Latin and native digits", len(variants))
	}
	for _, v := range variants {
		cases := FlowCases(v)
		if len(cases) < 25 {
			t.Fatalf("%s: %d cases", v.Name, len(cases))
		}
		exact := 0
		for _, c := range cases {
			got := speech.InterpretLocale(c.Text, c.Locale, ward.Instant{}, speech.Options{})
			outcome, detail := Score(c, got)
			if Critical(outcome) {
				t.Errorf("%s %s: CRITICAL %s: %q -> %s", v.Name, c.ID, outcome, c.Text, detail)
			} else if outcome != Exact {
				t.Errorf("%s %s: %s: %q -> %s", v.Name, c.ID, outcome, c.Text, detail)
			} else {
				exact++
			}
		}
		t.Logf("%s: %d/%d dictated cases exact", v.Name, exact, len(cases))
	}
}
