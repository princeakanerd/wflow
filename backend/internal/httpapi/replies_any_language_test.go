package httpapi_test

import (
	"testing"

	"pehli-saans/backend/internal/ward"
)

// TestReadBackAnswersInAnyLanguage reproduces the demo test: "Bed 3, FHR
// 140" with English selected, then "ha". The yes word of any language
// confirms a waiting read-back; a bare "ha" with nothing waiting is not a
// command.
func TestReadBackAnswersInAnyLanguage(t *testing.T) {
	for _, tc := range []struct{ reply, intent string }{
		{"ha", "confirm"}, {"Haan ji.", "confirm"}, {"हाँ", "confirm"}, {"ஆம்", "confirm"}, {"theek hai", "confirm"},
		{"nahin", "cancel"}, {"నహీ", ""}, {"no", "cancel"}, {"ਨਹੀਂ", "cancel"},
	} {
		a := newTestAPI(t, nil, nil)
		p := asProposal(t, a.post(t, "/voice/interpret", map[string]any{"sessionId": "s1", "transcript": "Bed 3, FHR 140",
			"language": "auto", "fallbackLanguage": "en-IN", "kind": "dictation"}))
		ref := ward.ProposalRef{SessionID: p.SessionID, Version: p.Version}
		armed := asProposal(t, a.post(t, "/proposals/"+p.ID+"/arm", ref))
		res := a.post(t, "/voice/interpret", map[string]any{"sessionId": "s1", "transcript": tc.reply, "language": "auto",
			"fallbackLanguage": "en-IN", "kind": "dictation", "proposalId": armed.ID, "proposalVersion": armed.Version})
		got := parsed[struct {
			Intent string `json:"intent"`
		}](t, res).Intent
		if tc.intent != "" && got != tc.intent {
			t.Errorf("%q: intent %q, want %q (%s)", tc.reply, got, tc.intent, res.body)
		}
		if tc.intent == "" && (got == "confirm" || got == "cancel") {
			t.Errorf("%q is not a yes or no word but gave %s", tc.reply, got)
		}
	}
	a := newTestAPI(t, nil, nil)
	got := parsed[struct {
		Intent string `json:"intent"`
	}](t, a.post(t, "/voice/interpret", map[string]any{"sessionId": "s2", "transcript": "ha", "language": "en-IN"})).Intent
	if got == "confirm" {
		t.Fatal("with nothing waiting, a lone ha confirms nothing")
	}
}
