package evaluation

import (
	"testing"

	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// TestTypedCommandsInEveryLanguage scores every language's scripted cases
// as typed text: the front-end and grammar alone, with no recogniser. The
// release gate (docs/SPEECH_EVAL_LANGUAGES.md) measures audio through
// whisper.cpp; this measures the part that typed input depends on. Typed
// interpretation is allowed for every language with a front-end, so it must
// be exact on every case and never critical [BFR-LNG-15].
func TestTypedCommandsInEveryLanguage(t *testing.T) {
	locales := LanguageLocales()
	if len(locales) < 11 {
		t.Fatalf("scripted cases for %d languages, want every front-end", len(locales))
	}
	for _, locale := range locales {
		exact, total := 0, 0
		for _, c := range LanguageCases(locale) {
			total++
			got := speech.InterpretLocale(c.Text, locale, ward.Instant{}, speech.Options{})
			outcome, detail := Score(c, got)
			if Critical(outcome) {
				t.Errorf("%s %s: CRITICAL %s: %q -> %s", locale, c.ID, outcome, c.Text, detail)
			}
			if outcome == Exact {
				exact++
			} else {
				t.Errorf("%s %s: %s: %q -> %s", locale, c.ID, outcome, c.Text, detail)
			}
		}
		t.Logf("%s: %d/%d typed cases exact", locale, exact, total)
	}
}
