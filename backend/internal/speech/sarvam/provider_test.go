package sarvam

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"

	"pehli-saans/backend/internal/fault"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSarvamRequestContracts(t *testing.T) {
	var calls []string
	var mu sync.Mutex
	p := New("mock-credential")
	p.client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, r.URL.Path)
		if r.Header.Get("api-subscription-key") != "mock-credential" {
			return nil, fmt.Errorf("missing provider authorization")
		}
		payload := ""
		if r.URL.Path == "/speech-to-text" {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				return nil, err
			}
			if r.FormValue("model") != sttModel || r.FormValue("language_code") != "hi-IN" || r.FormValue("mode") != "translit" {
				return nil, fmt.Errorf("unexpected transcription parameters")
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				return nil, err
			}
			defer file.Close()
			if header.Filename != "utterance.wav" {
				return nil, fmt.Errorf("unexpected multipart filename")
			}
			payload = `{"transcript":"Bed 3 FHR 140","language_code":"hi-IN"}`
		} else {
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			if !bytes.Contains(raw, []byte(ttsModel)) || !bytes.Contains(raw, []byte("बेड 3")) {
				return nil, fmt.Errorf("unexpected synthesis request: %s", raw)
			}
			payload = `{"audios":["` + base64.StdEncoding.EncodeToString([]byte("RIFFabcdWAVE")) + `"]}`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(payload))}, nil
	})

	transcript, err := p.Transcribe(t.Context(), []byte("synthetic-audio"), "audio/wav", "hi-IN")
	if err != nil || transcript.Transcript != "Bed 3 FHR 140" || transcript.Language != "hi-IN" || transcript.Model != sttModel {
		t.Fatalf("transcript %+v: %v", transcript, err)
	}
	audio, err := p.Synthesize(t.Context(), "बेड 3", "hi-IN")
	if err != nil || string(audio) != "RIFFabcdWAVE" {
		t.Fatalf("audio %q: %v", audio, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(calls, []string{"/speech-to-text", "/text-to-speech"}) {
		t.Fatal(calls)
	}
}

func TestProviderFailuresRemainTyped(t *testing.T) {
	_, err := New("").Transcribe(context.Background(), []byte("audio"), "audio/wav", "hi-IN")
	requireFault(t, err, "VOICE_UNCONFIGURED")
	_, err = New("").Transcribe(context.Background(), []byte("audio"), "text/html", "hi-IN")
	requireFault(t, err, "UNSUPPORTED_AUDIO")
	p := New("test")
	p.client.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 429, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	_, err = p.Synthesize(context.Background(), "Bed 3", "en-IN")
	requireFault(t, err, "VOICE_PROVIDER_ERROR")
}

func requireFault(t *testing.T, err error, code string) {
	t.Helper()
	var failure *fault.Error
	if !errors.As(err, &failure) || failure.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}
