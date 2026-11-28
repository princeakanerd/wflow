package httpapi_test

import (
	"strings"
	"testing"
)

func TestLanguageMatrixAndAutoDetection(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	rows := parsed[[]map[string]any](t, a.get(t, "/languages"))
	if len(rows) != 15 {
		t.Fatalf("want 15 languages, got %d", len(rows))
	}
	byLocale := map[string]map[string]any{}
	for _, r := range rows {
		byLocale[r["locale"].(string)] = r
	}
	for locale, row := range byLocale {
		ex, _ := row["examples"].(map[string]any)
		if row["interpretation"] != true || len(ex) != 7 {
			t.Errorf("%s: interpretation %v, %d examples", locale, row["interpretation"], len(ex))
		}
	}
	if byLocale["hi-IN"]["spokenValidated"] != true || byLocale["ta-IN"]["spokenValidated"] != false {
		t.Fatalf("spoken validation follows the release gate: %v %v", byLocale["hi-IN"]["spokenValidated"], byLocale["ta-IN"]["spokenValidated"])
	}
	if byLocale["hi-IN"]["interpretation"] != true || byLocale["te-IN"]["grammar"] != "front-end" ||
		byLocale["te-IN"]["numberWords"] != "cldr" || byLocale["as-IN"]["numberWords"] != "digits-only" ||
		byLocale["ur-IN"]["rtl"] != true || byLocale["ta-IN"]["catalogueReviewed"] != false ||
		byLocale["ne-IN"]["numberWords"] != "cldr" || byLocale["sd-IN"]["numberWords"] != "digits-only" ||
		byLocale["sd-IN"]["rtl"] != true || byLocale["ne-IN"]["spokenValidated"] != false {
		t.Fatalf("matrix: %v", byLocale)
	}

	// Auto-detected English text is interpreted in English.
	en := a.post(t, "/voice/interpret", map[string]any{"sessionId": "auto-1", "transcript": "Bed 1 FHR 140", "language": "auto"})
	en.require(t, 200)
	body := en.object(t)
	det, _ := body["languageDetection"].(map[string]any)
	if body["language"] != "en-IN" || det["method"] != "model" || asProposal(t, en).Entries[0].Bed != 1 {
		t.Fatalf("auto english: %s", en.body)
	}
	// Tamil is detected from its script and interpreted in Tamil, not
	// silently ignored as Hindi chatter [BFR-LNG-15].
	ta := a.post(t, "/voice/interpret", map[string]any{"sessionId": "auto-2", "transcript": "பெட் மூன்று, இதயத்துடிப்பு நூற்று நாற்பது", "language": "auto"})
	ta.require(t, 200)
	if b := ta.object(t); b["language"] != "ta-IN" || asProposal(t, ta).Entries[0].Readings[0].Value != float64(140) {
		t.Fatalf("auto Tamil: %s", ta.body)
	}
	// Spoken in a language that has not passed the audio gate: every value
	// is flagged for verification and the read-back says so.
	spoken := a.post(t, "/voice/interpret", map[string]any{"sessionId": "spoken-ta", "transcript": "பெட் இரண்டு, இதயத்துடிப்பு நூற்று முப்பது",
		"language": "ta-IN", "kind": "speech"})
	spoken.require(t, 200)
	if !strings.Contains(string(spoken.body), "UNVALIDATED_LANGUAGE") || !strings.Contains(string(spoken.body), "verify every value") {
		t.Fatalf("ungated speech must be verified: %s", spoken.body)
	}
	// Typed commands work in every language, each with its own examples.
	for _, row := range rows {
		locale := row["locale"].(string)
		text := row["examples"].(map[string]any)["record"].(string)
		res := a.post(t, "/voice/interpret", map[string]any{"sessionId": "typed-" + locale, "transcript": text, "language": locale})
		if res.status != 201 && res.status != 200 || !strings.Contains(string(res.body), `"proposal"`) {
			t.Errorf("%s typed %q: %d %s", locale, text, res.status, res.body)
		}
	}

	// Handover speech and read-backs are available in every catalogue language.
	speech := a.get(t, "/handover/speech?language=te-IN&bed=2")
	speech.require(t, 200)
	if !strings.Contains(string(speech.body), "బెడ్ 2") {
		t.Fatalf("telugu handover: %s", speech.body)
	}
	p := a.post(t, "/voice/interpret", map[string]any{"sessionId": "rb", "transcript": "Bed 2 FHR 150"})
	readback, _ := p.object(t)["readback"].(map[string]any)
	if len(readback) != 15 || !strings.Contains(string(p.body), "ਬੈੱਡ 2") || !strings.Contains(string(p.body), "بيڊ 2") {
		t.Fatalf("read-backs in every language: %d", len(readback))
	}
}
