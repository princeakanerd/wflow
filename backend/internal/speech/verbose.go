package speech

import (
	"encoding/json"
	"math"
	"strings"
)

// verboseJSON is the transcription shape shared by whisper.cpp's server and
// OpenAI-compatible endpoints when response_format=verbose_json.
type verboseJSON struct {
	Text     string  `json:"text"`
	Language string  `json:"language"`
	Duration float64 `json:"duration"`
	Segments []struct {
		Start        float64  `json:"start"`
		End          float64  `json:"end"`
		AvgLogprob   *float64 `json:"avg_logprob"`
		NoSpeechProb *float64 `json:"no_speech_prob"`
	} `json:"segments"`
}

// VerboseResult is the provider-neutral content of a verbose_json response.
type VerboseResult struct {
	Text                string
	Language            string
	Duration            *float64
	Confidence          *float64 // exp of the duration-weighted mean avg_logprob
	NoSpeechProbability *float64 // highest per-segment value
	AllSilent           bool     // every segment says no speech
}

// silenceThreshold above which a segment is treated as non-speech. Whisper
// is known to emit plausible text for silence, so such output is rejected
// rather than interpreted.
const silenceThreshold = 0.6

// ParseVerboseJSON decodes and summarises a verbose_json transcription.
func ParseVerboseJSON(data []byte) (VerboseResult, error) {
	var v verboseJSON
	if err := json.Unmarshal(data, &v); err != nil {
		return VerboseResult{}, err
	}
	r := VerboseResult{Text: strings.TrimSpace(v.Text), Language: normalizeLanguageName(v.Language)}
	if v.Duration > 0 {
		d := v.Duration
		r.Duration = &d
	}
	var weighted, total float64
	silent := len(v.Segments) > 0
	for _, s := range v.Segments {
		if s.NoSpeechProb != nil {
			p := *s.NoSpeechProb
			if r.NoSpeechProbability == nil || p > *r.NoSpeechProbability {
				r.NoSpeechProbability = &p
			}
			silent = silent && p >= silenceThreshold
		} else {
			silent = false
		}
		if s.AvgLogprob != nil && !math.IsNaN(*s.AvgLogprob) {
			w := math.Max(s.End-s.Start, 0.01)
			weighted += *s.AvgLogprob * w
			total += w
		}
	}
	if total > 0 {
		c := math.Exp(weighted / total)
		r.Confidence = &c
	}
	r.AllSilent = silent
	return r, nil
}

var languageNames = map[string]string{"hindi": "hi", "english": "en", "marathi": "mr", "bengali": "bn", "tamil": "ta"}

func normalizeLanguageName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if code, ok := languageNames[name]; ok {
		return code
	}
	return name
}

// LocaleFor converts a detected language back to the requested locale when
// they agree, and otherwise reports the detected ISO code.
func LocaleFor(requested, detected string) string {
	if detected == "" || detected == ISOLanguage(requested) {
		return requested
	}
	if l := LocaleFromISO(detected); l != "" {
		return l
	}
	return detected
}

// LocaleFromISO maps a recogniser's language code ("mr", or Whisper's
// "marathi") to a locale this backend knows, or "".
func LocaleFromISO(code string) string {
	code = strings.ToLower(code)
	if l, ok := isoNames[code]; ok {
		code = l
	}
	for _, l := range KnownLocales() {
		if ISOLanguage(l) == code {
			return l
		}
	}
	return ""
}

var isoNames = map[string]string{"hindi": "hi", "english": "en", "marathi": "mr", "bengali": "bn", "tamil": "ta", "telugu": "te",
	"gujarati": "gu", "kannada": "kn", "malayalam": "ml", "punjabi": "pa", "panjabi": "pa", "odia": "or", "oriya": "or",
	"urdu": "ur", "assamese": "as"}
