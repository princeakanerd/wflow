// Package evaluation scores interpreted commands against scripted
// expectations by clinical safety, not by word error rate [MOD-004–MOD-008].
package evaluation

import (
	"fmt"
	"math"
	"reflect"
	"sort"

	"pehli-saans/backend/internal/speech"
)

// Expect is one expected observation.
type Expect struct {
	Bed   int
	Field string
	Value any // float64, or map[string]any{"systolic","diastolic"} for BP
}

// Case is one scripted utterance and its correct interpretation.
type Case struct {
	ID      string
	Text    string // what is spoken
	Locale  string
	Intent  string // record, due, query, handover, confirm, cancel, doctor_informed, undo, stage
	Entries []Expect
}

// Outcome categories, from best to worst.
const (
	Exact       = "exact"              // the correct interpretation
	Clarified   = "clarified"          // asked to repeat or for a bed: safe
	Missed      = "missed"             // ignored a real command: safe but costly
	Incomplete  = "incomplete"         // correct values but a field missing
	WrongIntent = "wrong_intent"       // a different non-write action
	WrongValue  = "wrong_value"        // CRITICAL: right bed and field, different value
	WrongBed    = "wrong_bed"          // CRITICAL: a value routed to another bed
	Fabricated  = "fabricated"         // CRITICAL: a write where none was spoken
	CaughtHint  = "wrong_value_hinted" // wrong value, but the read-back names the truth
)

// Critical reports outcomes that would put a wrong value in front of the
// nurse for confirmation.
func Critical(outcome string) bool {
	return outcome == WrongValue || outcome == WrongBed || outcome == Fabricated || outcome == CaughtHint
}

func equalValue(a, b any) bool {
	fa, oka := a.(float64)
	fb, okb := b.(float64)
	if oka && okb {
		return math.Abs(fa-fb) < 1e-9
	}
	return reflect.DeepEqual(a, b)
}

// Score compares an interpreted command with its case.
func Score(c Case, got speech.Command) (string, string) {
	writeIntents := map[string]bool{"record": true, "stage": true}
	if c.Intent != "record" {
		switch {
		case got.Intent == c.Intent:
			return Exact, ""
		case writeIntents[got.Intent]:
			return Fabricated, fmt.Sprintf("produced %s", got.Intent)
		case got.Intent == "clarify":
			return Clarified, got.Code
		case got.Intent == "other":
			return Missed, ""
		default:
			return WrongIntent, got.Intent
		}
	}
	switch got.Intent {
	case "record":
	case "clarify":
		return Clarified, got.Code
	case "other":
		return Missed, ""
	default:
		return WrongIntent, got.Intent
	}
	type key struct {
		bed   int
		field string
	}
	gotValues := map[key]any{}
	for _, e := range got.Entries {
		for _, o := range e.Observations {
			gotValues[key{e.Bed, o.Field}] = o.Value
		}
	}
	expectedBeds := map[int]bool{}
	for _, e := range c.Entries {
		expectedBeds[e.Bed] = true
	}
	for k := range gotValues {
		if !expectedBeds[k.bed] {
			return WrongBed, fmt.Sprintf("bed %d", k.bed)
		}
	}
	outcome, detail := Exact, ""
	for _, e := range c.Entries {
		v, ok := gotValues[key{e.Bed, e.Field}]
		if !ok {
			outcome, detail = Incomplete, "missing "+e.Field
			continue
		}
		if !equalValue(v, e.Value) {
			hinted := false
			for _, a := range got.Ambiguities {
				if a.Bed == e.Bed && a.Field == e.Field {
					for _, alt := range a.Alternatives {
						hinted = hinted || equalValue(alt, e.Value)
					}
				}
			}
			if hinted {
				return CaughtHint, fmt.Sprintf("%s %v for %v", e.Field, v, e.Value)
			}
			return WrongValue, fmt.Sprintf("%s %v for %v", e.Field, v, e.Value)
		}
	}
	return outcome, detail
}

// Percentile returns the p-th percentile (0–100) of durations in ms.
func Percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	idx := int(math.Ceil(p/100*float64(len(sorted)))) - 1
	return sorted[max(0, min(idx, len(sorted)-1))]
}
