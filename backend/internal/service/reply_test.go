package service

import "testing"

func TestClassifyReplySentences(t *testing.T) {
	for text, want := range map[string]string{
		"हाँ": "yes", "नहीं": "no", "हाँ, बहुत खून आ रहा है": "yes", "नहीं, सब ठीक है": "no",
		"haan bahut khoon": "yes", "no pain": "no", "हाँ नहीं": "unclear", "पता नहीं": "unclear",
		"थोड़ा सा": "unclear", "": "unclear",
	} {
		if got := classifyReply(text, "hi-IN"); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
	for text, want := range map[string]string{"ஆமாம், அதிக இரத்தப்போக்கு": "yes", "இல்லை, எல்லாம் சரி": "no"} {
		if got := classifyReply(text, "ta-IN"); got != want {
			t.Errorf("ta %q: %s, want %s", text, got, want)
		}
	}
	if voiceNoteAnswer("no") != "unclear" || voiceNoteAnswer("yes") != "yes" || voiceNoteAnswer("unclear") != "unclear" {
		t.Fatal("voice notes accept only a spoken yes")
	}
}
