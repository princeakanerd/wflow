package ward

import (
	"fmt"
	"strings"
	"time"

	"pehli-saans/backend/internal/i18n"
)

func describe(r Reading, c *i18n.Catalog) string {
	unit := ""
	if r.Unit != nil {
		unit = c.Unit(*r.Unit)
	}
	value := fmt.Sprint(r.Value)
	switch r.Field {
	case "liquor":
		value = c.LiquorValue(value)
	case "uterine_tone", "breastfeeding", "skin_to_skin":
		value = c.Value(value)
	}
	if r.Field == "bp" {
		sys, dia, _ := bloodPressure(r.Value)
		value = fmt.Sprintf("%g%s%g", sys, c.BPJoin, dia)
	}
	return strings.TrimSpace(c.Label(r.Field) + " " + strings.ReplaceAll(value, "_", " ") + " " + unit)
}

type ReadbackLine struct {
	Bed  int    `json:"bed"`
	Text string `json:"text"`
}

// Readback speaks a proposal in a language. Every catalogue language is
// supported; wording comes from internal/i18n.
func Readback(p *Proposal, lang string) []ReadbackLine {
	c := i18n.Get(lang)
	lines := []ReadbackLine{}
	for _, entry := range p.Entries {
		var details []string
		flagged := false
		for _, a := range p.Ambiguities {
			flagged = flagged || a.Bed == entry.Bed
		}
		switch p.Kind {
		case "record":
			for _, r := range entry.Readings {
				details = append(details, describe(r, c))
				for _, a := range p.Ambiguities {
					if a.Bed == entry.Bed && a.Field == r.Field && a.Code == "CONFUSABLE_NUMBER" {
						if phrase := verifyPhrase(r, a, c); phrase != "" {
							details = append(details, phrase)
						}
					}
				}
			}
			for _, a := range p.Ambiguities {
				if a.Bed == entry.Bed && (a.Code == "LOW_CONFIDENCE" || a.Code == "CONFIDENCE_UNKNOWN" || a.Code == "UNVALIDATED_LANGUAGE") {
					details = append(details, c.Msg("unclear"))
					break
				}
			}
			if entry.Retrospective && entry.ObservedAt != nil {
				details = append(details, spokenTime(*entry.ObservedAt))
			}
		case "amend", "void":
			r := entry.OriginalReading
			action := c.Msg("void")
			if entry.Reading != nil {
				r, action = entry.Reading, c.Msg("amend")
			}
			details = append(details, action)
			if r != nil {
				details = append(details, describe(*r, c))
			}
			if entry.ObservedAt != nil {
				details = append(details, spokenTime(*entry.ObservedAt))
			}
		case "stage":
			change := entry.Transition
			details = append(details, c.Stage(change.Stage))
			if change.Pushing {
				details = append(details, c.Msg("pushing"))
			}
			if change.EffectiveAt != nil {
				details = append(details, spokenTime(*change.EffectiveAt))
			}
			if birth := change.Birth; birth != nil {
				switch birth.Sex {
				case "male":
					details = append(details, c.Msg("male"))
				case "female":
					details = append(details, c.Msg("female"))
				}
				switch birth.Cry {
				case "cried":
					details = append(details, c.Msg("cried"))
				case "did_not_cry":
					details = append(details, c.Msg("noCry"))
				}
			}
			if change.Destination != nil {
				details = append(details, *change.Destination)
			}
		}
		bed := c.Msg("bed", entry.Bed)
		if flagged && entry.Name != "" {
			// An identity cue guards against a misheard bed number [PAT-007].
			bed += c.ListSep() + entry.Name
		}
		lines = append(lines, ReadbackLine{entry.Bed,
			fmt.Sprintf("%s. %s. %s", bed, strings.Join(details, ". "), c.Msg("confirm"))})
	}
	return lines
}

// readbacks speaks a proposal in every catalogue language.
func readbacks(p *Proposal) map[string][]ReadbackLine {
	out := map[string][]ReadbackLine{}
	for _, l := range i18n.Locales() {
		out[l] = Readback(p, l)
	}
	return out
}

func spokenTime(at Instant) string {
	return at.Add(330*time.Minute).Format("02 Jan 2006 15:04") + " IST"
}

func Preview(p *Proposal, lang string) map[string]any {
	warnings := []map[string]any{}
	for _, entry := range p.Entries {
		for _, r := range entry.Readings {
			for _, code := range reviewCodes(r.Field, r.Value) {
				warnings = append(warnings, map[string]any{"bed": entry.Bed, "field": r.Field,
					"code": code, "status": "unconfirmed"})
			}
		}
	}
	return map[string]any{"proposal": p, "language": lang, "warnings": warnings,
		"readback": readbacks(p)}
}
