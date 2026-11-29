package macos

import (
	"context"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"pehli-saans/backend/internal/speech"
)

func TestPicksInstalledIndianVoices(t *testing.T) {
	e := New("say", time.Second, func() string { return "Lekha (Hindi (India)) hi_IN\nAman  en_IN\nVani (Tamil) ta_IN\n" })
	if e.voices["hi-IN"] != "Lekha" || e.voices["en-IN"] != "Aman" || e.voices["ta-IN"] != "Vani" || len(e.voices) != 3 {
		t.Fatalf("voices: %v", e.voices)
	}
}

// TestSpeaksWithAnIndianVoice runs only on a Mac with the voices.
func TestSpeaksWithAnIndianVoice(t *testing.T) {
	path, err := exec.LookPath("say")
	if runtime.GOOS != "darwin" || err != nil {
		t.Skip("macOS only")
	}
	e := New(path, 20*time.Second, Installed(path))
	if len(e.voices) == 0 {
		t.Skip("no Indian voices installed")
	}
	for _, l := range e.Locales() {
		wav, err := e.Synthesize(context.Background(), "Bed 3. 140.", l)
		if err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if info, err := speech.InspectWAV(wav); err != nil || info.Seconds <= 0 {
			t.Fatalf("%s: %v %+v", l, err, info)
		}
	}
}
