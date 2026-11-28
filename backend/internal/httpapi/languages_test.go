package httpapi_test

import (
	"strings"
	"testing"
)

func TestLanguageMatrixAndAutoDetection(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	rows := parsed[[]map[string]any](t, a.get(t, "/languages"))
	if len(rows) != 13 {
		t.Fatalf("want 13 languages, got %d", len(rows))
	}
	byLocale := map[string]map[string]any{}
	for _, r := range rows {
		byLocale[r["locale"].(string)] = r
	}
	if byLocale["hi-IN"]["interpretation"] != true || byLocale["te-IN"]["grammar"] != "front-end" ||
		byLocale["te-IN"]["numberWords"] != "cldr" || byLocale["as-IN"]["numberWords"] != "digits-only" ||
		byLocale["ur-IN"]["rtl"] != true || byLocale["ta-IN"]["catalogueReviewed"] != false {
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
	// A disabled language is detected but falls back to the default.
	ta := a.post(t, "/voice/interpret", map[string]any{"sessionId": "auto-2", "transcript": "பெட் மூன்று, இதயத்துடிப்பு நூற்று நாற்பது", "language": "auto"})
	ta.require(t, 200)
	if b := ta.object(t); b["language"] != "hi-IN" || !strings.Contains(b["languageDetection"].(map[string]any)["method"].(string), "fallback") {
		t.Fatalf("disabled language must fall back: %s", ta.body)
	}

	// Handover speech and read-backs are available in every catalogue language.
	speech := a.get(t, "/handover/speech?language=te-IN&bed=2")
	speech.require(t, 200)
	if !strings.Contains(string(speech.body), "బెడ్ 2") {
		t.Fatalf("telugu handover: %s", speech.body)
	}
	p := a.post(t, "/voice/interpret", map[string]any{"sessionId": "rb", "transcript": "Bed 2 FHR 150"})
	readback, _ := p.object(t)["readback"].(map[string]any)
	if len(readback) != 13 || !strings.Contains(string(p.body), "ਬੈੱਡ 2") {
		t.Fatalf("read-backs in every language: %d", len(readback))
	}
}
