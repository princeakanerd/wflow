// Package speech contains command interpretation and the voice provider contract.
package speech

import "context"

type Status struct {
	Available    bool              `json:"available"`
	Provider     string            `json:"provider"`
	Models       map[string]string `json:"models"`
	Languages    []string          `json:"languages"`
	LiveVerified bool              `json:"liveVerified"`
}

type Transcription struct {
	Transcript  string   `json:"transcript"`
	Language    string   `json:"language"`
	Provider    string   `json:"provider"`
	Model       string   `json:"model"`
	Confidence  *float64 `json:"confidence"`
	AudioClipID string   `json:"audioClipId,omitempty"`
}

type Provider interface {
	Status() Status
	Transcribe(context.Context, []byte, string, string) (Transcription, error)
	Synthesize(context.Context, string, string) ([]byte, error)
}

var audioFormats = map[string]string{
	"audio/wav": "wav", "audio/x-wav": "wav", "audio/webm": "webm", "audio/mpeg": "mp3",
	"audio/mp4": "m4a", "audio/ogg": "ogg", "audio/flac": "flac",
}

func SupportedLocale(lang string) bool { return lang == "hi-IN" || lang == "en-IN" }

func AudioExtension(mime string) (string, bool) {
	ext, ok := audioFormats[mime]
	return ext, ok
}
