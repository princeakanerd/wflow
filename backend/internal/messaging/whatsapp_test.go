package messaging

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pehli-saans/backend/internal/ward"
)

type captured struct {
	path, auth string
	body       map[string]any
}

func fakeGraph(t *testing.T, status int, reply string) (*httptest.Server, *captured) {
	t.Helper()
	c := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.path, c.auth = r.URL.Path, r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &c.body); err != nil {
			t.Errorf("request is not JSON: %s", raw)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return srv, c
}

func outbound(template bool, buttons ...ward.ReplyButton) ward.Outbound {
	return ward.Outbound{FollowUpID: "f1", To: "+919876543210", Locale: "hi-IN", MotherName: "Meena",
		Facility: "District Hospital Sitapur", Message: ward.FollowUpMessage{ID: "m1", Text: "क्या आपको बहुत खून आ रहा है?",
			Template: template, Buttons: buttons}}
}

var yesNo = []ward.ReplyButton{{ID: "c1:bleeding:yes", Title: "हाँ"}, {ID: "c1:bleeding:no", Title: "नहीं"}}

func TestOpeningUsesTheApprovedTemplate(t *testing.T) {
	srv, c := fakeGraph(t, 200, `{"messaging_product":"whatsapp","messages":[{"id":"wamid.ABC"}]}`)
	w := &WhatsApp{API: srv.URL + "/v27.0", PhoneNumberID: "1065", Token: "tok", Template: "postnatal_checkin"}
	id, err := w.Send(context.Background(), outbound(true, yesNo...))
	if err != nil || id != "wamid.ABC" {
		t.Fatalf("%q %v", id, err)
	}
	if c.path != "/v27.0/1065/messages" || c.auth != "Bearer tok" {
		t.Fatalf("request line: %s %s", c.path, c.auth)
	}
	tmpl := c.body["template"].(map[string]any)
	if c.body["type"] != "template" || tmpl["name"] != "postnatal_checkin" || tmpl["language"].(map[string]any)["code"] != "hi" {
		t.Fatalf("template: %v", c.body)
	}
	comps := tmpl["components"].([]any)
	params := comps[0].(map[string]any)["parameters"].([]any)
	if len(comps) != 3 || params[0].(map[string]any)["text"] != "Meena" || params[1].(map[string]any)["text"] != "District Hospital Sitapur" {
		t.Fatalf("components: %v", comps)
	}
	b := comps[2].(map[string]any)
	if b["sub_type"] != "quick_reply" || b["index"] != "1" ||
		b["parameters"].([]any)[0].(map[string]any)["payload"] != "c1:bleeding:no" {
		t.Fatalf("quick reply: %v", b)
	}
}

func TestQuestionsUseReplyButtonsAndOthersText(t *testing.T) {
	srv, c := fakeGraph(t, 200, `{"messages":[{"id":"wamid.Q"}]}`)
	w := &WhatsApp{API: srv.URL, PhoneNumberID: "1065", Token: "tok", Template: "postnatal_checkin"}
	long := []ward.ReplyButton{{ID: "c1:baby:yes", Title: "ਹਾਂ ਜੀ, ਬਿਲਕੁਲ ਇਹੀ ਹੈ ਸਾਡੀ ਹਾਲਤ"}}
	if _, err := w.Send(context.Background(), outbound(false, long...)); err != nil {
		t.Fatal(err)
	}
	in := c.body["interactive"].(map[string]any)
	button := in["action"].(map[string]any)["buttons"].([]any)[0].(map[string]any)["reply"].(map[string]any)
	if c.body["type"] != "interactive" || in["type"] != "button" || len([]rune(button["title"].(string))) != 20 {
		t.Fatalf("interactive: %v", c.body)
	}
	if _, err := w.Send(context.Background(), outbound(false)); err != nil {
		t.Fatal(err)
	}
	if c.body["type"] != "text" || c.body["text"].(map[string]any)["body"] == "" {
		t.Fatalf("text: %v", c.body)
	}
}

func TestSendErrorsHideRecipientAndText(t *testing.T) {
	srv, _ := fakeGraph(t, 400, `{"error":{"message":"Recipient phone number not in allowed list","type":"OAuthException","code":131030}}`)
	w := &WhatsApp{API: srv.URL, PhoneNumberID: "1065", Token: "tok"}
	_, err := w.Send(context.Background(), outbound(false))
	if err == nil || !strings.Contains(err.Error(), "131030") || strings.Contains(err.Error(), "9876543210") ||
		strings.Contains(err.Error(), "खून") {
		t.Fatalf("error: %v", err)
	}
}

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account"}`)
	mac := hmac.New(sha256.New, []byte("app-secret"))
	mac.Write(body)
	good := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !VerifySignature("app-secret", body, good) {
		t.Fatal("valid signature refused")
	}
	for _, bad := range []string{"", "sha256=00", "sha1=" + good[7:], good + "0"} {
		if VerifySignature("app-secret", body, bad) {
			t.Fatalf("accepted %q", bad)
		}
	}
	if VerifySignature("", body, good) {
		t.Fatal("no secret configured must refuse")
	}
}

