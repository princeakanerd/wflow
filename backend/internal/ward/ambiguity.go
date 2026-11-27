package ward

import (
	"fmt"
	"slices"
	"strings"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
)

// Ambiguity explains why a proposal needs particular care at read-back
// [ASR-010, VAL-009]. It never changes a value; it only makes the
// confirmation more specific.
type Ambiguity struct {
	Bed          int       `json:"bed"`
	Field        string    `json:"field,omitempty"`
	Code         string    `json:"code"`
	Heard        string    `json:"heard,omitempty"`
	Alternatives []float64 `json:"alternatives,omitempty"`
}

var ambiguityCodes = []string{"CONFUSABLE_NUMBER", "LOW_CONFIDENCE", "CONFIDENCE_UNKNOWN", "KEYWORD_REPAIRED"}

func checkAmbiguities(list []Ambiguity, entries []ProposalEntry) error {
	if len(list) > 20 {
		return fault.Invalid("INVALID_AMBIGUITY", "Too many ambiguity records.")
	}
	for _, a := range list {
		if !slices.Contains(ambiguityCodes, a.Code) || len(a.Alternatives) > 5 ||
			a.Heard != "" && !input.Label(a.Heard, 60) {
			return fault.Invalid("INVALID_AMBIGUITY", "An ambiguity record is malformed.")
		}
		if a.Field != "" {
			if _, ok := readingDefinitions[a.Field]; !ok {
				return fault.Invalid("INVALID_AMBIGUITY", "An ambiguity names an unknown field.")
			}
		}
		if !slices.ContainsFunc(entries, func(e ProposalEntry) bool { return e.Bed == a.Bed }) {
			return fault.Invalid("INVALID_AMBIGUITY", "An ambiguity names a bed outside the proposal.")
		}
	}
	return nil
}

// ConfusableAlternatives lists values a recogniser could plausibly have
// confused with v: "one-oh-four" and "one-forty" (104/140), "fourteen" and
// "forty", and the Hindi pairs चार/चालीस (4/40), तीन/तीस (3/30) and so on.
func ConfusableAlternatives(v float64) []float64 {
	if v < 0 || v >= 1000 || v != float64(int(v)) {
		return nil
	}
	n := int(v)
	hundreds, u := n/100*100, n%100
	var alts []int
	switch {
	case u >= 1 && u <= 9:
		alts = append(alts, hundreds+u*10)
	case u >= 30 && u <= 90 && u%10 == 0:
		alts = append(alts, hundreds+u/10, hundreds+u/10+10)
	}
	if u >= 13 && u <= 19 {
		alts = append(alts, hundreds+(u-10)*10)
	}
	out := []float64{}
	for _, a := range alts {
		if a != n && !slices.Contains(out, float64(a)) {
			out = append(out, float64(a))
		}
	}
	slices.Sort(out)
	return out
}

var digitWords = map[bool][]string{
	false: strings.Fields("zero one two three four five six seven eight nine"),
	true:  strings.Fields("शून्य एक दो तीन चार पाँच छह सात आठ नौ"),
}

// spellDigits reads a number digit by digit so 104 and 140 sound different.
func spellDigits(v float64, hindi bool) string {
	text := fmt.Sprintf("%g", v)
	words := []string{}
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			words = append(words, digitWords[hindi][r-'0'])
		case r == '.':
			words = append(words, localized(hindi, "point", "दशमलव"))
		}
	}
	return strings.Join(words, " ")
}

func verifyPhrase(r Reading, a Ambiguity, hindi bool) string {
	v, ok := number(r.Value)
	if r.Field == "bp" {
		return ""
	}
	if !ok || len(a.Alternatives) == 0 {
		return ""
	}
	alts := make([]string, len(a.Alternatives))
	for i, alt := range a.Alternatives {
		alts[i] = spellDigits(alt, hindi)
	}
	if hindi {
		return "जाँचें: " + spellDigits(v, true) + ", " + strings.Join(alts, " या ") + " नहीं"
	}
	return "Check: " + spellDigits(v, false) + ", not " + strings.Join(alts, " or ")
}
