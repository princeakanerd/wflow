package httpapi_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

type result struct {
	status int
	body   []byte
}

func (r result) object(t *testing.T) map[string]any {
	t.Helper()
	return parsed[map[string]any](t, r)
}

func parsed[T any](t *testing.T, r result) T {
	t.Helper()
	var data T
	if err := json.Unmarshal(r.body, &data); err != nil {
		t.Fatalf("decode %q: %v", r.body, err)
	}
	return data
}

func (r result) require(t *testing.T, status int) {
	t.Helper()
	if r.status != status {
		t.Fatalf("http %d, want %d. Body: %s", r.status, status, r.body)
	}
}

func (r result) errorCode(t *testing.T) string {
	t.Helper()
	return parsed[struct {
		Error fault.Error `json:"error"`
	}](t, r).Error.Code
}

type testAPI struct {
	base  string
	store *sqlite.Store
}

func newTestAPI(t *testing.T, voice speech.Provider, clock func() time.Time) testAPI {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "ward.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if voice == nil {
		voice = sarvam.New("")
	}
	app := service.New(store, voice, clock)
	server := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{
		Origin: "http://localhost:5173",
		Access: []httpapi.Credential{
			{Token: "nurse-test", Actor: ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}},
			{Token: "reviewer-test", Actor: ward.Actor{ID: "reviewer", Initials: "DR", Role: "reviewer"}},
			{Token: "observer-test", Actor: ward.Actor{ID: "observer", Initials: "OB", Role: "observer"}},
		},
		Log: func(err error) { t.Errorf("unexpected server error: %v", err) },
	}))
	t.Cleanup(func() {
		server.Close()
		store.Close()
	})
	return testAPI{server.URL, store}
}