func TestParseWebhook(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
	  "messages":[
	    {"from":"919876543210","id":"wamid.1","type":"interactive","interactive":{"type":"button_reply","button_reply":{"id":"c1:bleeding:no","title":"नहीं"}}},
	    {"from":"919876543210","id":"wamid.2","type":"button","button":{"payload":"c1:bleeding:yes","text":"हाँ"}},
	    {"from":"919876543210","id":"wamid.3","type":"text","text":{"body":"haan"}},
	    {"from":"919876543210","id":"wamid.4","type":"audio","audio":{"id":"media-1"}},
	    {"from":"16505551234","id":"wamid.5","type":"text","text":{"body":"hi"}}],
	  "statuses":[{"id":"wamid.OUT","status":"read","recipient_id":"919876543210"}]}}]}]}`)
	in, st, err := ParseWebhook(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(in) != 4 || in[0].ButtonID != "c1:bleeding:no" || in[1].ButtonID != "c1:bleeding:yes" ||
		in[2].Text != "haan" || in[3].MediaID != "media-1" || in[3].Unsupported || in[0].From != "+919876543210" {
		t.Fatalf("inbound: %+v", in)
	}
	if len(st) != 1 || st[0].ProviderID != "wamid.OUT" || st[0].Status != "read" {
		t.Fatalf("statuses: %+v", st)
	}
	if _, _, err := ParseWebhook([]byte(`{"object":"page"}`)); err == nil {
		t.Fatal("non-WhatsApp webhook accepted")
	}
}

func TestSimulator(t *testing.T) {
	id, err := Simulator{}.Send(context.Background(), outbound(true, yesNo...))
	if err != nil || id != "sim.m1" {
		t.Fatalf("%q %v", id, err)
	}
}

func TestVoiceNotesAreParsedAndDownloaded(t *testing.T) {
	body := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"messages":[` +
		`{"from":"919876543210","id":"wamid.v1","type":"audio","audio":{"id":"MEDIA123","mime_type":"audio/ogg; codecs=opus","voice":true}},` +
		`{"from":"919876543210","id":"wamid.i1","type":"image","image":{"id":"IMG1"}}]}}]}]}`
	in, _, err := ParseWebhook([]byte(body))
	if err != nil || len(in) != 2 || in[0].MediaID != "MEDIA123" || in[0].Unsupported || !in[1].Unsupported {
		t.Fatalf("parse: %+v %v", in, err)
	}

	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/v27.0/MEDIA123":
			fmt.Fprintf(w, `{"url":"%s/blob/MEDIA123","mime_type":"audio/ogg; codecs=opus","file_size":5}`, srv.URL)
		case "/blob/MEDIA123":
			w.Write([]byte("OggS!"))
		case "/v27.0/BIG":
			fmt.Fprintf(w, `{"url":"%s/blob/BIG","file_size":%d}`, srv.URL, MaxMedia+1)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	wa := &WhatsApp{API: srv.URL + "/v27.0", Token: "tok", Client: srv.Client()}
	data, mime, err := wa.DownloadMedia(t.Context(), "MEDIA123")
	if err != nil || string(data) != "OggS!" || mime != "audio/ogg; codecs=opus" {
		t.Fatalf("download: %q %q %v", data, mime, err)
	}
	if _, _, err := wa.DownloadMedia(t.Context(), "BIG"); err == nil {
		t.Fatal("an oversized voice note must be refused")
	}
	if _, _, err := wa.DownloadMedia(t.Context(), "../etc"); err == nil {
		t.Fatal("an invalid media id must be refused")
	}
	if _, _, err := (&WhatsApp{API: srv.URL + "/v27.0", Token: "wrong", Client: srv.Client()}).DownloadMedia(t.Context(), "MEDIA123"); err == nil {
		t.Fatal("a refused token must fail")
	}
}

func TestASHAAlertsUseTheirOwnTemplates(t *testing.T) {
	srv, c := fakeGraph(t, 200, `{"messaging_product":"whatsapp","messages":[{"id":"wamid.A"}]}`)
	w := &WhatsApp{API: srv.URL, PhoneNumberID: "1065", Token: "tok", Template: "postnatal_checkin",
		ASHAUrgentTemplate: "asha_urgent_visit", ASHARoutineTemplate: "asha_home_visit"}
	o := ward.Outbound{FollowUpID: "f1", Recipient: "asha", To: "+919123456789", Locale: "ta-IN", MotherName: "Meena",
		Message: ward.FollowUpMessage{ID: "m2", Kind: "asha_urgent", Template: true, Text: "…",
			Params:  []string{"Kamla", "Meena", "அதிக இரத்தப்போக்கு", "+919876543210", "District Hospital Sitapur"},
			Buttons: []ward.ReplyButton{{ID: "task:t1:going", Title: "நான் செல்கிறேன்"}}}}
	if _, err := w.Send(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	tmpl := c.body["template"].(map[string]any)
	if c.body["to"] != "+919123456789" || tmpl["name"] != "asha_urgent_visit" || tmpl["language"].(map[string]any)["code"] != "ta" {
		t.Fatalf("urgent: %v", c.body)
	}
	comps := tmpl["components"].([]any)
	params := comps[0].(map[string]any)["parameters"].([]any)
	if len(params) != 5 || params[2].(map[string]any)["text"] != "அதிக இரத்தப்போக்கு" ||
		comps[1].(map[string]any)["parameters"].([]any)[0].(map[string]any)["payload"] != "task:t1:going" {
		t.Fatalf("urgent components: %v", comps)
	}
	o.Message.Kind, o.Message.Params = "asha_routine", []string{"Kamla", "Meena", "+919876543210", "District Hospital Sitapur"}
	if _, err := w.Send(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if tmpl := c.body["template"].(map[string]any); tmpl["name"] != "asha_home_visit" {
		t.Fatalf("routine: %v", c.body)
	}
	// Without an approved template (sandbox), it falls back to buttons.
	w.ASHARoutineTemplate = ""
	if _, err := w.Send(context.Background(), o); err != nil || c.body["type"] != "interactive" {
		t.Fatalf("fallback: %v %v", c.body["type"], err)
	}
}
