// Package earcon makes the short tones that tell a user what happened
// without sight or words [BFR-ACC-05]: a rising pair for "saved", a falling
// pair for "cancelled", three quick beeps for an alert, a low buzz for an
// error and a soft blip for "listening". Tones are generated, not recorded,
// so they are identical everywhere and carry no licence.
package earcon

import (
	"math"
	"slices"

	"pehli-saans/backend/internal/speech"
)

const rate = 16000

type tone struct {
	freq    float64
	ms, gap int
}

var earcons = map[string][]tone{
	"confirmed": {{660, 90, 30}, {880, 120, 0}},
	"cancelled": {{880, 90, 30}, {440, 140, 0}},
	"alert":     {{1000, 100, 60}, {1000, 100, 60}, {1000, 100, 0}},
	"error":     {{220, 320, 0}},
	"listening": {{520, 70, 0}},
}

// Names lists the earcons.
func Names() []string {
	out := make([]string, 0, len(earcons))
	for n := range earcons {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// WAV renders an earcon, or false for an unknown name.
func WAV(name string) ([]byte, bool) {
	tones, ok := earcons[name]
	if !ok {
		return nil, false
	}
	var samples []int16
	for _, t := range tones {
		n := rate * t.ms / 1000
		fade := rate * 8 / 1000 // 8 ms ramps avoid clicks
		for i := range n {
			env := 1.0
			if i < fade {
				env = float64(i) / float64(fade)
			} else if n-i < fade {
				env = float64(n-i) / float64(fade)
			}
			samples = append(samples, int16(9000*env*math.Sin(2*math.Pi*t.freq*float64(i)/rate)))
		}
		samples = append(samples, make([]int16, rate*t.gap/1000)...)
	}
	return speech.EncodeWAV(samples, rate), true
}
