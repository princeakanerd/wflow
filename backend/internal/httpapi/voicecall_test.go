package httpapi_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/messaging"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

const twilioToken = "twilio-auth-token"
const publicURL = "https://ward.example"

// toneVoice synthesizes a fixed WAV header, so prompts the server speaks
// itself can be fetched.
type toneVoice struct{}

func (toneVoice) Status() speech.Status { return speech.Status{Available: true, Provider: "test"} }
func (toneVoice) Transcribe(context.Context, []byte, string, string) (speech.Transcription, error) {
	return speech.Transcription{}, nil
}
func (toneVoice) Synthesize(_ context.Context, text, locale string) ([]byte, error) {
	return []byte("RIFF" + locale + ":" + text), nil
}

type fakeTwilio struct {
	mu    sync.Mutex
	calls []url.Values
}

func newVoiceAPI(t *testing.T) (testAPI, *service.Service, *fakeTwilio) {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "ward.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeTwilio{}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(raw))
		fake.mu.Lock()
		fake.calls = append(fake.calls, form)
		n := len(fake.calls)
		fake.mu.Unlock()
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"sid":"CA`+strings.Repeat("0", 30)+string(rune('0'+n))+`"}`)
	}))
	twilio := &messaging.Twilio{API: api.URL, AccountSID: "AC1", AuthToken: twilioToken, From: "+918000000000", PublicURL: publicURL}
	app := service.New(store, toneVoice{}, nil).WithFollowUps(service.FollowUpConfig{
		Channel: &recorder{}, Voice: twilio, EmergencyNumber: "108", WebhookSecret: webhookSecret, VerifyToken: "v"})
	server := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{
		Access: []httpapi.Credential{{Token: "nurse-test", Actor: ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}}},
		Log:    func(err error) { t.Errorf("unexpected server error: %v", err) },
	}))
	t.Cleanup(func() {
		server.Close()
		api.Close()
		store.Close()
	})
	return testAPI{server.URL, store}, app, fake
}

// twilioPost sends a webhook the way Twilio does: a form body, signed over
// the public URL.
func (a testAPI) twilioPost(t *testing.T, pathAndQuery string, form url.Values, signature string) (int, string) {
	t.Helper()
	if signature == "" {
		signature = messaging.SignTwilio(twilioToken, publicURL+pathAndQuery, form)
	}
	res, body := a.raw(t, "POST", pathAndQuery, form.Encode(), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded", "X-Twilio-Signature": signature})
	return res.StatusCode, body
}

var gatherAction = regexp.MustCompile(`action="https://ward\.example([^"]+)"`)

func nextAction(t *testing.T, twiml string) string {
	t.Helper()
	m := gatherAction.FindStringSubmatch(twiml)
	if m == nil {
		t.Fatalf("no gather in %s", twiml)
	}
	return strings.ReplaceAll(m[1], "&amp;", "&")
}

