package speech

import (
	"testing"
	"time"

	"pehli-saans/backend/internal/ward"
)

func TestClassifierDecisions(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	cases := []struct{ text, intent, code string }{
		{"behen ji thoda paani do", "other", ""},
		{"bed sheet badal do", "other", ""},
		// Leading "BID <n>" is a recognised spelling of bed; the fused BP
		// value stays unresolved, so the nurse is asked for bed 1's BP.
		{"BID 1 BP 14092", "clarify", "UNRESOLVED_MEASUREMENT"},
		{"BID twice daily", "other", ""},
		{"किसकी धड़कन बागी है।", "due", ""},
		{"give me the handover", "handover", ""},
		{"हैंडओवर सुनाओ", "handover", ""},
		{"agar dhadkan 140 ho toh kya karein", "other", ""},
		{"अगर बीपी 150 हो जाए तो", "other", ""},
		{"kya 140 normal hai", "other", ""},
	}
	for _, c := range cases {
		got := Interpret(c.text, now)
		if got.Intent != c.intent || got.Code != c.code {
			t.Errorf("%q: %s/%s (classifier %+v), want %s/%s", c.text, got.Intent, got.Code, got.Classifier, c.intent, c.code)
		}
	}
}
