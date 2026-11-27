package sarvam

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/speech"
)

const sttModel = "saaras:v4"
const ttsModel = "bulbul:v4-flash"

type Sarvam struct {
	key    string
	client *http.Client
}

func New(key string) *Sarvam {
	return &Sarvam{key: key, client: &http.Client{Timeout: 12 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (p *Sarvam) Status() speech.Status {
	return speech.Status{Available: p.key != "", Provider: "sarvam",
		Models: map[string]string{"stt": sttModel, "tts": ttsModel}, Languages: []string{"hi-IN", "en-IN"}}
}

func (p *Sarvam) call(ctx context.Context, path, mime string, body io.Reader, out any) error {
	if p.key == "" {
		return fault.New(503, "VOICE_UNCONFIGURED", "Cloud voice is unavailable. Use typed or manual input.")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.sarvam.ai"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mime)
	req.Header.Set("api-subscription-key", p.key)
	res, err := p.client.Do(req)
	if err != nil {
		return fault.New(502, "VOICE_PROVIDER_ERROR", "Voice service unavailable. Retry or use manual input.")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		status := 502
		if res.StatusCode == http.StatusTooManyRequests {
			status = 503
		}
		return fault.New(status, "VOICE_PROVIDER_ERROR", "Voice service refused the request. Retry or use manual input.")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 8_000_001))
	if err != nil || len(data) > 8_000_000 || json.Unmarshal(data, out) != nil {
		return fault.New(502, "VOICE_PROVIDER_ERROR", "The voice service returned an invalid response.")
	}
	return nil
}

func (p *Sarvam) Transcribe(ctx context.Context, audio []byte, mime, language string) (speech.Transcription, error) {
	ext, ok := speech.AudioExtension(mime)
	if !ok {
		return speech.Transcription{}, fault.New(415, "UNSUPPORTED_AUDIO", "Upload a supported audio format.")
	}
	if len(audio) == 0 {
		return speech.Transcription{}, fault.Invalid("EMPTY_AUDIO", "The audio upload is empty.")
	}
	if !speech.SupportedLocale(language) {
		return speech.Transcription{}, fault.Invalid("INVALID_OPTION", "Language is unsupported.")
	}
	buf := new(bytes.Buffer)
	form := multipart.NewWriter(buf)
	file, err := form.CreateFormFile("file", "utterance."+ext)
	if err != nil {
		return speech.Transcription{}, err
	}
	if _, err = file.Write(audio); err != nil {
		return speech.Transcription{}, err
	}
	for field, value := range map[string]string{"model": sttModel, "mode": "translit", "language_code": language} {
		if err = form.WriteField(field, value); err != nil {
			return speech.Transcription{}, err
		}
	}
	if err = form.Close(); err != nil {
		return speech.Transcription{}, err
	}
	var parsed struct {
		Transcript string `json:"transcript"`
		Language   string `json:"language_code"`
	}
	if err = p.call(ctx, "/speech-to-text", form.FormDataContentType(), buf, &parsed); err != nil {
		return speech.Transcription{}, err
	}
	text := strings.TrimSpace(parsed.Transcript)
	if text == "" {
		return speech.Transcription{}, fault.Invalid("NO_TRANSCRIPT", "No intelligible speech was returned.")
	}
	if !input.Label(text, 1200) {
		return speech.Transcription{}, fault.New(502, "VOICE_PROVIDER_ERROR", "The transcript exceeds the supported format.")
	}
	if parsed.Language == "" {
		parsed.Language = language
	}
	return speech.Transcription{Transcript: text, Language: parsed.Language, Provider: "sarvam", Model: sttModel}, nil
}

func (p *Sarvam) Synthesize(ctx context.Context, text, language string) ([]byte, error) {
	if !speech.SupportedLocale(language) || len([]rune(text)) > 2500 || strings.TrimSpace(text) == "" {
		return nil, fault.Invalid("INVALID_OPTION", "Voice output language or text is unsupported.")
	}
	raw, err := json.Marshal(map[string]string{"text": text, "language_code": language,
		"model": ttsModel, "speaker": "shubh_enhi_ads", "output_audio_codec": "wav"})
	if err != nil {
		return nil, fmt.Errorf("encode synthesis request: %w", err)
	}
	var response struct {
		Audios []string `json:"audios"`
	}
	if err = p.call(ctx, "/text-to-speech", "application/json", bytes.NewReader(raw), &response); err != nil {
		return nil, err
	}
	if len(response.Audios) == 0 {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "The voice service returned no audio.")
	}
	wav, err := base64.StdEncoding.DecodeString(response.Audios[0])
	if err != nil || len(wav) < 12 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "The voice service did not return WAV audio.")
	}
	return wav, nil
}

// STT exposes Sarvam's recogniser as a chain engine.
func (p *Sarvam) STT() speech.Transcriber { return sttEngine{p} }

// TTS exposes Sarvam's synthesiser as a chain engine.
func (p *Sarvam) TTS() speech.Synthesizer { return ttsEngine{p} }

type sttEngine struct{ *Sarvam }

func (sttEngine) Name() string      { return "sarvam" }
func (sttEngine) Model() string     { return sttModel }
func (sttEngine) Locales() []string { return []string{"hi-IN", "en-IN"} }

type ttsEngine struct{ *Sarvam }

func (ttsEngine) Name() string      { return "sarvam" }
func (ttsEngine) Model() string     { return ttsModel }
func (ttsEngine) Locales() []string { return []string{"hi-IN", "en-IN"} }
