package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/messaging"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

// fakeTwilioMessages is Twilio's Messages API: it records each message posted.
type fakeTwilioMessages struct {
	mu   sync.Mutex
	sent []url.Values
}

func (f *fakeTwilioMessages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, pass, ok := r.BasicAuth()
	if !ok || user != "AC123" || pass != "twilio-token" || !strings.HasSuffix(r.URL.Path, "/Accounts/AC123/Messages.json") {
		w.WriteHeader(401)
		return
	}
	_ = r.ParseForm()
	f.mu.Lock()
	f.sent = append(f.sent, r.PostForm)
	n := len(f.sent)
	f.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]string{"sid": fmt.Sprintf("SM%d", n)})
}

func (f *fakeTwilioMessages) last(t *testing.T) url.Values {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sent) == 0 {
		t.Fatal("nothing sent through Twilio")
	}
	return f.sent[len(f.sent)-1]
}

// TestWhatsAppThroughTwilio covers BFR-FUP-14: the same follow-up and
// assistant over Twilio's WhatsApp sender, with signed webhooks, numbered
// replies for yes and no, and delivery receipts.
func TestWhatsAppThroughTwilio(t *testing.T) {
	const public = "https://ward.example.org"
	twilio := &fakeTwilioMessages{}
	api := httptest.NewServer(twilio)
	defer api.Close()
	model := &fakeModel{readings: map[string]string{
		"She writes now: namaste": `{"reply":"नमस्ते! आप अपने और बच्चे के स्वास्थ्य के बारे में पूछ सकती हैं।","urgent":false,"signs":[],"language":"","english":"hello","reply_english":"Hello! You can ask about your and your baby's health."}`,
	}}
	llm := httptest.NewServer(model)
	defer llm.Close()

	store, err := sqlite.Open(filepath.Join(t.TempDir(), "ward.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	app := service.New(store, sarvam.New(""), nil).WithFollowUps(service.FollowUpConfig{
		Channel:         &messaging.TwilioWhatsApp{API: api.URL, AccountSID: "AC123", AuthToken: "twilio-token", PublicURL: public},
		EmergencyNumber: "108", TwilioToken: "twilio-token", TwilioPublicURL: public})
	server := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{
		Access: []httpapi.Credential{{Token: "nurse-test", Actor: ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}}},
		Log:    func(err error) { t.Errorf("unexpected server error: %v", err) },
	}))
	defer server.Close()
	defer store.Close()
	a := testAPI{server.URL, store}
	a.send(t, "PUT", "/settings", []byte(fmt.Sprintf(`{"llmUrl":%q}`, llm.URL)), nil).require(t, 200)
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "tw", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true, "language": "hi-IN"}).require(t, 201)

	n := 0
	post := func(path string, form url.Values, signed bool) (int, string) {
		t.Helper()
		sig := "bad"
		if signed {
			sig = messaging.SignTwilio("twilio-token", public+path, form)
		}
		res, out := a.raw(t, "POST", path, form.Encode(), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded", "X-Twilio-Signature": sig})
		if signed && res.StatusCode != 200 {
			t.Fatalf("%s: %d %s", path, res.StatusCode, out)
		}
		return res.StatusCode, out
	}
	write := func(text string) string {
		t.Helper()
		n++
		_, out := post("/webhooks/twilio/whatsapp?sync=1", url.Values{"From": {"whatsapp:+919876543210"}, "Body": {text},
			"MessageSid": {fmt.Sprintf("SMin%d", n)}, "NumMedia": {"0"}}, true)
		return out
	}

	if code, _ := post("/webhooks/twilio/whatsapp?sync=1", url.Values{"From": {"whatsapp:+919876543210"}, "Body": {"x"}, "MessageSid": {"SMx"}}, false); code != 401 {
		t.Fatalf("unsigned webhook: %d", code)
	}

	// Between check-ins: the assistant's reply comes back in the webhook's
	// own TwiML (trial numbers refuse API free text), not through the API.
	twiml := write("namaste")
	if !strings.Contains(twiml, "<Message>") || !strings.Contains(twiml, "नमस्ते") {
		t.Fatalf("reply in TwiML: %s", twiml)
	}
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	twilio.mu.Lock()
	apiSends := len(twilio.sent)
	twilio.mu.Unlock()
	if apiSends != 0 {
		t.Fatalf("the reply was also sent through the API (%d)", apiSends)
	}

	// The 24 h check-in: buttons become numbered replies, and "2" is "no".
	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	sent := twilio.last(t)
	if body := sent.Get("Body"); !strings.Contains(body, "1 = हाँ") || !strings.Contains(body, "2 = नहीं") ||
		sent.Get("To") != "whatsapp:+919876543210" || sent.Get("From") != "whatsapp:"+messaging.DefaultTwilioWhatsAppFrom ||
		sent.Get("StatusCallback") != public+"/webhooks/twilio/whatsapp/status" {
		t.Fatalf("numbered question: %v", sent)
	}
	// "2" is "no"; the next question comes back in the reply.
	if next := write("2"); !strings.Contains(next, "1 = हाँ") {
		t.Fatalf("next question in TwiML: %s", next)
	}
	f := parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	if ans := f.CheckIns[0].Answers; len(ans) != 1 || ans[0].Question != "bleeding" || ans[0].Answer != "no" {
		t.Fatalf("numbered reply: %+v", ans)
	}

	// A delivery receipt updates the message.
	post("/webhooks/twilio/whatsapp/status", url.Values{"MessageSid": {"SM1"}, "MessageStatus": {"delivered"}}, true)
	delivered := false
	for _, m := range parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0].Messages {
		delivered = delivered || m.Status == "delivered"
	}
	if !delivered {
		t.Fatal("receipt applied")
	}
}