// TestVoiceCallFollowUp covers BFR-FUP-09 end to end against Twilio's
// documented contract: the outbox places a call, the answer webhook speaks
// the greeting and first question, key presses answer, the advice and the
// next questions are spoken on the same call (no second call), a spoken
// "no" is asked again, silence is asked again once, a redelivered webhook
// does not answer twice, and only signed requests are accepted.
func TestVoiceCallFollowUp(t *testing.T) {
	a, app, fake := newVoiceAPI(t)
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "call", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true,
		"language": "hi-IN", "contact": "carrier-pigeon"}).require(t, 422)
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true,
		"language": "hi-IN", "contact": "call"}).require(t, 201)

	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 || fake.calls[0].Get("To") != "+919876543210" {
		t.Fatalf("the check-in places one call: %v", fake.calls)
	}
	answerURL, _ := url.Parse(fake.calls[0].Get("Url"))
	answerPath := answerURL.RequestURI()
	call := url.Values{"CallSid": {"CA-test-1"}, "AccountSid": {"AC1"}, "CallStatus": {"in-progress"}}

	// Unsigned and wrongly signed webhooks are refused.
	if code, _ := a.twilioPost(t, answerPath, call, "bad"); code != 401 {
		t.Fatalf("bad signature: %d", code)
	}
	// The call first names its language; 1 continues in it.
	code, twiml := a.twilioPost(t, answerPath, call, "")
	if code != 200 || !strings.Contains(twiml, "यह कॉल हिन्दी में है") || strings.Contains(twiml, "खून") {
		t.Fatalf("language question first: %d %s", code, twiml)
	}
	code, twiml = a.twilioPost(t, nextAction(t, twiml), url.Values{"CallSid": {"CA-test-1"}, "Digits": {"1"}}, "")
	if code != 200 || !strings.Contains(twiml, "नमस्ते") || !strings.Contains(twiml, "क्या आपको बहुत खून आ रहा है?") ||
		!strings.Contains(twiml, "हाँ के लिए 1 दबाएँ") || !strings.Contains(twiml, `voice="Google.hi-IN-Standard-A"`) {
		t.Fatalf("answer: %d %s", code, twiml)
	}

	press := func(action string, form url.Values) string {
		t.Helper()
		code, body := a.twilioPost(t, action, form, "")
		if code != 200 {
			t.Fatalf("gather %s: %d %s", action, code, body)
		}
		return body
	}
	with := func(kv ...string) url.Values {
		f := url.Values{"CallSid": {"CA-test-1"}}
		for i := 0; i < len(kv); i += 2 {
			f.Set(kv[i], kv[i+1])
		}
		return f
	}
	action := nextAction(t, twiml)
	twiml = press(action, with("Digits", "2")) // bleeding: no
	if !strings.Contains(twiml, "क्या आपको बुखार") {
		t.Fatalf("next question on the same call: %s", twiml)
	}
	// A redelivered webhook for the answered question changes nothing and
	// asks the current question again.
	if again := press(action, with("Digits", "1")); !strings.Contains(again, "क्या आपको बुखार") || strings.Contains(again, "108") {
		t.Fatalf("redelivery: %s", again)
	}
	action = nextAction(t, twiml)
	// Silence: asked again once, then the call ends politely.
	twiml = press(action, with())
	if !strings.Contains(twiml, "क्या आपको बुखार") || !strings.Contains(nextAction(t, twiml), "n=1") {
		t.Fatalf("silence re-asks: %s", twiml)
	}
	if bye := press(nextAction(t, twiml), with()); !strings.Contains(bye, "बाद में फिर कॉल") || !strings.Contains(bye, "<Hangup>") {
		t.Fatalf("second silence ends the call: %s", bye)
	}
	// She picks up the reminder call later; the same question waits.
	twiml = press(action, with("Digits", "1")) // fever etc.: yes
	if !strings.Contains(twiml, "108") || !strings.Contains(twiml, "दूध") {
		t.Fatalf("danger advice then the next question: %s", twiml)
	}
	// A spoken "no" is asked again; a spoken "yes" counts.
	action = nextAction(t, twiml)
	if twiml = press(action, with("SpeechResult", "नहीं")); !strings.Contains(twiml, "माफ़ कीजिए") {
		t.Fatalf("spoken no is re-asked: %s", twiml)
	}
	// A second unclear answer is recorded as unclear and the call moves on.
	twiml = press(nextAction(t, twiml), with("SpeechResult", "हाँ नहीं"))
	if !strings.Contains(twiml, "क्या आपके बच्चे को बुखार") {
		t.Fatalf("after two unclear answers: %s", twiml)
	}
	if twiml = press(nextAction(t, twiml), with("Digits", "2")); !strings.Contains(twiml, "<Hangup>") || strings.Contains(twiml, "<Gather") {
		t.Fatalf("the last answer ends the call: %s", twiml)
	}

	// Everything was said on this one call: the outbox places no other.
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("in-call messages must not place new calls: %d", len(fake.calls))
	}
	list := parsed[followUpList](t, a.get(t, "/followups"))
	f := list.FollowUps[0]
	if f.Channel != "voice" || f.CheckIns[0].Status != "completed" || f.CheckIns[0].Outcome != "danger" ||
		len(list.Tasks) != 1 || list.Tasks[0].Priority != "urgent" {
		t.Fatalf("after the call: %+v tasks %+v", f.CheckIns[0], list.Tasks)
	}
	// The final status marks the call delivered.
	if code, _ := a.twilioPost(t, "/webhooks/voice/status", url.Values{"CallSid": {"CA" + strings.Repeat("0", 30) + "1"}, "CallStatus": {"completed"}}, ""); code != 204 {
		t.Fatalf("status: %d", code)
	}
	f = parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	if f.Messages[0].Status != "delivered" {
		t.Fatalf("opening after the call: %s", f.Messages[0].Status)
	}
}

// TestVoiceCallInALanguageTwilioCannotSpeak: Urdu prompts are synthesized
// by the server and played from a short-lived URL.
func TestVoiceCallInALanguageTwilioCannotSpeak(t *testing.T) {
	a, app, fake := newVoiceAPI(t)
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "ur", "transcript": "Bed 1 baby hua, 10:52, ladka, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true,
		"language": "ur-IN", "contact": "call"}).require(t, 201)
	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(fake.calls[0].Get("Url"))
	_, twiml := a.twilioPost(t, u.RequestURI(), url.Values{"CallSid": {"CA-ur"}}, "")
	code, twiml := a.twilioPost(t, nextAction(t, twiml), url.Values{"CallSid": {"CA-ur"}, "Digits": {"1"}}, "")
	plays := regexp.MustCompile(`<Play>https://ward\.example(/webhooks/voice/audio/[0-9a-f]+)</Play>`).FindAllStringSubmatch(twiml, -1)
	if code != 200 || len(plays) < 2 || strings.Contains(twiml, "<Say") || strings.Contains(twiml, `input="dtmf speech"`) {
		t.Fatalf("Urdu is played, keys only: %d %s", code, twiml)
	}
	res, audio := a.raw(t, "GET", plays[0][1], "", nil)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "audio/wav" || !strings.HasPrefix(audio, "RIFFur-IN:") ||
		!strings.Contains(audio, "کیا آپ کو") {
		t.Fatalf("audio: %d %s %q", res.StatusCode, res.Header.Get("Content-Type"), audio)
	}
	if res, _ := a.raw(t, "GET", "/webhooks/voice/audio/0123456789abcdef0123456789abcdef", "", nil); res.StatusCode != 404 {
		t.Fatalf("unknown prompt: %d", res.StatusCode)
	}
}

