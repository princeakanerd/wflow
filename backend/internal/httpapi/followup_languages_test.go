package httpapi_test

import (
	"strings"
	"testing"

	"pehli-saans/backend/internal/i18n"
)

// TestFollowUpInEveryLanguage runs the postpartum check-in end to end in each
// language: the messages are in the mother's language, and her own words for
// yes and no, typed back on WhatsApp, raise the ASHA task [BFR-FUP-02].
func TestFollowUpInEveryLanguage(t *testing.T) {
	for _, locale := range i18n.Locales() {
		t.Run(locale, func(t *testing.T) {
			c := i18n.Get(locale)
			a, app, channel := newCareAPI(t, "")
			a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
			born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
				map[string]any{"sessionId": "fu", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
			a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true,
				"language": locale, "asha": map[string]string{"name": "Kamla", "village": "Mahmudabad"}}).require(t, 201)
			a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
			if err := app.RunFollowUps(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(channel.sent) != 1 || channel.sent[0].Locale != locale || channel.sent[0].Message.Language != locale {
				t.Fatalf("opening message: %+v", channel.sent)
			}
			reply := func(id, text string) {
				body := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"messages":[` +
					`{"from":"919876543210","id":"` + id + `","type":"text","text":{"body":` + mustString(t, text) + `}}]}}]}]}`
				if res, out := a.raw(t, "POST", "/webhooks/whatsapp", body, map[string]string{"X-Hub-Signature-256": sign(body)}); res.StatusCode != 200 ||
					!strings.Contains(out, `"replies":1`) {
					t.Fatalf("reply %q: %d %s", text, res.StatusCode, out)
				}
			}
			reply("wamid.y", c.FollowUpText("yes")+c.End) // heavy bleeding: yes
			list := parsed[followUpList](t, a.get(t, "/followups"))
			if len(list.Tasks) != 1 || list.Tasks[0].Priority != "urgent" {
				t.Fatalf("a danger sign must raise an urgent ASHA task: %+v", list.Tasks)
			}
			if err := app.RunFollowUps(t.Context()); err != nil {
				t.Fatal(err)
			}
			reply("wamid.n", c.FollowUpText("no"))
			answers := parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0].CheckIns[0].Answers
			if len(answers) != 2 || answers[0].Answer != "yes" || answers[1].Answer != "no" {
				t.Fatalf("answers: %+v", answers)
			}
			for _, m := range parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0].Messages {
				if m.Direction == "out" && m.Language != locale {
					t.Fatalf("message in %s, want %s: %+v", m.Language, locale, m)
				}
			}
		})
	}
}

func mustString(t *testing.T, s string) string {
	t.Helper()
	return string(mustJSON(t, s))
}
