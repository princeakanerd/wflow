package messaging

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"pehli-saans/backend/internal/ward"
)

// Twilio's own request-validator test vectors (twilio-python,
// tests/unit/test_request_validator.py).
func TestTwilioSignatureMatchesTwiliosVectors(t *testing.T) {
	uri := "https://mycompany.com/myapp.php?foo=1&bar=2"
	params := url.Values{"CallSid": {"CA1234567890ABCDE"}, "Digits": {"1234"}, "From": {"+14158675309"},
		"To": {"+18005551212"}, "Caller": {"+14158675309"}}
	if got := SignTwilio("12345", uri, params); got != "RSOYDt4T1cUTdK1PDd93/VVr8B8=" {
		t.Fatalf("signature %s", got)
	}
	if !VerifyTwilioSignature("12345", uri, params, "RSOYDt4T1cUTdK1PDd93/VVr8B8=") {
		t.Fatal("valid signature rejected")
	}
	dup := url.Values{"Sid": {"CA123"}, "SidAccount": {"AC123"}, "Digits": {"5678", "1234", "1234"}}
	if got := SignTwilio("12345", uri, dup); got != "IK+Dwps556ElfBT0I3Rgjkr1wJU=" {
		t.Fatalf("repeated values: %s", got)
	}
	for _, bad := range []string{"", "not-base64!", "RSOYDt4T1cUTdK1PDd93/VVr8B9="} {
		if VerifyTwilioSignature("12345", uri, params, bad) {
			t.Errorf("accepted %q", bad)
		}
	}
	params.Set("Digits", "1")
	if VerifyTwilioSignature("12345", uri, params, "RSOYDt4T1cUTdK1PDd93/VVr8B8=") {
		t.Fatal("a changed parameter must break the signature")
	}
	if VerifyTwilioSignature("", uri, params, SignTwilio("", uri, params)) {
		t.Fatal("no token, no trust")
	}
}

func TestPlacingACall(t *testing.T) {
	var form url.Values
	var user, pass, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		user, pass, _ = r.BasicAuth()
		raw, _ := io.ReadAll(r.Body)
		form, _ = url.ParseQuery(string(raw))
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"sid":"CA42","status":"queued"}`))
	}))
	defer srv.Close()
	tw := &Twilio{API: srv.URL, AccountSID: "AC1", AuthToken: "tok", From: "+918000000000", PublicURL: "https://ward.example/"}
	sid, err := tw.Send(context.Background(), ward.Outbound{FollowUpID: "f1", To: "+919876543210",
		Message: ward.FollowUpMessage{ID: "m1", Text: "…"}})
	if err != nil || sid != "CA42" {
		t.Fatalf("%q %v", sid, err)
	}
	if path != "/2010-04-01/Accounts/AC1/Calls.json" || user != "AC1" || pass != "tok" {
		t.Fatalf("request: %s %s", path, user)
	}
	if form.Get("To") != "+919876543210" || form.Get("From") != "+918000000000" ||
		form.Get("Url") != "https://ward.example/webhooks/voice/answer?f=f1&m=m1" ||
		form.Get("StatusCallback") != "https://ward.example/webhooks/voice/status" {
		t.Fatalf("form: %v", form)
	}

	fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":21211,"message":"Invalid 'To' Phone Number: +919876543210"}`))
	}))
	defer fail.Close()
	tw.API = fail.URL
	_, err = tw.Send(context.Background(), ward.Outbound{FollowUpID: "f1", To: "+919876543210", Message: ward.FollowUpMessage{ID: "m1"}})
	if err == nil || !strings.Contains(err.Error(), "21211") || strings.Contains(err.Error(), "9876543210") {
		t.Fatalf("errors carry the code, never the number: %v", err)
	}
}

func TestTwiMLAsksForOneKeyAndHandlesSilence(t *testing.T) {
	out := string(TwiML([]Prompt{
		{Text: "क्या आपको बहुत खून आ रहा है?", Locale: "hi-IN"},
		{Text: "...", Locale: "ur-IN", AudioURL: "https://ward.example/webhooks/voice/audio/abc"},
	}, &Gather{Action: "https://ward.example/webhooks/voice/gather?c=c1&f=f1&n=0&q=bleeding", SpeechLocale: "hi-IN"}))
	var doc struct {
		Gather struct {
			Input     string `xml:"input,attr"`
			NumDigits string `xml:"numDigits,attr"`
			Action    string `xml:"action,attr"`
			Language  string `xml:"language,attr"`
			Say       []struct {
				Voice    string `xml:"voice,attr"`
				Language string `xml:"language,attr"`
				Text     string `xml:",chardata"`
			} `xml:"Say"`
			Play []string `xml:"Play"`
		} `xml:"Gather"`
		Redirect string `xml:"Redirect"`
	}
	if err := xml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	g := doc.Gather
	if !strings.HasPrefix(out, xml.Header) || g.Input != "dtmf speech" || g.NumDigits != "1" || g.Language != "hi-IN" ||
		!strings.HasSuffix(g.Action, "q=bleeding") || doc.Redirect != g.Action {
		t.Fatalf("gather: %+v\n%s", doc, out)
	}
	if len(g.Say) != 1 || g.Say[0].Voice != "Google.hi-IN-Standard-A" || g.Say[0].Text != "क्या आपको बहुत खून आ रहा है?" ||
		len(g.Play) != 1 || g.Play[0] != "https://ward.example/webhooks/voice/audio/abc" {
		t.Fatalf("prompts: %+v", g)
	}
	end := string(TwiML([]Prompt{{Text: "Thank you", Locale: "en-IN"}}, nil))
	if !strings.Contains(end, "<Say voice=\"Google.en-IN-Standard-A\" language=\"en-IN\">Thank you</Say><Hangup></Hangup>") {
		t.Fatalf("closing: %s", end)
	}
	// Text is escaped, never interpreted as TwiML.
	if x := string(TwiML([]Prompt{{Text: "<Dial>+1</Dial>", Locale: "en-IN"}}, nil)); strings.Contains(x, "<Dial>") {
		t.Fatalf("unescaped: %s", x)
	}
}

func TestCallStatusMapping(t *testing.T) {
	for in, want := range map[string]string{"completed": "delivered", "busy": "failed", "no-answer": "failed", "failed": "failed", "canceled": "failed"} {
		if got, ok := CallStatus(in); !ok || got != want {
			t.Errorf("%s → %s", in, got)
		}
	}
	if _, ok := CallStatus("ringing"); ok {
		t.Error("intermediate statuses are ignored")
	}
}
