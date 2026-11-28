// Package langid identifies the language of a transcript or typed note so a
// nurse never has to choose one first [BFR-LNG-10]. The script decides most
// languages outright; a small model trained locally (cmd/train-langid)
// separates only the languages that share a script: Hindi, Marathi and
// Nepali (Devanagari), Bengali and Assamese (Bengali script), Urdu and
// Sindhi (Perso-Arabic), and English and romanised Hindi (Latin).
package langid

import (
	_ "embed"
	"errors"
	"strings"
	"sync"
	"unicode"

	"pehli-saans/backend/internal/nlu"
)

//go:embed model/langid.bin
var weights []byte

//go:embed model/langid.json
var meta []byte

// MinConfidence is the probability below which a same-script guess is
// reported as uncertain.
const MinConfidence = 0.75

// Result is a detection.
type Result struct {
	Locale     string  `json:"locale"`
	Confidence float64 `json:"confidence"`
	// Method is "script" when the script alone decided, "letter" when a
	// letter unique to one language did (Assamese ৰ, ৱ), "model" when the
	// trained model chose among same-script languages, "none" for no text.
	Method string `json:"method"`
	Script string `json:"script"`
	// Uncertain is true when the model's choice fell below MinConfidence.
	Uncertain bool `json:"uncertain,omitempty"`
}

type script struct {
	name       string
	lo, hi     rune
	candidates []string
}

// Scripts maps Unicode blocks to the locales written in them.
var scripts = []script{
	{"Deva", 0x0900, 0x097F, []string{"hi-IN", "mr-IN", "ne-IN"}},
	{"Beng", 0x0980, 0x09FF, []string{"bn-IN", "as-IN"}},
	{"Guru", 0x0A00, 0x0A7F, []string{"pa-IN"}},
	{"Gujr", 0x0A80, 0x0AFF, []string{"gu-IN"}},
	{"Orya", 0x0B00, 0x0B7F, []string{"or-IN"}},
	{"Taml", 0x0B80, 0x0BFF, []string{"ta-IN"}},
	{"Telu", 0x0C00, 0x0C7F, []string{"te-IN"}},
	{"Knda", 0x0C80, 0x0CFF, []string{"kn-IN"}},
	{"Mlym", 0x0D00, 0x0D7F, []string{"ml-IN"}},
	{"Arab", 0x0600, 0x06FF, []string{"ur-IN", "sd-IN"}},
}

var latin = script{"Latn", 'a', 'z', []string{"en-IN", "hi-IN"}}

// Letters unique to Sindhi or to Urdu within the Perso-Arabic script.
const (
	sindhiLetters = "ڪٻڄڃڳٽٿڊڏڌڙڦڻڀڇڍ۽"
	urduLetters   = "ٹڈڑےں"
)

// Candidates lists the locales written in the script most of text is in.
func Candidates(text string) []string {
	if s, ok := Dominant(text); ok {
		return s.candidates
	}
	return nil
}

// Dominant returns the script most letters are written in.
func Dominant(text string) (script, bool) {
	counts := map[int]int{}
	latinCount := 0
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsMark(r) {
			continue
		}
		if r < 0x0250 {
			latinCount++
			continue
		}
		for i, s := range scripts {
			if r >= s.lo && r <= s.hi {
				counts[i]++
				break
			}
		}
	}
	best, bestN := -1, latinCount
	for i, n := range counts {
		if n > bestN || n == bestN && best >= 0 && i < best {
			best, bestN = i, n
		}
	}
	switch {
	case bestN == 0:
		return script{}, false
	case best < 0:
		return latin, true
	}
	return scripts[best], true
}

var (
	once   sync.Once
	model  *nlu.Model
	errMod error
)

func loadModel() (*nlu.Model, error) {
	once.Do(func() {
		if len(weights) == 0 {
			errMod = errors.New("no embedded language model; run make train-langid")
			return
		}
		model, errMod = nlu.Decode(weights, meta)
	})
	return model, errMod
}

// Detect identifies the language of text with the embedded model.
func Detect(text string) Result {
	m, _ := loadModel()
	return DetectWith(m, text)
}

// DetectWith identifies the language of text with a given model; nil
// leaves same-script choices uncertain.
func DetectWith(m *nlu.Model, text string) Result {
	s, ok := Dominant(text)
	if !ok {
		return Result{Locale: "", Method: "none"}
	}
	if s.name == "Beng" && strings.ContainsAny(text, "ৰৱ") {
		// ৰ and ৱ exist only in Assamese; Bengali writes র and ব.
		return Result{Locale: "as-IN", Confidence: 1, Method: "letter", Script: s.name}
	}
	if s.name == "Arab" {
		// Sindhi has letters Urdu never writes (ڪ ٻ ڄ ڃ ڳ ٽ ٿ ڊ ڏ ڌ ڙ ڦ ڻ ڀ ڇ ڍ ۽),
		// and Urdu has letters Sindhi never writes (ٹ ڈ ڑ ے ں).
		if strings.ContainsAny(text, sindhiLetters) {
			return Result{Locale: "sd-IN", Confidence: 1, Method: "letter", Script: s.name}
		}
		if strings.ContainsAny(text, urduLetters) {
			return Result{Locale: "ur-IN", Confidence: 1, Method: "letter", Script: s.name}
		}
	}
	if len(s.candidates) == 1 {
		return Result{Locale: s.candidates[0], Confidence: 1, Method: "script", Script: s.name}
	}
	if m == nil {
		return Result{Locale: s.candidates[0], Confidence: 0.5, Method: "script", Script: s.name, Uncertain: true}
	}
	p := m.Predict(text)
	// Renormalise over the languages written in this script.
	total, best, bestP := 0.0, s.candidates[0], -1.0
	for _, c := range s.candidates {
		total += p.All[c]
		if p.All[c] > bestP {
			best, bestP = c, p.All[c]
		}
	}
	conf := 0.5
	if total > 0 {
		conf = bestP / total
	}
	return Result{Locale: best, Confidence: conf, Method: "model", Script: s.name, Uncertain: conf < MinConfidence}
}
