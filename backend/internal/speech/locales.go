package speech

import (
	"slices"

	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/langid"
	"pehli-saans/backend/internal/speech/lang"
	"pehli-saans/backend/internal/ward"
)

// SupportedLocale reports whether the command grammar can interpret the
// locale: Hindi and English always; Marathi, Bengali and Tamil once their
// front-end has passed the speech harness and is enabled [BFR-LNG-05].
func SupportedLocale(locale string) bool {
	if locale == "hi-IN" || locale == "en-IN" {
		return true
	}
	f := lang.Get(locale)
	return f != nil && f.Enabled
}

// Auto asks for the language to be detected [BFR-LNG-10].
const Auto = "auto"

// ValidLanguage accepts an interpretable locale or Auto.
func ValidLanguage(locale string) bool { return locale == Auto || SupportedLocale(locale) }

// KnownLocales lists every locale with a catalogue or front-end, enabled or not.
func KnownLocales() []string { return i18n.Locales() }

// ResolveLanguage picks the locale to interpret a transcript in. A
// requested locale is kept. For Auto, the recogniser's detected language is
// used when it is enabled, else the text detector's confident guess, else
// fallback. The detection is returned for the response.
func ResolveLanguage(requested, recognised, transcript, fallback string) (string, langid.Result) {
	if requested != Auto {
		return requested, langid.Result{Locale: requested, Confidence: 1, Method: "requested"}
	}
	if recognised != "" && recognised != Auto && SupportedLocale(recognised) {
		return recognised, langid.Result{Locale: recognised, Confidence: 1, Method: "recogniser"}
	}
	r := langid.Detect(transcript)
	if r.Locale != "" && !r.Uncertain && SupportedLocale(r.Locale) {
		return r.Locale, r
	}
	r.Method += "+fallback"
	return fallback, r
}

// InterpretationLocales lists the locales SupportedLocale accepts.
func InterpretationLocales() []string {
	out := []string{"en-IN", "hi-IN"}
	for _, l := range lang.Locales() {
		if SupportedLocale(l) {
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
		text, _ := f.Canonical(raw)
		return interpret(text, captured, opts, nil)
	}
	return InterpretWith(raw, captured, opts)
}
