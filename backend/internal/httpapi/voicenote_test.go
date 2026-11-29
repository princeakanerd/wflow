package httpapi_test

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

// mediaRecorder is a WhatsApp channel that also serves voice notes.
type mediaRecorder struct{ recorder }

func (m *mediaRecorder) DownloadMedia(_ context.Context, id string) ([]byte, string, error) {
	return []byte("OggS" + id), "audio/ogg; codecs=opus", nil
}

// scriptedEar "hears" the text carried in the fake voice note's media ID.
type scriptedEar struct {
	heard map[string]string
	calls *atomic.Int32
}

func (scriptedEar) Status() speech.Status { return speech.Status{Available: true} }
func (s scriptedEar) Transcribe(_ context.Context, audio []byte, mime, locale string) (speech.Transcription, error) {
	s.calls.Add(1)
	return speech.Transcription{Transcript: s.heard[strings.TrimPrefix(string(audio), "OggS")], Language: locale}, nil
}
func (scriptedEar) Synthesize(context.Context, string, string) ([]byte, error) { return nil, nil }

// TestWhatsAppVoiceNotes covers BFR-FUP-06: voice notes are transcribed in
// the mother's language; a spoken "yes" escalates, a spoken "no" is asked
// again with buttons, and a redelivered note is not transcribed twice.
func TestWhatsAppVoiceNotes(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "w.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	calls := &atomic.Int32{}
	ear := scriptedEar{heard: map[string]string{"N1": "हाँ, बहुत खून आ रहा है", "N2": "नहीं"}, calls: calls}
	channel := &mediaRecorder{}
	app := service.New(store, ear, nil).WithFollowUps(service.FollowUpConfig{Channel: channel, WebhookSecret: webhookSecret, VerifyToken: "v"})
	srv := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{Access: []httpapi.Credential{
		{Token: "nurse-test", Actor: ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}}}}))
	defer srv.Close()
	a := testAPI{srv.URL, store}

	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "vn", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true, "language": "hi-IN",
		"asha": map[string]string{"name": "Kamla", "village": "Mahmudabad"}}).require(t, 201)
	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}

	note := func(id, media string) string {
		return `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"messages":[` +
			`{"from":"919876543210","id":"` + id + `","type":"audio","audio":{"id":"` + media + `","mime_type":"audio/ogg; codecs=opus","voice":true}}]}}]}]}`
	}
	send := func(body string) {
		t.Helper()
		if res, text := a.raw(t, "POST", "/webhooks/whatsapp", body, map[string]string{"X-Hub-Signature-256": sign(body)}); res.StatusCode != 200 {
			t.Fatalf("webhook: %d %s", res.StatusCode, text)
		}
	}
	send(note("wamid.v1", "N1"))
	list := parsed[followUpList](t, a.get(t, "/followups"))
	if len(list.Tasks) != 1 || list.Tasks[0].Priority != "urgent" {
		t.Fatalf("a spoken yes to bleeding must escalate: %+v", list.Tasks)
	}
	answers := list.FollowUps[0].CheckIns[0].Answers
	if len(answers) != 1 || answers[0].Answer != "yes" {
		t.Fatalf("answers after yes: %+v", answers)
	}
	var reply string
	for _, m := range list.FollowUps[0].Messages {
		if m.ProviderID == "wamid.v1" {
			reply = m.Text
		}
	}
	if !strings.HasPrefix(reply, "[voice note] हाँ") {
		t.Fatalf("stored reply %q", reply)
	}

	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	send(note("wamid.v2", "N2"))
	list = parsed[followUpList](t, a.get(t, "/followups"))
	if got := list.FollowUps[0].CheckIns[0].Answers; len(got) != 1 {
		t.Fatalf("a spoken no must be asked again with buttons, not accepted: %+v", got)
	}
	before := calls.Load()
	send(note("wamid.v2", "N2")) // redelivered
	if calls.Load() != before {
		t.Fatal("a redelivered voice note was transcribed again")
	}
}
