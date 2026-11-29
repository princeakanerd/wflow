// Package macos adapts the macOS speech synthesiser (`say`) to
// speech.Synthesizer, for its Indian voices: Hindi, English (India),
// Tamil, Telugu, Bengali and Kannada spoken by Indian voices, offline. It
// joins the chain only on a Mac that has the voices installed.
package macos

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/speech"
)

// Voices are the Indian voices macOS ships, by locale, in preference order.
var Voices = map[string][]string{
	"en-IN": {"Rishi", "Aman", "Tara", "Veena"}, "hi-IN": {"Lekha"}, "ta-IN": {"Vani"},
	"te-IN": {"Geeta"}, "bn-IN": {"Piya"}, "kn-IN": {"Soumya"},
}

type Engine struct {
	path    string
	timeout time.Duration
	voices  map[string]string
}

// New finds which of the Indian voices are installed. listVoices returns
// the output of `say -v ?`.
func New(path string, timeout time.Duration, listVoices func() string) *Engine {
	installed := listVoices()
	e := &Engine{path: path, timeout: timeout, voices: map[string]string{}}
	for locale, names := range Voices {
		for _, n := range names {
			if strings.Contains(installed, n+" ") {
				e.voices[locale] = n
				break
			}
		}
	}
	return e
}

// Installed lists the voices on this Mac via `say -v ?`.
func Installed(path string) func() string {
	return func() string {
		out, err := exec.Command(path, "-v", "?").Output()
		if err != nil {
			return ""
		}
		return string(out)
	}
}

func (e *Engine) Name() string { return "macos" }

func (e *Engine) Model() string {
	names := make([]string, 0, len(e.voices))
	for _, v := range e.voices {
		names = append(names, v)
	}
	slices.Sort(names)
	return strings.Join(names, ",")
}

func (e *Engine) Locales() []string {
	out := make([]string, 0, len(e.voices))
	for l := range e.voices {
		out = append(out, l)
	}
	slices.Sort(out)
	return out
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
	dir, err := os.MkdirTemp("", "pehli-say-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "speech.wav")
	in := filepath.Join(dir, "text.txt")
	if err := os.WriteFile(in, []byte(text), 0o600); err != nil {
		return nil, err
	}
	rate := strconv.Itoa(int(175 * speech.RateFrom(ctx)))
	// Fixed arguments; the text is read from a file, never a shell.
	cmd := exec.CommandContext(ctx, e.path, "-v", voice, "-r", rate, "--file-format=WAVE", "--data-format=LEI16@22050", "-o", out, "-f", in)
	if err := cmd.Run(); err != nil {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "macOS speech output failed.")
	}
	wav, err := os.ReadFile(out)
	if err != nil {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "macOS speech output failed.")
	}
	if _, err := speech.InspectWAV(wav); err != nil {
		return nil, fault.New(502, "VOICE_PROVIDER_ERROR", "macOS speech output was not valid WAV audio.")
	}
	return wav, nil
}