func (a testAPI) send(t *testing.T, method, path string, payload []byte, h map[string]string) result {
	t.Helper()
	if path != "/health" {
		path = "/api/v1" + path
	}
	req, err := http.NewRequestWithContext(t.Context(), method, a.base+path, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer nurse-test")
	req.Header.Set("Content-Type", "application/json")
	for k, v := range h {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return result{res.StatusCode, raw}
}

func (a testAPI) get(t *testing.T, path string) result {
	t.Helper()
	return a.send(t, "GET", path, nil, nil)
}

func (a testAPI) post(t *testing.T, path string, payload any, keys ...string) result {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	key := ward.NewID()
	if len(keys) != 0 {
		key = keys[0]
	}
	return a.send(t, "POST", path, raw, map[string]string{"Idempotency-Key": key})
}

func asProposal(t *testing.T, r result) ward.Proposal {
	t.Helper()
	value := parsed[struct {
		Proposal ward.Proposal `json:"proposal"`
	}](t, r)
	if value.Proposal.ID == "" {
		t.Fatalf("missing proposal: %s", r.body)
	}
	return value.Proposal
}

func (a testAPI) confirm(t *testing.T, p ward.Proposal) ward.RecordResult {
	t.Helper()
	ref := ward.ProposalRef{SessionID: p.SessionID, Version: p.Version}
	a.post(t, "/proposals/"+p.ID+"/arm", ref).require(t, 200)
	saved := a.post(t, "/proposals/"+p.ID+"/confirm", ref)
	saved.require(t, 200)
	return parsed[ward.RecordResult](t, saved)
}

func TestHTTPGuardrailsAndContracts(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	a.get(t, "/health").require(t, 200)
	a.send(t, "GET", "/ward", nil, map[string]string{"Authorization": "Bearer wrong"}).require(t, 401)
	a.send(t, "GET", "/ward", nil, map[string]string{"Authorization": "Bearer observer-test"}).require(t, 200)
	a.send(t, "POST", "/encounters", []byte(`{"bed":5,"name":"Demo"}`),
		map[string]string{"Authorization": "Bearer observer-test"}).require(t, 403)
	a.send(t, "GET", "/ward", nil, map[string]string{"Origin": "http://example.test"}).require(t, 403)
	a.send(t, "OPTIONS", "/ward", nil, map[string]string{"Origin": "http://localhost:5173"}).require(t, 204)
	a.get(t, "/unknown").require(t, 404)
	a.get(t, "/handover?bed=7").require(t, 422)
	a.send(t, "POST", "/encounters", []byte("{"), map[string]string{"Idempotency-Key": "bad-json"}).require(t, 400)
	a.send(t, "POST", "/encounters", bytes.Repeat([]byte("x"), 66_000),
		map[string]string{"Idempotency-Key": "too-big"}).require(t, 413)
	a.post(t, "/encounters", map[string]any{"bed": 5, "name": "Test", "unknown": 1}).require(t, 422)
	a.post(t, "/encounters", ward.AdmitInput{Name: "Blank key", Bed: 5}, "").require(t, 422)
	caps := a.get(t, "/capabilities").object(t)
	if caps["synthetic"] != true || caps["voice"].(map[string]any)["available"] != false {
		t.Fatalf("capabilities: %+v", caps)
	}
	due := parsed[struct {
		Tasks []ward.DueTask `json:"tasks"`
	}](t, a.get(t, "/due")).Tasks
	if len(due) != 3 || due[0].Bed != 2 || due[1].Bed != 4 || due[2].Bed != 1 || *due[0].AgeMinutes != 50 ||
		due[0].OverdueMinutes != 20 {
		t.Fatalf("due: %+v", due)
	}
}

func TestVoiceAlertAndReadbackOverHTTP(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	draft := a.post(t, "/voice/interpret", map[string]any{"sessionId": "voice-1", "transcript": "Bed teen, dhadkan ek sau chaar"})
	draft.require(t, 200)
	if !bytes.Contains(draft.body, []byte("unconfirmed")) || !bytes.Contains(draft.body, []byte("104 प्रति मिनट")) {
		t.Fatalf("draft: %s", draft.body)
	}
	p := asProposal(t, draft)
	confirm := map[string]any{"sessionId": "voice-1", "proposalId": p.ID, "proposalVersion": 1, "transcript": "हाँ"}
	if code := a.post(t, "/voice/interpret", confirm).errorCode(t); code != "READBACK_REQUIRED" {
		t.Fatal(code)
	}
	a.post(t, "/proposals/"+p.ID+"/arm", ward.ProposalRef{SessionID: p.SessionID, Version: p.Version}).require(t, 200)
	saved := a.post(t, "/voice/interpret", confirm, "voice-confirm")
	saved.require(t, 200)
	if replay := a.post(t, "/voice/interpret", confirm, "voice-confirm"); !bytes.Equal(saved.body, replay.body) {
		t.Fatal("retry did not return the committed receipt")
	}
	read := parsed[ward.RecordResult](t, saved).Observations
	if len(read) != 1 || read[0].Value != float64(104) || read[0].Bed != 3 {
		t.Fatalf("saved: %+v", read)
	}
	queue := parsed[struct {
		Alerts []ward.Notification `json:"alerts"`
	}](t, a.get(t, "/notifications")).Alerts
	var alert ward.Notification
	for _, item := range queue {
		if item.Code == "FHR_LOW" {
			alert = item
		}
	}
	if alert.Bed != 3 {
		t.Fatal("missing fetal alert")
	}
	eventPath := "/alerts/" + alert.AlertID + "/events"
	a.post(t, eventPath, ward.AlertInput{Type: "delivery", ExpectedVersion: alert.AlertVersion, Channel: "audio", Result: "delivered"}).require(t, 200)
	a.post(t, "/demo/advance", map[string]int{"minutes": 5}).require(t, 200)
	if !bytes.Contains(a.get(t, "/notifications").body, []byte(alert.AlertID)) {
		t.Fatal("alert did not repeat")
	}
	action := a.post(t, "/voice/interpret", map[string]any{"transcript": "Bed 3 doctor ko bata diya"})
	action.require(t, 200)
	report := parsed[ward.EncounterReport](t, a.get(t, "/encounters/"+read[0].EncounterID+"/report"))
	if report.Alerts[0].Status != "action_documented" || !report.Alerts[0].Current || len(report.Alerts[0].Actions) != 1 {
		t.Fatalf("report alert: %+v", report.Alerts[0])
	}
}

func TestCorrectionVoidAndStageClosureOverHTTP(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	draft := a.post(t, "/voice/interpret", map[string]any{"sessionId": "routine", "transcript": "Bed 3 FHR 140"})
	p := asProposal(t, draft)
	revised := a.post(t, "/voice/interpret", map[string]any{"sessionId": "routine", "transcript": "Nahi, ek sau chaudah",
		"proposalId": p.ID, "proposalVersion": 1})
	revised.require(t, 200)
	if code := a.post(t, "/proposals/"+p.ID+"/arm", ward.ProposalRef{SessionID: "routine", Version: 1}).errorCode(t); code != "STALE_PROPOSAL" {
		t.Fatal(code)
	}
	record := a.confirm(t, asProposal(t, revised))
	if record.Observations[0].Value != float64(114) {
		t.Fatal("correction was not saved")
	}
	undo := a.post(t, "/voice/interpret", map[string]any{"sessionId": "routine", "transcript": "Bed 3 pichhla hatao"})
	a.confirm(t, asProposal(t, undo))
	report := parsed[ward.EncounterReport](t, a.get(t, "/encounters/"+record.Encounters[0].ID))
	if report.Revisions[len(report.Revisions)-1].Status != "voided" {
		t.Fatal("void did not retain history")
	}
	birth := map[string]any{"sessionId": "routine", "transcript": "Bed 1 baby hua, 10:52, ladka, roya"}
	if got := a.post(t, "/voice/interpret", birth).object(t)["code"]; got != "UNRESOLVED_TIME" {
		t.Fatal(got)
	}
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret", birth))).Encounters[0]
	if born.Stage != "birth" || born.StageHistory[len(born.StageHistory)-1].Birth.Cry != "cried" {
		t.Fatal("birth details lost")
	}
	closed := a.confirm(t, asProposal(t, a.post(t, "/proposals", map[string]any{
		"kind": "stage", "sessionId": "routine", "encounterId": born.ID, "expectedRevision": born.Revision,
		"stageChange": map[string]string{"stage": "closed"},
	}))).Encounters[0]
	if closed.Stage != "closed" {
		t.Fatal("chart still open")
	}
	csvFile := a.get(t, "/encounters/"+born.ID+"/observations.csv")
	csvFile.require(t, 200)
	rows, err := csv.NewReader(bytes.NewReader(csvFile.body)).ReadAll()
	if err != nil || len(rows) < 2 || rows[0][6] != "field" {
		t.Fatalf("CSV failed: %v %s", err, csvFile.body)
	}
}

func TestOfflineSyncAndReassignedVoiceTargets(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	view := parsed[ward.WardView](t, a.get(t, "/ward"))
	bed := view.Beds[2]
	captured := ward.At(view.AsOf.Add(-time.Minute))
	event := func(key string) map[string]any {
		return map[string]any{"key": key, "operation": "offline-record", "body": ward.OfflineRecord{
			SessionID: "offline", CapturedAt: captured, ConfirmedAt: captured,
			Entries: []ward.OfflineEntry{{EntryInput: ward.EntryInput{Bed: 3, ObservedAt: &captured, Observations: []ward.ObservationInput{{Field: "fhr", Value: 141}}},
				EncounterID: bed.Encounter.ID, AssignmentID: bed.AssignmentID, ExpectedRevision: 1}},
		}}
	}
	command := map[string]any{"events": []any{event("offline-1"), event("stale-1")}}
	synced := a.post(t, "/sync", command)
	synced.require(t, 200)
	receipts := parsed[struct {
		Results []struct {
			Status string            `json:"status"`
			Result ward.RecordResult `json:"result"`
			Error  fault.Error       `json:"error"`
		} `json:"results"`
	}](t, synced).Results
	r := receipts[0].Result.Observations[0]
	if receipts[0].Status != "acknowledged" || receipts[1].Error.Code != "STALE_ENCOUNTER" ||
		!r.ObservedAt.Equal(captured.Time) || !r.RecordedAt.Equal(view.AsOf.Time) || r.Source.Kind != "offline_manual" {
		t.Fatalf("receipts: %s", synced.body)
	}
	if !bytes.Equal(synced.body, a.post(t, "/sync", command).body) {
		t.Fatal("sync replay differed")
	}
	a.post(t, "/encounters/"+bed.Encounter.ID+"/move", map[string]int{"bed": 5, "expectedRevision": 2}).require(t, 200)
	a.post(t, "/encounters", map[string]any{"name": "Another person", "bed": 3}).require(t, 201)
	stale := a.post(t, "/voice/interpret", map[string]any{"sessionId": "late", "transcript": "Bed 3 FHR 149",
		"bedAssignments": map[int]string{3: bed.AssignmentID}})
	if stale.errorCode(t) != "STALE_ASSIGNMENT" {
		t.Fatalf("old audio was routed: %s", stale.body)
	}
}

func TestConcurrentRetryCreatesOneProposal(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	var responses [2]result
	var wait sync.WaitGroup
	for i := range responses {
		wait.Add(1)
		go func() {
			defer wait.Done()
			responses[i] = a.post(t, "/voice/interpret", map[string]any{"sessionId": "race", "transcript": "Bed 3 FHR 140"}, "same")
		}()
	}
	wait.Wait()
	if !bytes.Equal(responses[0].body, responses[1].body) {
		t.Fatal("retry produced different proposals")
	}
	s, err := a.store.Load(t.Context())
	if err != nil || len(s.Proposals) != 1 {
		t.Fatalf("unexpected proposals: %v", err)
	}
}

type voiceFixture struct{}

// fixtureWAV is one second of 16 kHz mono 16-bit silence.
var fixtureWAV = silentWAV(16000)

func silentWAV(samples int) []byte {
	data := samples * 2
	b := make([]byte, 44+data)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+data))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 16000)
	binary.LittleEndian.PutUint32(b[28:], 32000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(data))
	return b
}

