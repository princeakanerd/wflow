package evaluation

import (
	"testing"

	"pehli-saans/backend/internal/speech"
)

// TestAutoDetectionKeepsTheNursesLanguage: with language "auto", typed and
// dictated commands are interpreted in the nurse's own language whenever it
// reads them, however close another language in the same script is
// (Hindi, Marathi and Nepali share most words) [BFR-LNG-10, BFR-LNG-17].
func TestAutoDetectionKeepsTheNursesLanguage(t *testing.T) {
	for _, locale := range []string{"hi-IN", "mr-IN", "ne-IN", "bn-IN", "as-IN", "ur-IN", "sd-IN"} {
		var texts []string
		for _, c := range append(LanguageCases(locale), FlowCases(FlowVariant{Name: locale, Locale: locale})...) {
			if c.Intent != "other" {
				texts = append(texts, c.Text)
			}
		}
		if locale == "hi-IN" {
			for _, c := range Cases() {
				if c.Locale == "hi-IN" && c.Intent != "other" {
					texts = append(texts, c.Text)
				}
			}
		}
		if len(texts) < 20 {
			t.Fatalf("%s: %d commands", locale, len(texts))
		}
		for _, text := range texts {
			if got, d := speech.ResolveLanguage(speech.Auto, "", text, locale); got != locale {
				t.Errorf("%s nurse, %q: interpreted as %s (%s %.2f)", locale, text, got, d.Method, d.Confidence)
			}
		}
	}
	// Text the nurse's language cannot read still goes to the language it is in.
	for text, want := range map[string]string{
		"बेड ३, धड्कन १४० छ":              "ne-IN", // Nepali "छ" is not Hindi
		"बेड तीन, बाळाचे ठोके एकशे चाळीस": "mr-IN",
		"بيڊ 3، ڌڙڪڻ 140":                 "sd-IN", // Sindhi letters
		"பெட் 3, இதயத்துடிப்பு 140":       "ta-IN", // another script
	} {
		if got, d := speech.ResolveLanguage(speech.Auto, "", text, "hi-IN"); got != want {
			t.Errorf("hi-IN nurse, %q: %s (%s), want %s", text, got, d.Method, want)
		}
	}
}