// TestCallsNeedAConfiguredChannel: without a voice channel, enrolling for
// calls is refused rather than silently sent as text.
func TestCallsNeedAConfiguredChannel(t *testing.T) {
	a, _, _ := newCareAPI(t, "")
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "nc", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	if code := a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true,
		"contact": "call"}).errorCode(t); code != "CALLS_UNAVAILABLE" {
		t.Fatalf("got %s", code)
	}
	if res, _ := a.raw(t, "POST", "/webhooks/voice/answer?f=x&m=y", "", nil); res.StatusCode != 404 {
		t.Fatalf("voice webhooks are off: %d", res.StatusCode)
	}
}

// TestUnansweredCallIsRetriedByTheReminder: a call nobody picks up is
// failed; six quiet hours later the reminder places a new call, and twelve
// hours of silence hand her to the ASHA as before.
func TestUnansweredCallIsRetriedByTheReminder(t *testing.T) {
	a, app, fake := newVoiceAPI(t)
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "na", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true,
		"language": "ta-IN", "contact": "call", "asha": map[string]string{"name": "Kamla", "phone": "91234 56789"}}).require(t, 201)
	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	sid := "CA" + strings.Repeat("0", 30) + "1"
	if code, _ := a.twilioPost(t, "/webhooks/voice/status", url.Values{"CallSid": {sid}, "CallStatus": {"no-answer"}}, ""); code != 204 {
		t.Fatal("status")
	}
	f := parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	if f.Messages[0].Status != "failed" || f.CheckIns[0].Status != "in_progress" {
		t.Fatalf("unanswered: %s %s", f.Messages[0].Status, f.CheckIns[0].Status)
	}
	a.post(t, "/demo/advance", map[string]int{"minutes": 6 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 2 {
		t.Fatalf("the reminder calls again: %d calls", len(fake.calls))
	}
	a.post(t, "/demo/advance", map[string]int{"minutes": 6 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	list := parsed[followUpList](t, a.get(t, "/followups"))
	if len(list.Tasks) != 1 || list.Tasks[0].Kind != "unreachable" || list.Tasks[0].Notification != "sent" {
		t.Fatalf("silence hands over to the ASHA, messaged on WhatsApp: %+v", list.Tasks)
	}
	if len(fake.calls) != 2 {
		t.Fatal("the ASHA is messaged, not called")
	}
}

// TestCallerChoosesAnotherLanguage covers BFR-FUP-11: enrolled in Hindi, the
// mother presses 9 and then 6 for Tamil; the question is asked in Tamil
// and later messages stay in Tamil.
func TestCallerChoosesAnotherLanguage(t *testing.T) {
	a, app, fake := newVoiceAPI(t)
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "lang", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true,
		"language": "hi-IN", "contact": "call"}).require(t, 201)
	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(fake.calls[0].Get("Url"))
	call := func(path string, digits string) string {
		t.Helper()
		form := url.Values{"CallSid": {"CA-lang"}}
		if digits != "" {
			form.Set("Digits", digits)
		}
		code, body := a.twilioPost(t, path, form, "")
		if code != 200 {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		return body
	}
	twiml := call(u.RequestURI(), "")
	menu := call(nextAction(t, twiml), "9")
	for _, want := range []string{"हिंदी के लिए 1 दबाएँ", "தமிழுக்கு 6 ஐ அழுத்தவும்", `numDigits="2"`, `finishOnKey="#"`} {
		if !strings.Contains(menu, want) {
			t.Fatalf("menu lacks %q: %s", want, menu)
		}
	}
	twiml = call(nextAction(t, menu), "6")
	if !strings.Contains(twiml, "அதிக இரத்தப்போக்கு") || !strings.Contains(twiml, `language="ta-IN"`) || strings.Contains(twiml, "खून") {
		t.Fatalf("the question in Tamil: %s", twiml)
	}
	twiml = call(nextAction(t, twiml), "2")
	if !strings.Contains(twiml, "காய்ச்சல்") {
		t.Fatalf("the next question stays in Tamil: %s", twiml)
	}
	f := parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	if f.Language != "ta-IN" || !f.LanguageConfirmed {
		t.Fatalf("follow-up language: %s %v", f.Language, f.LanguageConfirmed)
	}
}
