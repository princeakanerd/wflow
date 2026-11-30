package piper

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pehli-saans/backend/internal/fault"
)

func tinyWAV() []byte {
	b := make([]byte, 44+4410)
	copy(b, "RIFF")
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 22050)
	binary.LittleEndian.PutUint32(b[28:], 44100)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], 4410)
	return b
}

func fake(t *testing.T, installed []string, audio []byte, got *map[string]string) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/voices":
			voices := map[string]any{}
			for _, v := range installed {
				voices[v] = map[string]any{}
			}
			_ = json.NewEncoder(w).Encode(voices)
		case "/synthesize":
			_ = json.NewDecoder(r.Body).Decode(got)
			_, _ = w.Write(audio)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func code(err error) string {
	var f *fault.Error
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

func TestSynthesizeWithInstalledVoice(t *testing.T) {
	var got map[string]string
	s := fake(t, []string{"hi_IN-pratham-medium", "en_US-lessac-medium"}, tinyWAV(), &got)
	c := New(s.URL, testVoices, time.Second)
	audio, err := c.Synthesize(context.Background(), "बेड 3", "hi-IN")
	if err != nil || len(audio) == 0 {
		t.Fatal(err)
	}
	if got["voice"] != "hi_IN-pratham-medium" || got["text"] != "बेड 3" {
		t.Fatalf("unexpected request %v", got)
	}
	if !c.Healthy(context.Background()) || c.Name() != "piper" || len(c.Locales()) != 2 {
		t.Fatal("metadata or health")
	}
}

// Piper silently substitutes its default voice for an unknown voice ID, so a
// missing Hindi voice must be an explicit error, never English-voiced Hindi.
func TestMissingVoiceIsAnError(t *testing.T) {
	var got map[string]string
	s := fake(t, []string{"en_US-lessac-medium"}, tinyWAV(), &got)
	c := New(s.URL, testVoices, time.Second)
	if _, err := c.Synthesize(context.Background(), "बेड 3", "hi-IN"); code(err) != "VOICE_NOT_INSTALLED" {
		t.Fatalf("got %v", err)
	}
	if got != nil {
		t.Fatal("synthesis must not be attempted with a missing voice")
	}
	if c.Healthy(context.Background()) {
		t.Fatal("reported healthy with a missing voice")
	}
}

func TestRejectsBadOutputAndInput(t *testing.T) {
	var got map[string]string
	s := fake(t, []string{"hi_IN-pratham-medium", "en_US-lessac-medium"}, []byte("not wav"), &got)
	c := New(s.URL, testVoices, time.Second)
	if _, err := c.Synthesize(context.Background(), "x", "hi-IN"); code(err) != "VOICE_PROVIDER_ERROR" {
		t.Fatalf("accepted non-WAV output: %v", err)
	}
	if _, err := c.Synthesize(context.Background(), " ", "hi-IN"); code(err) != "INVALID_TEXT" {
		t.Fatal("accepted empty text")
	}
	if _, err := c.Synthesize(context.Background(), "x", "ta-IN"); code(err) != "UNSUPPORTED_LANGUAGE" {
		t.Fatal("accepted unconfigured locale")
	}
}

// testVoices are the two voices the fake server reports.
var testVoices = map[string]string{"hi-IN": "hi_IN-pratham-medium", "en-IN": "en_US-lessac-medium"}

func TestDefaultVoicesAreIndian(t *testing.T) {
	if _, ok := DefaultVoices["en-IN"]; ok {
		t.Fatal("no American voice for an Indian ward")
	}
	for l, v := range DefaultVoices {
		if v[:2] != l[:2] && l != "sd-IN" { // Sindhi is read by the Urdu voice
			t.Errorf("%s voice %s is another language", l, v)
		}
		if false {
			t.Errorf("%s voice %s is another language", l, v)
		}
	}
}
