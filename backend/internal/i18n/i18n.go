// Package i18n holds every user-facing sentence the backend speaks or
// shows, one embedded JSON catalogue per language, so native-speaking
// reviewers can correct wording without touching Go [BFR-LNG-09].
//
// Templates use fmt verbs. A test checks that every catalogue has every key
// and the same verbs as English, so a translation cannot silently drop or
// mistype a value. Catalogues not yet reviewed by a native speaker say so
// (Reviewed false) and the API reports it.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"pehli-saans/backend/internal/speech/lang"
)

//go:embed locales/*.json
var files embed.FS

// Catalog is one language's wording.
type Catalog struct {
	Locale   string `json:"locale"`
	Name     string `json:"name"`   // English name
	Native   string `json:"native"` // name in its own script
	Script   string `json:"script"` // ISO 15924
	RTL      bool   `json:"rtl,omitempty"`
	Reviewed bool   `json:"reviewed"`
	// Sentence separates sentences; End closes the last one.
	Sentence string `json:"sentence"`
	End      string `json:"end"`
	// Comma separates items in a list: ", " unless set (Urdu and Sindhi
	// write the Arabic comma "، ").
	Comma  string `json:"comma,omitempty"`
	BPJoin string `json:"bpJoin"`

	Labels     map[string]string `json:"labels"`     // read-back field names
	Units      map[string]string `json:"units"`      // present with "" means "say no unit"
	Liquor     map[string]string `json:"liquor"`     // liquor values; missing keys are spoken raw
	Stages     map[string]string `json:"stages"`     // stage transitions in read-backs
	StageShort map[string]string `json:"stageShort"` // stage names in bed summaries
	Fields     map[string]string `json:"fields"`     // short field names in answers
	Alerts     map[string]string `json:"alerts"`
	Values     map[string]string `json:"values"` // coded values: firm, soft, started
	// Counselling holds spoken scripts for mothers and families; Phrases the
	// interpreter phrasebook [BFR-PAT-01, BFR-INT-01].
	Counselling map[string]string `json:"counselling"`
	Phrases     map[string]string `json:"phrases"`
	Digits      []string          `json:"digits"`
	Messages    map[string]string `json:"messages"`
	// FollowUp holds the postpartum check-in sent to the mother after
	// discharge: greeting, danger-sign questions, replies [BFR-FUP-02].
	FollowUp map[string]string `json:"followup"`
	// PendingReview lists keys ("section.key") added to a reviewed
	// catalogue that a native-speaking clinician has not yet signed off.
	PendingReview []string `json:"pendingReview,omitempty"`
}

var (
	catalogs = map[string]*Catalog{}
	english  *Catalog
)

func init() {
	entries, err := files.ReadDir("locales")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		raw, err := files.ReadFile(path.Join("locales", e.Name()))
		if err != nil {
			panic(err)
		}
		c := new(Catalog)
		if err := json.Unmarshal(raw, c); err != nil {
			panic(fmt.Sprintf("i18n %s: %v", e.Name(), err)) // embedded data: a programming error
		}
		if len(c.Digits) == 0 {
			// Digit words come from Unicode CLDR rather than being typed.
			for d := range 10 {
				w, ok := lang.Spell(c.Locale, d)
				if !ok {
					break
				}
				c.Digits = append(c.Digits, w)
			}
		}
		catalogs[c.Locale] = c
	}
	english = catalogs["en-IN"]
}

// Get returns a locale's catalogue, or English when there is none.
func Get(locale string) *Catalog {
	if c, ok := catalogs[locale]; ok {
		return c
	}
	return english
}

// Has reports whether a catalogue exists for locale.
func Has(locale string) bool { _, ok := catalogs[locale]; return ok }

// Locales lists every catalogue, sorted.
func Locales() []string {
	out := make([]string, 0, len(catalogs))
	for l := range catalogs {
		out = append(out, l)
	}
	slices.Sort(out)
	return out
}

// English returns the English catalogue.
func English() *Catalog { return english }

func lookup(m, fallback map[string]string, key string) string {
	if v, ok := m[key]; ok {
		return v
	}
	return fallback[key]
}

// Msg formats a message, falling back to English for a missing key.
func (c *Catalog) Msg(key string, args ...any) string {
	return fmt.Sprintf(lookup(c.Messages, english.Messages, key), args...)
}

// FollowUpText formats a postpartum follow-up text, falling back to English.
func (c *Catalog) FollowUpText(key string, args ...any) string {
	return fmt.Sprintf(lookup(c.FollowUp, english.FollowUp, key), args...)
}

// Label returns a read-back field name.
func (c *Catalog) Label(field string) string { return lookup(c.Labels, english.Labels, field) }

// Field returns a short field name for answers.
func (c *Catalog) Field(field string) string { return lookup(c.Fields, english.Fields, field) }

// Alert names an alert code.
func (c *Catalog) Alert(code string) string { return lookup(c.Alerts, english.Alerts, code) }

// Stage names a stage transition.
func (c *Catalog) Stage(stage string) string { return lookup(c.Stages, english.Stages, stage) }

// StageName names the current stage in a summary.
func (c *Catalog) StageName(stage string) string {
	return lookup(c.StageShort, english.StageShort, stage)
}

// Unit speaks a unit. A key present with "" means the label already says
// it; a missing key is spoken as written.
func (c *Catalog) Unit(unit string) string {
	if v, ok := c.Units[unit]; ok {
		return v
	}
	return unit
}

// LiquorValue speaks a liquor code.
func (c *Catalog) LiquorValue(code string) string {
	if v, ok := c.Liquor[code]; ok {
		return v
	}
	return strings.ReplaceAll(code, "_", " ")
}

// Value speaks a coded value such as "firm" or "started".
func (c *Catalog) Value(code string) string {
	if v, ok := c.Values[code]; ok {
		return v
	}
	return lookup(nil, english.Values, code)
}

// Digit speaks one digit.
func (c *Catalog) Digit(d int) string {
	if d >= 0 && d < len(c.Digits) {
		return c.Digits[d]
	}
	return english.Digits[d]
}

// ListSep separates items in a list.
func (c *Catalog) ListSep() string {
	if c.Comma != "" {
		return c.Comma
	}
	return ", "
}

// Join joins sentences and closes the last one.
func (c *Catalog) Join(sentences []string) string {
	return strings.Join(sentences, c.Sentence) + c.End
}

// Each calls f for every catalogue and collects the results by locale.
func Each(f func(*Catalog) string) map[string]string {
	out := make(map[string]string, len(catalogs))
	for l, c := range catalogs {
		out[l] = f(c)
	}
	return out
}
