package whisper

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pehli-saans/backend/internal/fault"
)

func code(err error) string {
	var f *fault.Error
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

type capture struct {
	path, auth string
	fields     map[string]string
	file       []byte
}

func server(t *testing.T, status int, body string, seen *capture) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(status)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart: %v", err)
		}
		seen.path, seen.auth, seen.fields = r.URL.Path, r.Header.Get("Authorization"), map[string]string{}
		for k, v := range r.MultipartForm.Value {
			seen.fields[k] = v[0]
		}
		f, _, err := r.FormFile("file")
		if err == nil {
			seen.file, _ = io.ReadAll(f)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(s.Close)
	return s
}

const ok = `{"text":" बेड तीन, धड़कन एकसो चालीस","language":"hindi","duration":2.6,
	"segments":[{"start":0,"end":2.6,"avg_logprob":-0.12,"no_speech_prob":0.0001}]}`

func TestCPPRequestAndResponse(t *testing.T) {
	var seen capture
	s := server(t, 200, ok, &seen)
	c := NewCPP(s.URL, "ggml-large-v3-turbo-q5_0", time.Second).WithPrompt("vocabulary")
	got, err := c.Transcribe(context.Background(), []byte("audio"), "audio/wav", "hi-IN")
	if err != nil {
		t.Fatal(err)
	}
	if seen.path != "/inference" || seen.fields["language"] != "hi" || seen.fields["response_format"] != "verbose_json" ||
		seen.fields["temperature"] != "0" || seen.fields["model"] != "" || seen.auth != "" || string(seen.file) != "audio" {
		t.Fatalf("unexpected request: %+v", seen)
	}
	if !strings.Contains(seen.fields["prompt"], "धड़कन") {
		t.Fatal("vocabulary prompt not sent")
	}
	if got.Transcript != "बेड तीन, धड़कन एकसो चालीस" || got.Language != "hi-IN" || got.Provider != "whisper" ||
		got.Confidence == nil || got.ConfidenceScope == "" || got.AudioSeconds == nil {
		t.Fatalf("unexpected result: %+v", got)
	}
	if !c.Healthy(context.Background()) {
		t.Fatal("health probe failed")
	}
}

func TestOpenAICompatibleRequest(t *testing.T) {
	var seen capture
	s := server(t, 200, ok, &seen)
	c := NewOpenAI(s.URL, "whisper-large-v3-turbo", "free-tier-key", time.Second)
	if _, err := c.Transcribe(context.Background(), []byte("audio"), "audio/webm", "hi-IN"); err != nil {
		t.Fatal(err)
	}
	if seen.path != "/audio/transcriptions" || seen.fields["model"] != "whisper-large-v3-turbo" ||
		seen.auth != "Bearer free-tier-key" || c.Name() != "openai" {
		t.Fatalf("unexpected request: %+v", seen)
	}
	if !c.Healthy(context.Background()) {
		t.Fatal("OpenAI-compatible engines are not probed and must report healthy")
	}
}

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   string
	}{
		{500, "boom", "VOICE_PROVIDER_ERROR"},
		{429, "slow down", "VOICE_PROVIDER_ERROR"},
		{200, "not json", "VOICE_PROVIDER_ERROR"},
		{200, `{"text":"Thank you.","segments":[{"start":0,"end":2,"no_speech_prob":0.95}]}`, "NO_SPEECH"},
		{200, `{"text":"   "}`, "NO_SPEECH"},
	}
	for _, tc := range cases {
		var seen capture
		s := server(t, tc.status, tc.body, &seen)
		_, err := NewCPP(s.URL, "m", time.Second).Transcribe(context.Background(), []byte("a"), "audio/wav", "hi-IN")
		if code(err) != tc.want {
			t.Errorf("%d %q: got %v", tc.status, tc.body, err)
		}
	}
	var f *fault.Error
	var seen capture
	s := server(t, 429, "", &seen)
	_, err := NewCPP(s.URL, "m", time.Second).Transcribe(context.Background(), []byte("a"), "audio/wav", "hi-IN")
	if !errors.As(err, &f) || f.Status != 503 {
		t.Fatalf("rate limit must be retryable 503: %v", err)
	}
}

func TestInputGuards(t *testing.T) {
	c := NewCPP("http://127.0.0.1:1", "m", 200*time.Millisecond)
	if code(func() error { _, e := c.Transcribe(context.Background(), []byte("a"), "text/plain", "hi-IN"); return e }()) != "UNSUPPORTED_AUDIO" {
		t.Fatal("accepted non-audio")
	}
	if code(func() error { _, e := c.Transcribe(context.Background(), nil, "audio/wav", "hi-IN"); return e }()) != "EMPTY_AUDIO" {
		t.Fatal("accepted empty audio")
	}
	if code(func() error { _, e := c.Transcribe(context.Background(), []byte("a"), "audio/wav", "fr-FR"); return e }()) != "UNSUPPORTED_LANGUAGE" {
		t.Fatal("accepted unsupported locale")
	}
	if code(func() error { _, e := c.Transcribe(context.Background(), []byte("a"), "audio/wav", "hi-IN"); return e }()) != "VOICE_PROVIDER_ERROR" {
		t.Fatal("unreachable server must be a provider error")
	}
	if c.Healthy(context.Background()) {
		t.Fatal("unreachable server reported healthy")
	}
}

func TestNoPromptByDefault(t *testing.T) {
	var seen capture
	s := server(t, 200, ok, &seen)
	if _, err := NewCPP(s.URL, "m", time.Second).Transcribe(context.Background(), []byte("a"), "audio/wav", "hi-IN"); err != nil {
		t.Fatal(err)
	}
	if _, sent := seen.fields["prompt"]; sent {
		t.Fatal("prompt sent although the mode is none")
	}
}

// TestMultiSentenceTranscriptsAreJoined: Whisper writes "Heart rate 140.\n
// Bed 3." for one spoken command; it must not be rejected.
func TestMultiSentenceTranscriptsAreJoined(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"text":" Heart rate 140.\n Bed 3.\n","language":"en","duration":2.4,"segments":[{"text":" Heart rate 140.","avg_logprob":-0.1,"no_speech_prob":0.01},{"text":" Bed 3.","avg_logprob":-0.1,"no_speech_prob":0.01}]}`))
	}))
	defer srv.Close()
	got, err := NewCPP(srv.URL, "m", time.Second).Transcribe(context.Background(), []byte("audio"), "audio/wav", "en-IN")
	if err != nil || got.Transcript != "Heart rate 140. Bed 3." {
		t.Fatalf("%q %v", got.Transcript, err)
	}
}
