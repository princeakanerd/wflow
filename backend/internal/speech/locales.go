package speech

import (
	"slices"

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

// ReadbackLocale is the language read-backs and answers are spoken in.
// Templates exist for Hindi and English only, so Marathi and Bengali hear
// Hindi and Tamil hears English.
func ReadbackLocale(locale string) string {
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
