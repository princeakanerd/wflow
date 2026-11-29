package lang

import (
	"regexp"
	"strings"
	"testing"
)

var reASCIIAlphaNum = regexp.MustCompile(`[A-Za-z0-9]`)

func TestPrepareSpeechHindiAndGujarati(t *testing.T) {
	guIn := "બેડ 1, Sunita, . ગર્ભાશયનું મુખ 5 સેન્ટીમીટર, પહેલી વાર 08:00 વાગ્યે નોંધાયું, 266 કલાક 40 મિનિટ પહેલાં; છેલ્લી તપાસ 08:00. ધબકારા 136."
	guOut := PrepareSpeech(guIn, "gu-IN")
	if reASCIIAlphaNum.MatchString(guOut) {
		t.Fatalf("Gujarati TTS output still contains ASCII letters or digits: %q", guOut)
	}
	for _, want := range []string{"સુનીતા", "પાંચ", "આઠ", "ચાલીસ"} {
		if !strings.Contains(guOut, want) {
			t.Errorf("Gujarati output missing %q: %q", want, guOut)
		}
	}
	if strings.Contains(guOut, ", .") {
		t.Errorf("stray comma before period not cleaned: %q", guOut)
	}

	hiIn := "बेड 3, Meena, पहला चरण। धड़कन 140, BP 120/80, तापमान 37.5 °C, समय 10:40 IST।"
	hiOut := PrepareSpeech(hiIn, "hi-IN")
	if reASCIIAlphaNum.MatchString(hiOut) {
		t.Fatalf("Hindi TTS output still contains ASCII letters or digits: %q", hiOut)
	}
	for _, want := range []string{"तीन", "मीना", "एक सौ चालीस", "बी पी", "एक सौ बीस और अस्सी", "दशमलव", "डिग्री सेल्सियस", "दस चालीस", "आई एस टी"} {
		if !strings.Contains(hiOut, want) {
			t.Errorf("Hindi output missing %q: %q", want, hiOut)
		}
	}
}

func TestPrepareSpeechEnglishUnchanged(t *testing.T) {
	in := "Bed 3, Meena. FHR 140 bpm, BP 120/80, temp 37.5 °C at 10:40 IST."
	if got := PrepareSpeech(in, "en-IN"); got != in {
		t.Fatalf("English should be unchanged:\n got: %q\nwant: %q", got, in)
	}
}

func TestPrepareSpeechAllIndianLocalesLeaveNoASCII(t *testing.T) {
	sample := "Bed 2, Rukhsana, Pooja, Nandini. FHR 132 bpm, BP 120/80, 37.5 °C, 09:30, 2026."
	locales := []string{
		"hi-IN", "gu-IN", "mr-IN", "ne-IN", "bn-IN", "as-IN",
		"ta-IN", "te-IN", "kn-IN", "ml-IN", "pa-IN", "or-IN",
		"ur-IN", "sd-IN",
	}
	for _, loc := range locales {
		out := PrepareSpeech(sample, loc)
		if strings.TrimSpace(out) == "" {
			t.Errorf("%s produced empty output", loc)
			continue
		}
		if reASCIIAlphaNum.MatchString(out) {
			t.Errorf("%s still contains ASCII letters/digits: %q", loc, out)
		}
		t.Logf("%s => %s", loc, out)
	}
}
