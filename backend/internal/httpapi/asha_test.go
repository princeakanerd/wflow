package httpapi_test

import (
	"strings"
	"testing"

	"pehli-saans/backend/internal/ward"
)

// TestASHAAlertAndAcknowledgementOverWhatsApp covers BFR-FUP-08 end to end:
// a danger sign reaches the ASHA's phone, and her tap on "I am going" in the
// signed webhook acknowledges the task in the app.
func TestASHAAlertAndAcknowledgementOverWhatsApp(t *testing.T) {
	a, app, channel := newCareAPI(t, "")
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "asha", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true, "language": "hi-IN",
		"asha": map[string]string{"name": "Kamla", "phone": "91234 56789", "language": "bn-IN"}}).require(t, 201)
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43211", "consent": true,
		"asha": map[string]string{"name": "Kamla", "phone": "91234 56789", "language": "xx"}}).require(t, 422)

	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	f := parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	a.post(t, "/followups/"+f.ID+"/replies", map[string]string{"buttonId": f.CheckIns[0].ID + ":bleeding:yes"}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	var alert *ward.Outbound
	for i := range channel.sent {
		if channel.sent[i].Recipient == "asha" {
			alert = &channel.sent[i]
		}
	}
	if alert == nil || alert.To != "+919123456789" || alert.Locale != "bn-IN" || !strings.Contains(alert.Message.Text, "অতিরিক্ত রক্তপাত") {
		t.Fatalf("ASHA alert: %+v", alert)
	}
	task := parsed[followUpList](t, a.get(t, "/followups")).Tasks[0]
	if task.Notification != "sent" || task.Status != "open" {
		t.Fatalf("task before her reply: %+v", task)
	}

	// The mother's number cannot acknowledge the ASHA's task.
	reply := func(from string) string {
		body := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"messages":[` +
			`{"from":"` + from + `","id":"wamid.asha-` + from + `","type":"button","button":{"payload":"` +
			alert.Message.Buttons[0].ID + `","text":"আমি যাচ্ছি"}}]}}]}]}`
		res, text := a.raw(t, "POST", "/webhooks/whatsapp", body, map[string]string{"X-Hub-Signature-256": sign(body)})
		if res.StatusCode != 200 {
			t.Fatalf("webhook: %d %s", res.StatusCode, text)
		}
		return text
	}
	if text := reply("919876543210"); !strings.Contains(text, `"unmatched":1`) {
		t.Fatalf("mother's phone: %s", text)
	}
	if text := reply("919123456789"); !strings.Contains(text, `"asha":1`) {
		t.Fatalf("ASHA's phone: %s", text)
	}
	task = parsed[followUpList](t, a.get(t, "/followups")).Tasks[0]
	if task.Status != "acknowledged" || task.Events[0].ActorID != "asha" {
		t.Fatalf("after her reply: %+v", task)
	}
	audit := string(a.get(t, "/audit").body)
	if strings.Contains(audit, "9123456789") || strings.Contains(audit, "9876543210") {
		t.Fatal("audit rows never hold phone numbers")
	}
}
