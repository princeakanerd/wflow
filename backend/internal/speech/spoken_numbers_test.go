package speech

import (
	"slices"
	"testing"
)

func TestSpokenNumbers(t *testing.T) {
	for _, c := range []struct {
		said, locale string
		want         float64
	}{
		{"heartrate 140, bed 3", "en-IN", 140},
		{"dhadkan ek sau chalis", "hi-IN", 140},
		{"बच्चे की धड़कन एक सौ तीस", "hi-IN", 130},
		{"BP 120 by 80", "en-IN", 80},
	} {
		if got := SpokenNumbers(c.said, c.locale); !slices.Contains(got, c.want) {
			t.Errorf("%q: %v lacks %v", c.said, got, c.want)
		}
	}
}

func TestSpokenNumbersAnyLanguage(t *testing.T) {
	for _, s := range []string{"बेड तीन, ठोके एकशे चाळीस", "ବେଡ୍ ତିନି, ହୃଦସ୍ପନ୍ଦନ ଶହେ ଚାଳିଶ", "ਬੈੱਡ ਤਿੰਨ, ਧੜਕਣ ਇੱਕ ਸੌ ਚਾਲੀ"} {
		if got := SpokenNumbersAny(s); !slices.Contains(got, 140) {
			t.Errorf("%q: %v lacks 140", s, got)
		}
	}
}
