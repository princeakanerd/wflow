package speech

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/langid"
	"pehli-saans/backend/internal/speech/lang"
	"pehli-saans/backend/internal/ward"
)

// SupportedLocale reports whether spoken commands in the locale are
// validated: Hindi and English always; another language once its front-end
// has passed the recorded-speech release gate and is enabled [BFR-LNG-05].
func SupportedLocale(locale string) bool {
	if locale == "hi-IN" || locale == "en-IN" {
		return true
	}
	f := lang.Get(locale)
	return f != nil && f.Enabled
}

// TextLocale reports whether the command grammar interprets the locale at
// all: Hindi, English and every language with a front-end [BFR-LNG-15].
// Typed text is exact on every scripted case in all of them
// (internal/evaluation); the release gate measures something else, the
// recogniser's accuracy on audio. Spoken commands in a language that has
// not passed it are still interpreted, but every value must be verified
// (see Options.Unvalidated).
func TextLocale(locale string) bool {
	return locale == "hi-IN" || locale == "en-IN" || lang.Get(locale) != nil
}

// Auto asks for the language to be detected [BFR-LNG-10].
const Auto = "auto"

// ValidLanguage accepts an interpretable locale or Auto.
func ValidLanguage(locale string) bool { return locale == Auto || TextLocale(locale) }

// KnownLocales lists every locale with a catalogue or front-end, enabled or not.
func KnownLocales() []string { return i18n.Locales() }

// ResolveLanguage picks the locale to interpret a transcript in. A
// requested locale is kept. For Auto, the recogniser's detected language is
// used when it is enabled, else the text detector's confident guess, else
// fallback. A model's guess between languages that share a script (Hindi,
// Marathi, Nepali; Bengali, Assamese; Urdu, Sindhi) never overrides the
// fallback, the nurse's own language, when that language reads the text as a
// command: close languages share most words, and the nurse knows what she
// wrote. The detection is returned for the response.
func ResolveLanguage(requested, recognised, transcript, fallback string) (string, langid.Result) {
	if requested != Auto {
		return requested, langid.Result{Locale: requested, Confidence: 1, Method: "requested"}
	}
	if recognised != "" && recognised != Auto && TextLocale(recognised) {
		return recognised, langid.Result{Locale: recognised, Confidence: 1, Method: "recogniser"}
	}
	r := langid.Detect(transcript)
	if r.Locale != "" && !r.Uncertain && TextLocale(r.Locale) {
		if r.Method == "model" && r.Locale != fallback && r.Script != "Latn" &&
			slices.Contains(langid.Candidates(transcript), fallback) &&
			decisive(InterpretLocale(transcript, fallback, ward.Instant{}, Options{})) {
			r.Method += "+kept"
			return fallback, r
		}
		return r.Locale, r
	}
	r.Method += "+fallback"
	return fallback, r
}

// decisive reports whether a command was understood rather than asked again
// or ignored.
func decisive(c Command) bool { return c.Intent != "other" && c.Intent != "clarify" }

// InterpretationLocales lists the locales TextLocale accepts.
func InterpretationLocales() []string {
	out := []string{"en-IN", "hi-IN"}
	for _, l := range lang.Locales() {
		if TextLocale(l) {
			out = append(out, l)
		}
	}
	slices.Sort(out)
	return out
}

// ReadbackLocale is the language read-backs and answers are spoken in: the
// locale itself when it has a catalogue (internal/i18n), otherwise the
// nearest language with one.
func ReadbackLocale(locale string) string {
	if i18n.Has(locale) {
		return locale
	}
	switch locale {
	case "mr-IN", "bn-IN":
		return "hi-IN"
	case "ta-IN":
		return "en-IN"
	}
	return locale
}

// InterpretLocale interprets a transcript in its language. Marathi, Bengali
// and Tamil pass through their closed-vocabulary front-end into the same
// grammar; the utterance classifier, trained on Hindi and English only, is
// not consulted for them [BFR-LNG-04].
func InterpretLocale(raw, locale string, captured ward.Instant, opts Options) Command {
	if f := lang.Get(locale); f != nil {
		// "The baby's heartbeat" in Hindi wording reaches other Devanagari
		// front-ends too, when a Hindi sentence is detected as Marathi or
		// Nepali; it is the fetal heart rate in any of them.
		text, _ := f.Canonical(rxBabyHeartDeva.ReplaceAllString(raw, "धड़कन"))
		cmd := interpret(text, captured, opts, nil)
		// Evidence quotes what the nurse said, not the canonical form the
		// front-end produced; the proposal checks it against the transcript.
		said := strings.TrimSpace(raw)
		for i := range cmd.Entries {
			for j := range cmd.Entries[i].Observations {
				if cmd.Entries[i].Observations[j].Evidence != nil {
					cmd.Entries[i].Observations[j].Evidence = &said
				}
			}
		}
		return cmd
	}
	return InterpretWith(raw, captured, opts)
}

var rxBabyHeartDeva = regexp.MustCompile(`(?:बच्चे|बच्चा|बच्चें)\s+(?:की|का|के)\s+(?:धड़कन|धड़कन|धडकन)`)

var rxSpokenNumber = regexp.MustCompile(`\d+(?:\.\d+)?`)

// SpokenNumbers lists the numbers in what was said, after number words in
// the given language (and Hinglish) become digits. A value a language model
// reports is accepted only if it is among them [BFR-LNG-21].
func SpokenNumbers(raw, locale string) []float64 {
	texts := []string{raw}
	if f := lang.Get(locale); f != nil {
		if t, _ := f.Canonical(raw); t != "" {
			texts = append(texts, t)
		}
	}
	var out []float64
	for _, t := range texts {
		n, _ := normalizeDetailed(t)
		for _, m := range rxSpokenNumber.FindAllString(n, -1) {
			if v, err := strconv.ParseFloat(m, 64); err == nil {
				out = append(out, v)
			}
		}
	}
	return out
}

// SpokenNumbersAny lists the numbers in what was said under every
// language's number words, for when the detected language may be wrong
// (Marathi read as Hindi, Odia read as Bengali).
func SpokenNumbersAny(raw string) []float64 {
	out := SpokenNumbers(raw, "")
	for _, l := range lang.Locales() {
		out = append(out, SpokenNumbers(raw, l)...)
	}
	return out
}
