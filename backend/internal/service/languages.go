package service

import (
	"slices"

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
	// Interpretation: whether commands in this language are accepted now.
	Interpretation bool `json:"interpretation"`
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
			Interpretation: speech.SupportedLocale(l), CatalogueReviewed: c.Reviewed, ReadbackLocale: speech.ReadbackLocale(l),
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
