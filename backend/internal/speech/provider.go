// Package speech contains command interpretation and the voice provider contracts.
package speech

import "context"

// ProviderStatus describes one configured speech engine for diagnostics.
type ProviderStatus struct {
	Name                string   `json:"name"`
	Capability          string   `json:"capability"` // stt or tts
	Model               string   `json:"model"`
	Locales             []string `json:"locales"`
	Breaker             string   `json:"breaker"` // closed, open or half_open
	ConsecutiveFailures int      `json:"consecutiveFailures"`
	LastErrorCode       string   `json:"lastErrorCode,omitempty"`
}

type Status struct {
	Available    bool              `json:"available"`
	Provider     string            `json:"provider"`
	Models       map[string]string `json:"models"`
	Languages    []string          `json:"languages"`
	LiveVerified bool              `json:"liveVerified"`
	Providers    []ProviderStatus  `json:"providers,omitempty"`
}

// Attempt records one provider call made while serving a request.
type Attempt struct {
	Provider  string `json:"provider"`
	Outcome   string `json:"outcome"` // ok, an error code, or skipped_open
	LatencyMs int64  `json:"latencyMs"`
}

type Transcription struct {
	Transcript string   `json:"transcript"`
	Language   string   `json:"language"`
	Provider   string   `json:"provider"`
	Model      string   `json:"model"`
	Confidence *float64 `json:"confidence"`
	// ConfidenceScope names how Confidence was derived, so a score is never
	// compared across providers as if it meant the same thing [ASR-011].
	ConfidenceScope     string    `json:"confidenceScope,omitempty"`
	NoSpeechProbability *float64  `json:"noSpeechProbability,omitempty"`
	AudioSeconds        *float64  `json:"audioSeconds,omitempty"`
	LatencyMs           int64     `json:"latencyMs"`
	Attempts            []Attempt `json:"attempts,omitempty"`
	AudioClipID         string    `json:"audioClipId,omitempty"`
}

// Provider is the combined voice surface the service depends on.
type Provider interface {
	Status() Status
	Transcribe(context.Context, []byte, string, string) (Transcription, error)
	Synthesize(context.Context, string, string) ([]byte, error)
}

// Transcriber is one speech-to-text engine.
type Transcriber interface {
	Name() string
	Model() string
	Locales() []string
	Transcribe(ctx context.Context, audio []byte, mime, locale string) (Transcription, error)
}

// Synthesizer is one text-to-speech engine. It returns WAV audio.
type Synthesizer interface {
	Name() string
	Model() string
	Locales() []string
	Synthesize(ctx context.Context, text, locale string) ([]byte, error)
}

var audioFormats = map[string]string{
	"audio/wav": "wav", "audio/x-wav": "wav", "audio/wave": "wav", "audio/webm": "webm", "audio/mpeg": "mp3",
	"audio/mp4": "m4a", "audio/ogg": "ogg", "audio/flac": "flac",
}

// SupportedLocale reports whether the command grammar can interpret the locale.
func SupportedLocale(lang string) bool { return lang == "hi-IN" || lang == "en-IN" }

func AudioExtension(mime string) (string, bool) {
	ext, ok := audioFormats[mime]
	return ext, ok
}

// ISOLanguage maps a BCP 47 locale such as hi-IN to the ISO 639-1 code
// Whisper-family engines expect.
func ISOLanguage(locale string) string {
	for i, c := range locale {
		if c == '-' || c == '_' {
			return locale[:i]
		}
	}
	return locale
}

func Contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
