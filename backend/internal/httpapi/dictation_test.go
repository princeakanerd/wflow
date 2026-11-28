package httpapi_test

import (
	"strings"
	"testing"
)

// TestWisprFlowDictationEndToEnd: a sentence a dictation app typed into the
// command box becomes a proposal that is read back as unverified whatever
// confidence the client claims, and the saved reading records where it came
// from [BFR-LNG-17].
func TestWisprFlowDictationEndToEnd(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	cases := []struct{ language, transcript string }{
		{"en-IN", "Bed 3: the FHR is 140 bpm."},
		{"auto", "बेड 3 की धड़कन 140 है।"},
		{"auto", "Bed 3 ki dhadkan 140 hai."},
		{"ur-IN", "بیڈ 3، دھڑکن 140۔"},
		{"ta-IN", "பெட் 3, இதயத்துடிப்பு 140."},
	}
	for i, c := range cases {
		res := a.post(t, "/voice/interpret", map[string]any{"sessionId": "flow-" + string(rune('a'+i)), "transcript": c.transcript,
			"language": c.language, "fallbackLanguage": "hi-IN", "kind": "dictation", "provider": "wispr-flow", "confidence": 0.99})
		res.require(t, 200)
		p := asProposal(t, res)
		if len(p.Entries) != 1 || p.Entries[0].Bed != 3 || p.Entries[0].Readings[0].Value != float64(140) {
			t.Fatalf("%q: %s", c.transcript, res.body)
		}
		body := string(res.body)
		if !strings.Contains(body, "CONFIDENCE_UNKNOWN") || !strings.Contains(body, "CONFUSABLE_NUMBER") {
			t.Fatalf("%q: dictated values must be verified whatever the client claims: %s", c.transcript, body)
		}
		if p.Source.Kind != "dictation" || p.Source.Provider == nil || *p.Source.Provider != "wispr-flow" {
			t.Fatalf("%q: source %+v", c.transcript, p.Source)
		}
		if i == 0 {
			saved := a.confirm(t, p)
			if len(saved.Observations) != 1 || saved.Observations[0].Source.Kind != "dictation" ||
				*saved.Observations[0].Source.Provider != "wispr-flow" {
				t.Fatalf("saved source: %+v", saved.Observations)
			}
		}
	}
	// Confirming by dictation works too: "Yes, that's correct." is a confirm.
	p := asProposal(t, a.post(t, "/voice/interpret", map[string]any{"sessionId": "flow-yes", "transcript": "Bed 2, pulse 96.",
		"language": "en-IN", "kind": "dictation", "provider": "wispr-flow"}))
	a.post(t, "/proposals/"+p.ID+"/arm", map[string]any{"sessionId": p.SessionID, "version": p.Version}).require(t, 200)
	yes := a.post(t, "/voice/interpret", map[string]any{"sessionId": "flow-yes", "proposalId": p.ID, "proposalVersion": p.Version,
		"transcript": "Yes, that’s correct.", "language": "en-IN", "kind": "dictation", "provider": "wispr-flow"})
	yes.require(t, 200)
	if !strings.Contains(string(yes.body), `"observations"`) {
		t.Fatalf("dictated confirmation: %s", yes.body)
	}
	if bad := a.post(t, "/voice/interpret", map[string]any{"sessionId": "flow-bad", "transcript": "Bed 2, pulse 96.",
		"kind": "keyboard"}); bad.status != 422 {
		t.Fatalf("unknown source kinds are refused: %d", bad.status)
	}
}
