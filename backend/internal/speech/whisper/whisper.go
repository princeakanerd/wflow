// Package whisper adapts the whisper.cpp HTTP server (free, open weights,
// fully offline) and any OpenAI-compatible transcription endpoint, such as
// Groq's free Whisper tier, speaches or LocalAI, to speech.Transcriber.
package whisper

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/speech"
)

// Flavor selects the wire protocol.
type Flavor int

const (
	// CPP is whisper.cpp's server: POST {base}/inference.
	CPP Flavor = iota
	// OpenAI is POST {base}/audio/transcriptions with a model field and an
	// optional bearer key.
	OpenAI
)

type Client struct {
	prompt  string // speech.PromptNone or speech.PromptVocabulary
	flavor  Flavor
	name    string
	base    string
	model   string
	key     string
	locales []string
	http    *http.Client
}

// Locales Whisper models transcribe well enough to offer. Interpretation is
// separately limited to the locales the command grammar supports.
// Odia is not among Whisper's languages; IndicConformer covers it.
var defaultLocales = []string{"hi-IN", "en-IN", "mr-IN", "bn-IN", "ta-IN", "te-IN", "gu-IN", "kn-IN", "ml-IN", "pa-IN",
	"ur-IN", "as-IN", "ne-IN", "sd-IN", speech.Auto}

func newClient(flavor Flavor, name, base, model, key string, timeout time.Duration) *Client {
	return &Client{flavor: flavor, name: name, base: base, model: model, key: key, locales: defaultLocales,
		http: &http.Client{Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// NewCPP targets a whisper.cpp server. Start it with --convert so non-WAV
// uploads are converted by ffmpeg on the server.
func NewCPP(base, model string, timeout time.Duration) *Client {
	return newClient(CPP, "whisper", base, model, "", timeout)
}

// NewOpenAI targets an OpenAI-compatible /audio/transcriptions endpoint.
func NewOpenAI(base, model, key string, timeout time.Duration) *Client {
	return newClient(OpenAI, "openai", base, model, key, timeout)
}

// WithPrompt selects the biasing prompt mode (speech.PromptNone by default).
// WithIdentity renames the engine and sets its locales, for other servers
// that speak the OpenAI transcription API (the IndicConformer server).
func (c *Client) WithIdentity(name string, locales []string) *Client {
	cp := *c
	cp.name, cp.locales = name, locales
	return &cp
}

func (c *Client) WithPrompt(mode string) *Client {
	c.prompt = mode
	return c
}

func (c *Client) Name() string      { return c.name }
func (c *Client) Model() string     { return c.model }
func (c *Client) Locales() []string { return c.locales }

const maxResponse = 4 << 20

func providerError(status int) error {
	code := 502
	if status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable {
		code = 503
	}
	return fault.New(code, "VOICE_PROVIDER_ERROR", "Speech recognition failed. Retry or use typed input.")
}

func (c *Client) Transcribe(ctx context.Context, audio []byte, mime, locale string) (speech.Transcription, error) {
	ext, ok := speech.AudioExtension(mime)
	if !ok {
		return speech.Transcription{}, fault.New(415, "UNSUPPORTED_AUDIO", "Upload a supported audio format.")
	}
	if len(audio) == 0 {
		return speech.Transcription{}, fault.Invalid("EMPTY_AUDIO", "The audio upload is empty.")
	}
	if !speech.Contains(c.locales, locale) {
		return speech.Transcription{}, fault.Invalid("UNSUPPORTED_LANGUAGE", "This recogniser does not support the language.")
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
	language := speech.ISOLanguage(locale)
	fields := [][2]string{{"response_format", "verbose_json"}, {"temperature", "0"}, {"prompt", speech.PromptFor(c.prompt, locale)}}
	switch {
	case locale != speech.Auto:
		fields = append(fields, [2]string{"language", language})
	case c.flavor == CPP:
		fields = append(fields, [2]string{"language", "auto"}) // whisper.cpp detects; OpenAI APIs detect when it is omitted
	}
	path := "/inference"
	if c.flavor == OpenAI {
		fields = append(fields, [2]string{"model", c.model})
		path = "/audio/transcriptions"
	}
	for _, f := range fields {
		if f[1] == "" {
			continue
		}
		if err = form.WriteField(f[0], f[1]); err != nil {
			return speech.Transcription{}, err
		}
	}
	if err = form.Close(); err != nil {
		return speech.Transcription{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, buf)
	if err != nil {
		return speech.Transcription{}, err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return speech.Transcription{}, fault.New(502, "VOICE_PROVIDER_ERROR", "Speech recognition is unreachable. Retry or use typed input.")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return speech.Transcription{}, providerError(502)
	}
	if res.StatusCode != http.StatusOK {
		return speech.Transcription{}, providerError(res.StatusCode)
	}
	parsed, err := speech.ParseVerboseJSON(data)
	if err != nil {
		return speech.Transcription{}, fault.New(502, "VOICE_PROVIDER_ERROR", "Speech recognition returned an invalid response.")
	}
	// Whisper puts each sentence on its own line ("Heart rate 140.\n Bed
	// 3."): one spoken command, so the lines are joined. Before this, any
	// command said as two sentences was rejected as too long.
	parsed.Text = strings.Join(strings.Fields(parsed.Text), " ")
	if parsed.AllSilent || parsed.Text == "" {
		return speech.Transcription{}, fault.Invalid("NO_SPEECH", "No intelligible speech was detected. Please repeat.")
	}
	if !input.Label(parsed.Text, 1200) {
		return speech.Transcription{}, fault.Invalid("TRANSCRIPT_TOO_LONG", "Please repeat in a shorter phrase.")
	}
	out := speech.Transcription{Transcript: parsed.Text, Language: speech.LocaleFor(locale, parsed.Language),
		Provider: c.name, Model: c.model, Confidence: parsed.Confidence,
		NoSpeechProbability: parsed.NoSpeechProbability, AudioSeconds: parsed.Duration}
	if out.Confidence != nil {
		out.ConfidenceScope = c.name + ":exp(mean avg_logprob)"
	}
	return out, nil
}

// Healthy probes whisper.cpp's /health. OpenAI-compatible services are not
// probed so that a free-tier quota is not spent on health checks.
func (c *Client) Healthy(ctx context.Context) bool {
	if c.flavor != CPP {
		return true
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/health", nil)
	if err != nil {
		return false
	}
	res, err := c.http.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}
