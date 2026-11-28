package service

import (
	"testing"

	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// TestEveryLanguageHasWorkingExamples guarantees that the example commands
// the app shows for each language are interpreted as intended, typed and
// spoken [BFR-LNG-15, BFR-LNG-16].
func TestEveryLanguageHasWorkingExamples(t *testing.T) {
	want := map[string]string{"record": "record", "bp": "record", "contractions": "record", "due": "due",
		"query": "query", "confirm": "confirm", "cancel": "cancel"}
	for _, locale := range i18n.Locales() {
		if !speech.TextLocale(locale) {
			t.Errorf("%s: commands are not interpreted", locale)
			continue
		}
		ex := examples(locale)
		if len(ex) != len(want) {
			t.Errorf("%s: %d examples, want %d: %v", locale, len(ex), len(want), ex)
		}
		for kind, text := range ex {
			got := speech.InterpretLocale(text, locale, ward.Instant{}, speech.Options{})
			if got.Intent != want[kind] {
				t.Errorf("%s %s: %q -> %s, want %s", locale, kind, text, got.Intent, want[kind])
			}
		}
	}
}

// TestSpokenCommandsInUngatedLanguagesNeedVerification: speech in a
// language that has not passed the release gate carries the
// UNVALIDATED_LANGUAGE ambiguity, so every value is verified.
func TestSpokenCommandsInUngatedLanguagesNeedVerification(t *testing.T) {
	text := examples("ta-IN")["record"]
	spoken := speech.InterpretLocale(text, "ta-IN", ward.Instant{}, speech.Options{Speech: true, Unvalidated: true})
	typed := speech.InterpretLocale(text, "ta-IN", ward.Instant{}, speech.Options{})
	has := func(c speech.Command) bool {
		for _, a := range c.Ambiguities {
			if a.Code == "UNVALIDATED_LANGUAGE" {
				return true
			}
		}
		return false
	}
	if spoken.Intent != "record" || !has(spoken) {
		t.Fatalf("spoken Tamil must be verified: %+v", spoken)
	}
	if has(typed) {
		t.Fatal("typed text needs no recogniser verification")
	}
	if speech.SupportedLocale("ta-IN") {
		t.Fatal("Tamil has not passed the audio release gate")
	}
}
