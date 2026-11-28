package service

import (
	"testing"

	"pehli-saans/backend/internal/i18n"
)

// TestFollowUpRepliesInEveryLanguage: a mother who answers with the words
// the check-in itself offered ("Please answer with Yes or No", in her
// language) is understood, with or without the full stop her keyboard adds,
// and the safe reading wins when she says something else [BFR-FUP-02].
func TestFollowUpRepliesInEveryLanguage(t *testing.T) {
	for _, locale := range i18n.Locales() {
		c := i18n.Get(locale)
		yes, no := c.FollowUpText("yes"), c.FollowUpText("no")
		for text, want := range map[string]string{
			yes: "yes", no: "no", yes + c.End: "yes", no + c.End: "no", " " + yes + " ": "yes",
			"Yes": "yes", "no": "no", "haan": "yes", "nahi": "no",
		} {
			if got := classifyReply(text, locale); got != want {
				t.Errorf("%s: reply %q -> %s, want %s", locale, text, got, want)
			}
		}
		if got := classifyReply(c.FollowUpText("bleeding"), locale); got != "unclear" {
			t.Errorf("%s: echoing the question is %s, want unclear", locale, got)
		}
	}
}
