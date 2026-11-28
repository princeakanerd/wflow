package ward

import (
	"math"
	"slices"
	"strings"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
)

type ObservationInput struct {
	Field    string  `json:"field"`
	Value    any     `json:"value"`
	Unit     *string `json:"unit"`
	Evidence *string `json:"evidence"`
}

type Reading struct {
	Field          string  `json:"field"`
	Value          any     `json:"value"`
	Unit           *string `json:"unit"`
	OriginalValue  any     `json:"originalValue,omitempty"`
	OriginalUnit   *string `json:"originalUnit"`
	Evidence       *string `json:"evidence,omitempty"`
	RequiresRepeat bool    `json:"requiresRepeat"`
	RevisionSource *Source `json:"revisionSource,omitempty"`
}

type readingDefinition struct {
	label, unit string
	max         float64
	integer     bool
}

var readingDefinitions = map[string]readingDefinition{
	"fhr": {"Fetal heart rate", "bpm", 500, true}, "pulse": {"Maternal pulse", "bpm", 500, true},
	"dilation": {"Cervix", "cm", 10, false}, "contractions": {"Contractions in 10 minutes", "/10 min", 60, true},
	"duration": {"Contraction duration", "s", 600, false}, "temperature": {"Temperature", "°C", 60, false},
	"bp": {"Blood pressure", "mmHg", 0, false}, "liquor": {"Liquor", "", 0, false},
	"assessment": {"Assessment", "", 0, false}, "plan": {"Plan", "", 0, false},
	// Postpartum and newborn [BFR-PPC-01].
	"blood_loss": {"Blood loss", "ml", 5000, true}, "uterine_tone": {"Uterine tone", "", 0, false},
	"apgar1": {"APGAR at 1 minute", "", 10, true}, "apgar5": {"APGAR at 5 minutes", "", 10, true},
	"birth_weight": {"Birth weight", "g", 6000, true}, "breastfeeding": {"Breastfeeding", "", 0, false},
	"skin_to_skin": {"Skin-to-skin contact", "", 0, false}, "oxytocin": {"Oxytocin", "IU", 20, false},
}

// enumerated lists the coded values of non-numeric fields.
var enumerated = map[string][]string{
	"uterine_tone": {"firm", "soft"}, "breastfeeding": {"started"}, "skin_to_skin": {"started"},
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	case int:
		return float64(x), true
	default:
		return 0, false
	}
}

func bloodPressure(v any) (float64, float64, bool) {
	values, ok := v.(map[string]any)
	if !ok || len(values) != 2 {
		return 0, 0, false
	}
	sys, sy := number(values["systolic"])
	dia, di := number(values["diastolic"])
	return sys, dia, sy && di && sys >= 0 && sys <= 500 && dia >= 0 && dia <= 500 &&
		math.Trunc(sys) == sys && math.Trunc(dia) == dia
}

func reading(in ObservationInput) (Reading, error) {
	def, ok := readingDefinitions[in.Field]
	if !ok {
		return Reading{}, fault.Invalid("INVALID_FIELD", "Observation field is unsupported.")
	}
	r := Reading{Field: in.Field, Value: in.Value, OriginalValue: in.Value, Evidence: in.Evidence}
	if def.unit != "" {
		r.Unit = &def.unit
	}
	r.OriginalUnit = in.Unit
	if r.OriginalUnit == nil {
		r.OriginalUnit = r.Unit
	}
	fahrenheit := in.Field == "temperature" && in.Unit != nil && *in.Unit == "°F"
	if in.Unit != nil && *in.Unit != def.unit && !fahrenheit {
		return Reading{}, fault.Invalid("INVALID_UNIT", "Unsupported unit for "+def.label+".")
	}
	switch in.Field {
	case "bp":
		sys, dia, ok := bloodPressure(in.Value)
		if !ok {
			return Reading{}, fault.Invalid("INVALID_OBSERVATION", "Enter both components of blood pressure.")
		}
		if sys < dia {
			return Reading{}, fault.Invalid("AMBIGUOUS_BP", "Verify the order of the blood pressure values.")
		}
	case "liquor":
		v, _ := in.Value.(string)
		switch v {
		case "intact", "clear", "green_ungraded", "meconium_1", "meconium_2", "meconium_3", "blood", "unknown", "not_assessed":
		default:
			return Reading{}, fault.Invalid("INVALID_OPTION", "Unknown liquor finding.")
		}
	case "uterine_tone", "breastfeeding", "skin_to_skin":
		v, _ := in.Value.(string)
		if !slices.Contains(enumerated[in.Field], v) {
			return Reading{}, fault.Invalid("INVALID_OPTION", "Unknown "+def.label+" value.")
		}
	case "assessment", "plan":
		v, _ := in.Value.(string)
		if !input.Label(v, 1000) {
			return Reading{}, fault.Invalid("INVALID_TEXT", "Enter a note with 1–1000 characters.")
		}
		r.Value = strings.TrimSpace(v)
	default:
		v, ok := number(in.Value)
		if fahrenheit {
			v = math.Round((v-32)*5*1e9/9) / 1e9
		}
		if !ok || v < 0 || v > def.max || def.integer && math.Trunc(v) != v {
			return Reading{}, fault.Invalid("INVALID_OBSERVATION", def.label+" is outside the supported data format.")
		}
		r.Value = v
	}
	return r, nil
}
