package httpapi_test

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// TestWhatsAppAssistantAnswersBetweenCheckIns covers BFR-FUP-13: a mother
// who writes when no check-in is waiting is answered in her language; a
// danger sign she describes alerts her ASHA; she can switch language; and
// without the model she is thanked once, never left unanswered or spammed.
func TestWhatsAppAssistantAnswersBetweenCheckIns(t *testing.T) {
	model := &fakeModel{readings: map[string]string{
		"She writes now: namaste":               `{"reply":"नमस्ते Meena जी। आप अपने और बच्चे के स्वास्थ्य, दूध पिलाने या टीकों के बारे में पूछ सकती हैं।","urgent":false,"signs":[],"language":"","english":"hello","reply_english":"Hello. You can ask about your and your baby's health, feeding or vaccines."}`,
		"She writes now: bachche ko tez bukhar": `{"reply":"बुखार ख़तरे का लक्षण है। अभी अस्पताल आएँ या 108 पर कॉल करें, आपकी आशा को बता दिया गया है।","urgent":true,"signs":["baby"],"language":"","english":"the baby has a high fever","reply_english":"Fever is a danger sign. Come now or call 108; your ASHA has been told."}`,
		"She writes now: Tamil please":          `{"reply":"சரி, இனி தமிழில் பேசுவோம்.","urgent":false,"signs":[],"language":"ta-IN","english":"Tamil please","reply_english":"Sure, we will talk in Tamil now."}`,
		"She writes now: english reply":         `{"reply":"This is in the wrong script","urgent":false,"signs":[],"language":"","english":"x","reply_english":"x"}`,
	}}
	llm := httptest.NewServer(model)
	defer llm.Close()
	a, _, _ := newCareAPI(t, "")
	a.send(t, "PUT", "/settings", []byte(fmt.Sprintf(`{"llmUrl":%q}`, llm.URL)), nil).require(t, 200)
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "chat", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true, "language": "hi-IN",
		"asha": map[string]string{"name": "Kamla", "phone": "+91 91234 56789", "village": "Mahmudabad"}}).require(t, 201)

	n := 0
	write := func(text string) {
		t.Helper()
		n++
		body := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"messages":[` +
			fmt.Sprintf(`{"from":"919876543210","id":"wamid.chat%d","type":"text","text":{"body":%q}}]}}]}]}`, n, text)
		if res, out := a.raw(t, "POST", "/webhooks/whatsapp", body, map[string]string{"X-Hub-Signature-256": sign(body)}); res.StatusCode != 200 {
			t.Fatalf("webhook: %d %s", res.StatusCode, out)
		}
	}
	last := func() (string, string, string) {
		t.Helper()
		f := parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
		m := f.Messages[len(f.Messages)-1]
		return m.Kind, m.Text, f.Language
	}

	// No check-in is due yet: a greeting is answered in Hindi.
	write("namaste")
	if kind, text, _ := last(); kind != "assistant" || !strings.Contains(text, "नमस्ते") {
		t.Fatalf("greeting: %s %q", kind, text)
	}
	tr := string(a.get(t, "/followups/"+parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0].ID+"/translation?language=en-IN").body)
	if !strings.Contains(tr, "the baby") && !strings.Contains(tr, "You can ask about your") {
		t.Fatalf("staff read it in English: %s", tr)
	}

	// A danger sign: told to come in, and an urgent ASHA task naming it.
	write("bachche ko tez bukhar hai")
	list := parsed[followUpList](t, a.get(t, "/followups"))
	if len(list.Tasks) != 1 || list.Tasks[0].Priority != "urgent" || !slices.Equal(list.Tasks[0].DangerSigns, []string{"baby"}) {
		t.Fatalf("urgent task: %+v", list.Tasks)
	}
	asha := false
	for _, m := range list.FollowUps[0].Messages {
		asha = asha || m.Kind == "asha_urgent"
	}
	if !asha {
		t.Fatal("the ASHA is messaged")
	}

	// She asks for Tamil: answered in Tamil, and Tamil from now on.
	write("Tamil please")
	if _, text, lang := last(); lang != "ta-IN" || !strings.Contains(text, "தமிழ") {
		t.Fatalf("language switch: %s %q", lang, text)
	}

	// A reply in the wrong script is never sent: she is thanked instead.
	write("english reply")
	if kind, text, _ := last(); kind != "received" || strings.Contains(text, "wrong script") {
		t.Fatalf("wrong script: %s %q", kind, text)
	}
	// And thanked once, not after every message.
	llm.Close()
	write("ek aur sawal")
	write("aur ek")
	f := parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	received := 0
	for _, m := range f.Messages {
		if m.Kind == "received" {
			received++
		}
	}
	if received != 1 {
		t.Fatalf("thanked %d times", received)
	}
}
