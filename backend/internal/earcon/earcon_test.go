package earcon

import (
	"testing"

	"pehli-saans/backend/internal/speech"
)

func TestEarcons(t *testing.T) {
	for _, n := range Names() {
		wav, ok := WAV(n)
		info, err := speech.InspectWAV(wav)
		if !ok || err != nil || info.Seconds < 0.05 || info.Seconds > 0.6 {
			t.Fatalf("%s: %v %+v", n, err, info)
		}
	}
	if _, ok := WAV("fanfare"); ok {
		t.Fatal("unknown earcon")
	}
}