func (voiceFixture) Status() speech.Status {
	return speech.Status{Available: true, Provider: "fixture"}
}

func (voiceFixture) Transcribe(_ context.Context, audio []byte, mime, language string) (speech.Transcription, error) {
	if mime != "audio/wav" || language != "hi-IN" || !bytes.Equal(audio, fixtureWAV) {
		return speech.Transcription{}, fmt.Errorf("unexpected transcription input")
	}
	return speech.Transcription{Transcript: "Bed 3 FHR 140", Language: language, Provider: "sarvam"}, nil
}

func (voiceFixture) Synthesize(_ context.Context, text, language string) ([]byte, error) {
	if language != "hi-IN" || !strings.Contains(text, "बेड 3") {
		return nil, fmt.Errorf("unexpected synthesis input: %q", text)
	}
	return []byte("RIFFabcdWAVE"), nil
}

func TestAudioRetentionThroughHTTP(t *testing.T) {
	var clockMu sync.Mutex
	wall := time.Now()
	a := newTestAPI(t, voiceFixture{}, func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return wall })
	voice := a.send(t, "POST", "/voice/transcribe?retain=true", fixtureWAV,
		map[string]string{"Content-Type": "audio/wav"})
	voice.require(t, 200)
	decoded := parsed[speech.Transcription](t, voice)
	if decoded.AudioClipID == "" {
		t.Fatal("missing staged ID")
	}
	a.get(t, "/audio/"+decoded.AudioClipID).require(t, 404)
	bad := a.post(t, "/voice/interpret", map[string]any{"transcript": "Bed 4 FHR 140", "sessionId": "audio", "kind": "speech", "audioClipId": decoded.AudioClipID})
	bad.require(t, 409)
	preview := a.post(t, "/voice/interpret", map[string]any{"transcript": decoded.Transcript, "sessionId": "audio", "kind": "speech", "audioClipId": decoded.AudioClipID})
	draft := asProposal(t, preview)
	speech := a.post(t, "/voice/speak", service.SpeakInput{ProposalID: draft.ID, ProposalRef: ward.ProposalRef{SessionID: "audio", Version: 1},
		Language: "hi-IN", Bed: 3})
	speech.require(t, 200)
	if string(speech.body) != "RIFFabcdWAVE" {
		t.Fatal("wrong output audio")
	}
	record := a.confirm(t, draft)
	stored := a.get(t, "/audio/"+decoded.AudioClipID)
	stored.require(t, 200)
	if !bytes.Equal(stored.body, fixtureWAV) || !record.Observations[0].Source.AudioAvailable {
		t.Fatal("wrong retained audio")
	}
	clockMu.Lock()
	wall = wall.Add(24 * time.Hour)
	clockMu.Unlock()
	a.get(t, "/audio/"+decoded.AudioClipID).require(t, 404)
	report := parsed[ward.EncounterReport](t, a.get(t, "/encounters/"+record.Encounters[0].ID))
	if report.Observations[len(report.Observations)-1].Source.AudioAvailable {
		t.Fatal("report claimed expired clip was available")
	}
}
