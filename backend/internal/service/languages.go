package service

import (
	"slices"

	"pehli-saans/backend/internal/evaluation"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/speech/lang"
)

// LanguageSupport is one row of the language matrix [BFR-LNG-14].
type LanguageSupport struct {
	Locale string `json:"locale"`
	Name   string `json:"name"`
	Native string `json:"native"`
	Script string `json:"script"`
	RTL    bool   `json:"rtl"`
	// Interpretation: whether commands in this language are interpreted
	// (typed, and spoken with verification) [BFR-LNG-15].
	Interpretation bool `json:"interpretation"`
	// SpokenValidated: whether spoken commands passed the recorded-speech
	// release gate. When false, spoken values are read back digit by digit
	// and must be verified [BFR-LNG-16].
	SpokenValidated bool `json:"spokenValidated"`
	// Examples are commands the grammar is tested on, by kind: record, bp,
	// contractions, due, query, confirm, cancel.
	Examples map[string]string `json:"examples,omitempty"`
	// Grammar: "built-in" (Hindi, English), "front-end" (closed vocabulary,
	// gated) or "none".
	Grammar     string `json:"grammar"`
	NumberWords string `json:"numberWords"` // cldr, hand-written, digits-only
	// CatalogueReviewed is false until a native-speaking clinician signs off
	// the wording of read-backs and answers.
	CatalogueReviewed bool     `json:"catalogueReviewed"`
	ReadbackLocale    string   `json:"readbackLocale"`
	Recognisers       []string `json:"recognisers"`
	Voices            []string `json:"voices"`
}

// builtInExamples are Hindi and English commands from the HTTP and grammar tests.
var builtInExamples = map[string]map[string]string{
	"hi-IN": {"record": "Bed teen, dhadkan ek sau chalis", "bp": "Bed do, BP ek sau bees by assi",
		"contractions": "Bed ek, teen contraction das minute mein, chaalis second", "due": "Kiski dhadkan baaki hai?",
		"query": "Bed chaar ka haal?", "confirm": "Haan", "cancel": "Nahi"},
	"en-IN": {"record": "Bed 3 FHR 140", "bp": "Bed 2 BP 120 by 80",
		"contractions": "Bed 1 three contractions in 10 minutes, 40 seconds", "due": "Who is due?",
		"query": "Bed 4 status", "confirm": "Yes", "cancel": "No"},
}

// exampleCases maps example kinds to the scripted evaluation cases.
var exampleCases = map[string]string{"record": "fhr-140", "bp": "bp-120-80", "contractions": "contractions",
	"due": "due", "query": "bed-query", "confirm": "confirm", "cancel": "cancel"}

// examples returns tested commands for a locale: hand-checked for Hindi and
// English, and for the other languages the scripted release-gate cases,
// whose numbers come from the same CLDR spellings as the grammar.
func examples(locale string) map[string]string {
	if ex, ok := builtInExamples[locale]; ok {
		return ex
	}
	out := map[string]string{}
	for _, c := range evaluation.LanguageCases(locale) {
		for kind, id := range exampleCases {
			if c.ID == id {
				out[kind] = c.Text
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Languages reports support for every locale the backend knows.
func (app *Service) Languages() []LanguageSupport {
	status := app.voice.Status()
	engines := func(capability, locale string) []string {
		out := []string{}
		for _, p := range status.Providers {
			if p.Capability == capability && slices.Contains(p.Locales, locale) {
				out = append(out, p.Name)
			}
		}
		return out
	}
	var rows []LanguageSupport
	for _, l := range i18n.Locales() {
		c := i18n.Get(l)
		row := LanguageSupport{Locale: l, Name: c.Name, Native: c.Native, Script: c.Script, RTL: c.RTL,
			Interpretation: speech.TextLocale(l), SpokenValidated: speech.SupportedLocale(l), Examples: examples(l),
			CatalogueReviewed: c.Reviewed, ReadbackLocale: speech.ReadbackLocale(l),
			Recognisers: engines("stt", l), Voices: engines("tts", l), Grammar: "none", NumberWords: "none"}
		switch f := lang.Get(l); {
		case l == "hi-IN" || l == "en-IN":
			row.Grammar, row.NumberWords = "built-in", "hand-written"
		case f != nil:
			row.Grammar, row.NumberWords = "front-end", "digits-only"
			if f.HasNumberWords() {
				row.NumberWords = "cldr"
			}
		}
		rows = append(rows, row)
	}
	return rows
}
