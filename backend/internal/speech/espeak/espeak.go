// Package espeak adapts the eSpeak NG command-line synthesiser to
// speech.Synthesizer. It needs no network and no model download, so it is the
// always-available fallback when neural speech output is down [ERR-007].
package espeak

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/speech"
)

type Engine struct {
	path    string
	timeout time.Duration
	voices  map[string]string
}

// eSpeak NG ships voices for every Indian language the backend knows.
var voices = map[string]string{"hi-IN": "hi", "en-IN": "en-us", "mr-IN": "mr", "bn-IN": "bn", "ta-IN": "ta", "te-IN": "te",
	"gu-IN": "gu", "kn-IN": "kn", "ml-IN": "ml", "pa-IN": "pa", "or-IN": "or", "as-IN": "as", "ur-IN": "ur", "ne-IN": "ne", "sd-IN": "sd"}

func New(path string, timeout time.Duration) *Engine {
	return &Engine{path: path, timeout: timeout, voices: voices}
}

func (e *Engine) Name() string  { return "espeak" }
func (e *Engine) Model() string { return "espeak-ng" }

func (e *Engine) Locales() []string {
	out := make([]string, 0, len(e.voices))
	for l := range e.voices {
		out = append(out, l)
	}
	slices.Sort(out)
	return out
}

const maxAudio = 16 << 20

// limitedBuffer stops collecting output beyond a bound.
type limitedBuffer struct {
	bytes.Buffer
	limit    int
	exceeded bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		b.exceeded = true
		return 0, errors.New("output limit exceeded")
	}
	return b.Buffer.Write(p)
}

func (e *Engine) Synthesize(ctx context.Context, text, locale string) ([]byte, error) {
	voice, ok := e.voices[locale]
	if !ok {
		return nil, fault.Invalid("UNSUPPORTED_LANGUAGE", "No speech voice is configured for this language.")
	}
	if strings.TrimSpace(text) == "" || len([]rune(text)) > 2500 {
		return nil, fault.Invalid("INVALID_TEXT", "Speech text is empty or too long.")
	}
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	// Fixed arguments; the text goes through stdin, never through a shell.
	speed := strconv.Itoa(int(145 * speech.RateFrom(ctx)))
	cmd := exec.CommandContext(ctx, e.path, "--stdout", "-v", voice, "-s", speed)
	cmd.Stdin = strings.NewReader(text)
	out := &limitedBuffer{limit: maxAudio}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil || out.exceeded {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "Local speech output failed.")
	}
	wav := speech.RepairWAVSizes(out.Bytes())
	if _, err := speech.InspectWAV(wav); err != nil {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "Local speech output was not valid WAV audio.")
	}
	return wav, nil
}

func (e *Engine) Healthy(context.Context) bool {
	_, err := exec.LookPath(e.path)
	return err == nil
}
