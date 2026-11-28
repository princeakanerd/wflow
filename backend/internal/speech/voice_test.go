package speech

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode"
)

// A biasing prompt must never be able to supply a value: measured on whisper
// large-v3-turbo, a prompt containing an example measurement replaced the
// spoken bed number with the prompt's text.
func TestVocabularyPromptsContainNoNumbers(t *testing.T) {
	for _, locale := range []string{"hi-IN", "en-IN"} {
		prompt := VocabularyPrompt(locale)
		if prompt == "" {
			t.Fatalf("%s has no vocabulary prompt", locale)
		}
		if strings.ContainsFunc(prompt, unicode.IsDigit) {
			t.Fatalf("%s prompt contains digits: %q", locale, prompt)
		}
		for _, word := range strings.FieldsFunc(normalizeSpeech(prompt), func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsPunct(r)
		}) {
			if _, isNumber := wordNumber(word); isNumber {
				t.Fatalf("%s prompt contains the number word %q", locale, word)
			}
		}
	}
}

func TestParseVerboseJSON(t *testing.T) {
	r, err := ParseVerboseJSON([]byte(`{"text":" बेड तीन ","language":"hindi","duration":3,
		"segments":[{"start":0,"end":1,"avg_logprob":-0.1,"no_speech_prob":0.01},
		            {"start":1,"end":3,"avg_logprob":-0.4,"no_speech_prob":0.2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != "बेड तीन" || r.Language != "hi" || r.AllSilent || *r.NoSpeechProbability != 0.2 {
		t.Fatalf("unexpected parse: %+v", r)
	}
	// exp((−0.1×1 + −0.4×2)/3) = exp(−0.3)
	if c := *r.Confidence; c < 0.7407 || c > 0.7409 {
		t.Fatalf("confidence %v", c)
	}
	silent, _ := ParseVerboseJSON([]byte(`{"text":"Thank you.","segments":[{"start":0,"end":2,"no_speech_prob":0.93}]}`))
	if !silent.AllSilent {
		t.Fatal("hallucinated text over silence must be flagged")
	}
	bare, _ := ParseVerboseJSON([]byte(`{"text":"bed 3"}`))
	if bare.Confidence != nil || bare.AllSilent {
		t.Fatal("missing segments must mean unknown confidence, not high confidence")
	}
	if _, err := ParseVerboseJSON([]byte(`{`)); err == nil {
		t.Fatal("accepted malformed JSON")
	}
}

func TestLocaleHelpers(t *testing.T) {
	if ISOLanguage("hi-IN") != "hi" || ISOLanguage("en") != "en" {
		t.Fatal("ISO conversion")
	}
	if LocaleFor("hi-IN", "hi") != "hi-IN" || LocaleFor("hi-IN", "en") != "en-IN" || LocaleFor("auto", "marathi") != "mr-IN" || LocaleFor("hi-IN", "fr") != "fr" || LocaleFor("en-IN", "") != "en-IN" {
		t.Fatal("locale mapping")
	}
}

func wav(dataBytes int, declared uint32) []byte {
	b := make([]byte, 44+dataBytes)
	copy(b, "RIFF")
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 16000)
	binary.LittleEndian.PutUint32(b[28:], 32000)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], declared)
	return b
}

func TestInspectWAV(t *testing.T) {
	info, err := InspectWAV(wav(64000, 64000))
	if err != nil || info.Seconds != 2 || info.SampleRate != 16000 || info.Channels != 1 || info.Bits != 16 {
		t.Fatalf("%+v %v", info, err)
	}
	// A forged size cannot make the payload look longer or shorter than it is.
	info, err = InspectWAV(wav(32000, 0xFFFFFFFF))
	if err != nil || info.Seconds != 1 {
		t.Fatalf("forged size: %+v %v", info, err)
	}
	for _, bad := range [][]byte{nil, []byte("RIFFxxxxWAVE"), []byte("not audio at all, definitely")} {
		if _, err := InspectWAV(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestRepairWAVSizes(t *testing.T) {
	b := wav(32000, 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(b[4:], 0xFFFFFFFF)
	fixed := RepairWAVSizes(b)
	if binary.LittleEndian.Uint32(fixed[4:]) != uint32(len(b)-8) || binary.LittleEndian.Uint32(fixed[40:]) != 32000 {
		t.Fatal("sizes not repaired")
	}
	if got := RepairWAVSizes([]byte("short")); string(got) != "short" {
		t.Fatal("non-WAV input must be returned unchanged")
	}
}

func TestResolveLanguage(t *testing.T) {
	if l, r := ResolveLanguage("en-IN", "", "बेड तीन", "hi-IN"); l != "en-IN" || r.Method != "requested" {
		t.Fatal("a requested language is kept")
	}
	if l, r := ResolveLanguage(Auto, "en-IN", "anything", "hi-IN"); l != "en-IN" || r.Method != "recogniser" {
		t.Fatal("the recogniser's detection wins")
	}
	if l, _ := ResolveLanguage(Auto, "", "Bed three FHR one forty", "hi-IN"); l != "en-IN" {
		t.Fatalf("text detection: %s", l)
	}
	// Every language with a grammar is kept, gated or not [BFR-LNG-15]; an
	// ungated one is verified value by value instead of being ignored.
	if l, r := ResolveLanguage(Auto, "ta-IN", "பெட் மூன்று", "hi-IN"); l != "ta-IN" || r.Method != "recogniser" {
		t.Fatalf("detected Tamil is kept: %s %+v", l, r)
	}
	if l, r := ResolveLanguage(Auto, "", "পেট তিন", "hi-IN"); l != "bn-IN" || r.Method != "model" && r.Method != "script" {
		t.Fatalf("Bengali script detection: %s %+v", l, r)
	}
	if l, _ := ResolveLanguage(Auto, "", "....", "ta-IN"); l != "ta-IN" {
		t.Fatalf("no script falls back to the nurse's language: %s", l)
	}
}
