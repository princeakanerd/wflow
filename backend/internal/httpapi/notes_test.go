package httpapi_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"net/http/httptest"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

// fakeTranslator prefixes the target locale and counts calls.
type fakeTranslator struct{ calls *atomic.Int32 }

func (fakeTranslator) Name() string { return "fake-mt" }
func (f fakeTranslator) Translate(_ context.Context, text, _, to string) (string, error) {
	f.calls.Add(1)
	return "[" + to + "] " + text, nil
}

func TestNotesTranslationAndDictation(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "w.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	calls := &atomic.Int32{}
	voice := countingVoice{transcript: "mother comfortable full stop baby moving well", calls: &atomic.Int32{}}
	app := service.New(store, voice, nil).WithTranslator(fakeTranslator{calls})
	srv := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{Access: []httpapi.Credential{
		{Token: "nurse-test", Actor: ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}}}}))
	defer srv.Close()
	a := testAPI{base: srv.URL, store: store}

	enc := parsed[struct {
		Encounters []struct {
			ID string `json:"id"`
		} `json:"encounters"`
	}](t, a.get(t, "/encounters?status=active")).Encounters[0].ID

	before := len(parsed[ward.EncounterReport](t, a.get(t, "/encounters/"+enc+"/report")).Revisions)
	body := map[string]any{"text": "Mother anxious; counselled on breathing. FHR 140 noted.", "language": "en-IN",
		"kind": "counselling", "translateTo": []string{"ta-IN"}}
	first := a.post(t, "/encounters/"+enc+"/notes", body, "note-1")
	first.require(t, 201)
	again := a.post(t, "/encounters/"+enc+"/notes", body, "note-1")
	if calls.Load() != 1 || string(again.body) != string(first.body) {
		t.Fatalf("a retry must replay without translating again (%d calls)", calls.Load())
	}
	var saved struct {
		Note ward.Note `json:"note"`
	}
	_ = json.Unmarshal(first.body, &saved)
	tr := saved.Note.Translations["ta-IN"]
	if !tr.MachineTranslated || !tr.NumbersPreserved || !strings.HasPrefix(tr.Text, "[ta-IN]") {
		t.Fatalf("translation: %+v", tr)
	}
	a.post(t, "/encounters/"+enc+"/notes", map[string]any{"text": "x", "language": "en-IN", "kind": "gossip"}).require(t, 422)

	list := a.get(t, "/encounters/"+enc+"/notes?language=hi-IN")
	list.require(t, 200)
	if !strings.Contains(string(list.body), "[hi-IN] Mother anxious") {
		t.Fatalf("display translation: %s", list.body)
	}
	// The note is never parsed into an observation, even though it says "FHR 140".
	report := parsed[ward.EncounterReport](t, a.get(t, "/encounters/"+enc+"/report"))
	if len(report.Notes) != 1 || len(report.Revisions) != before {
		t.Fatalf("report notes %d, observations changed", len(report.Notes))
	}
	audit := a.get(t, "/audit?type=note_added")
	if strings.Contains(string(audit.body), "anxious") {
		t.Fatal("audit rows must not contain note text")
	}

	draft := a.send(t, "POST", "/voice/dictate?language=en-IN", fixtureWAV, map[string]string{"Content-Type": "audio/wav"})
	draft.require(t, 200)
	if d := draft.object(t); d["draft"] != "mother comfortable. baby moving well" || d["saved"] != false {
		t.Fatalf("dictation draft: %s", draft.body)
	}
}
