package lang

import (
	"encoding/json"
	"os"
	"testing"
)

// TestEnabledLanguagesPassedTheGate enforces BFR-LNG-05: a language can be
// enabled only when the committed release-gate report records a pass.
func TestEnabledLanguagesPassedTheGate(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/SPEECH_EVAL_LANGUAGES.json")
	if err != nil {
		t.Fatalf("read gate report: %v (run make eval-languages)", err)
	}
	var report struct {
		Summaries []struct {
			Locale string `json:"locale"`
			Passed bool   `json:"passed"`
		} `json:"summaries"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	passed := map[string]bool{}
	for _, s := range report.Summaries {
		passed[s.Locale] = s.Passed
	}
	for _, locale := range Locales() {
		if l := Get(locale); l.Enabled && !passed[locale] {
			t.Errorf("%s is enabled but the gate report does not record a pass", locale)
		}
	}
}
