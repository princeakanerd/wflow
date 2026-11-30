package httpapi_test

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

// pttClip is half a second of 16 kHz mono silence.
func pttClip() []byte {
	samples := 8000
	b := make([]byte, 44+samples*2)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+samples*2))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 16000)
	binary.LittleEndian.PutUint32(b[28:], 32000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(samples*2))
	return b
}

// TestPushToTalkDictationUsesWisprFlow covers BFR-LNG-19: with a key set
// from the app, the clip goes to the Wispr Flow API in the nurse's
// language; the key is stored on the server and never returned.
func TestPushToTalkDictationUsesWisprFlow(t *testing.T) {
	var lang any
	flow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		lang = body["language"]
		if r.Header.Get("Authorization") != "Bearer flow-key" {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(`{"text":"Bed 3, FHR 140.","detected_language":"en"}`))
	}))
	defer flow.Close()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "ward.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	settings := filepath.Join(t.TempDir(), "settings.json")
	app, err := service.New(store, sarvam.New(""), nil).WithWisprURL(flow.URL).WithSettings(settings, service.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{
		Access: []httpapi.Credential{{Token: "nurse-test", Actor: ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}}},
		Log:    func(err error) { t.Errorf("unexpected server error: %v", err) }}))
	defer server.Close()
	a := testAPI{server.URL, store}
	dictate := func() result {
		return a.send(t, "POST", "/voice/flow?language=en-IN", pttClip(), map[string]string{"Content-Type": "audio/wav"})
	}
	// No key, no local recogniser: the reason is explained.
	if code := dictate().errorCode(t); code != "DICTATION_UNAVAILABLE" {
		t.Fatalf("without engines: %s", code)
	}
	put := a.send(t, "PUT", "/settings", []byte(`{"wisprKey":"flow-key"}`), nil)
	put.require(t, 200)
	if strings.Contains(string(put.body), "flow-key") || !strings.Contains(string(put.body), `"wisprConfigured":true`) {
		t.Fatalf("settings reply: %s", put.body)
	}
	if strings.Contains(string(a.get(t, "/settings").body), "flow-key") {
		t.Fatal("the key is never returned")
	}
	raw, _ := os.ReadFile(settings)
	info, _ := os.Stat(settings)
	// Windows has no Unix permission bits: a 0600 file reads back as 0666.
	if !strings.Contains(string(raw), "flow-key") || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("stored on the server only, mode %v", info.Mode())
	}
	got := parsed[service.DictationResult](t, dictate())
	if got.Text != "Bed 3, FHR 140." || got.Engine != "wispr-flow" || lang.([]any)[0] != "en" {
		t.Fatalf("dictation: %+v %v", got, lang)
	}
	// The dictated text is then interpreted as dictation and read back.
	p := asProposal(t, a.post(t, "/voice/interpret", map[string]any{"sessionId": "d", "transcript": got.Text,
		"kind": "dictation", "provider": "wispr-flow", "language": "auto", "fallbackLanguage": "en-IN"}))
	if p.Entries[0].Bed != 3 {
		t.Fatalf("proposal: %+v", p.Entries)
	}
	a.send(t, "PUT", "/settings", []byte(`{"wisprKey":"wrong"}`), nil).require(t, 200)
	if code := dictate().errorCode(t); code != "DICTATION_UNAVAILABLE" {
		t.Fatalf("rejected key falls back and explains: %s", code)
	}
}
