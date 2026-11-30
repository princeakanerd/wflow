// Package piper adapts the Piper TTS HTTP server (free, offline neural
// voices including hi_IN) to speech.Synthesizer.
package piper

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/speech"
)

type Client struct {
	base   string
	voices map[string]string // locale -> Piper voice ID
	http   *http.Client
	name   string
}

// WithName renames the engine, for other servers that speak the Piper
// protocol (the Indic Parler-TTS server).
func (c *Client) WithName(name string) *Client {
	cp := *c
	cp.name = name
	return &cp
}

// DefaultVoices are Indian voices from rhasspy/piper-voices (make
// voices downloads them). English has none: an American voice is not used
// for an Indian ward; the macOS or Sarvam English (India) voice speaks it.
var DefaultVoices = map[string]string{
	"hi-IN": "hi_IN-priyamvada-medium", "mr-IN": "mr_IN-google-medium", "gu-IN": "gu_IN-google-medium",
	"ml-IN": "ml_IN-meera-medium", "ne-IN": "ne_NP-google-medium", "ur-IN": "ur_PK-aegis_female-medium",
	"te-IN": "te_IN-padmavathi-medium", "ta-IN": "ta_IN-google-medium", "kn-IN": "kn_IN-google-medium",
	"bn-IN": "bn_BD-google-medium",
	// No open Sindhi voice exists. Sindhi shares the Urdu alphabet but for
	// a few letters, which sindhiForUrdu maps to their nearest Urdu sound:
	// natural speech with an Urdu accent, instead of eSpeak.
	"sd-IN": "ur_PK-aegis_female-medium",
}

// sindhiLetters maps letters Sindhi adds to the Urdu alphabet onto the
// nearest Urdu letter or pair.
var sindhiLetters = strings.NewReplacer(
	"ڪ", "ک", "ڳ", "گ", "ڱ", "نگ", "ٻ", "ب", "ڀ", "بھ", "ڄ", "ج", "ڃ", "نج", "ٽ", "ٹ", "ٿ", "ٹھ",
	"ڊ", "ڈ", "ڌ", "دھ", "ڏ", "د", "ڍ", "ڈھ", "ڙ", "ڑ", "ڻ", "ن", "ڦ", "پھ", "ڇ", "چھ", "ڙھ", "ڑھ",
)

// textFor adapts text to the voice that reads it.
func textFor(locale, text string) string {
	if locale == "sd-IN" {
		return sindhiLetters.Replace(text)
	}
	return text
}

func New(base string, voices map[string]string, timeout time.Duration) *Client {
	if len(voices) == 0 {
		voices = DefaultVoices
	}
	return &Client{base: base, voices: voices, http: &http.Client{Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Client) Name() string {
	if c.name != "" {
		return c.name
	}
	return "piper"
}

func (c *Client) Model() string {
	ids := make([]string, 0, len(c.voices))
	for _, id := range c.voices {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

func (c *Client) Locales() []string {
	out := make([]string, 0, len(c.voices))
	for locale := range c.voices {
		out = append(out, locale)
	}
	sort.Strings(out)
	return out
}

const maxAudio = 16 << 20

func (c *Client) Synthesize(ctx context.Context, text, locale string) ([]byte, error) {
	voice, ok := c.voices[locale]
	if !ok {
		return nil, fault.Invalid("UNSUPPORTED_LANGUAGE", "No speech voice is configured for this language.")
	}
	if strings.TrimSpace(text) == "" || len([]rune(text)) > 2500 {
		return nil, fault.Invalid("INVALID_TEXT", "Speech text is empty or too long.")
	}
	// Piper falls back to its default voice for an unknown voice ID, which
	// would read Hindi text in an English voice. Verify the voice first.
	if err := c.requireVoice(ctx, voice); err != nil {
		return nil, err
	}
	req0 := map[string]any{"text": textFor(locale, text), "voice": voice}
	if r := speech.RateFrom(ctx); r != 1 {
		req0["length_scale"] = 1 / r // Piper: larger is slower
	}
	body, err := json.Marshal(req0)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/synthesize", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "Speech output is unreachable.")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "Speech output failed.")
	}
	wav, err := io.ReadAll(io.LimitReader(res.Body, maxAudio+1))
	if err != nil || len(wav) > maxAudio {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "Speech output was too large or interrupted.")
	}
	if _, err := speech.InspectWAV(wav); err != nil {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "Speech output was not valid WAV audio.")
	}
	return wav, nil
}

func (c *Client) installedVoices(ctx context.Context) (map[string]json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/voices", nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "Speech output is unreachable.")
	}
	defer res.Body.Close()
	var voices map[string]json.RawMessage
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&voices) != nil {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "Speech output returned an invalid voice list.")
	}
	return voices, nil
}

func (c *Client) requireVoice(ctx context.Context, voice string) error {
	voices, err := c.installedVoices(ctx)
	if err != nil {
		return err
	}
	if _, ok := voices[voice]; !ok {
		return fault.New(503, "VOICE_NOT_INSTALLED", "The configured speech voice is not installed on the speech server.")
	}
	return nil
}

// Healthy reports whether every configured voice is installed.
func (c *Client) Healthy(ctx context.Context) bool {
	voices, err := c.installedVoices(ctx)
	if err != nil {
		return false
	}
	for _, voice := range c.voices {
		if _, ok := voices[voice]; !ok {
			return false
		}
	}
	return true
}
