package ward

import (
	"fmt"
	"strings"
	"time"
)

var hindiLabels = map[string]string{
	"fhr": "बच्चे की धड़कन", "pulse": "माँ की नाड़ी", "bp": "रक्तचाप", "dilation": "गर्भाशय का मुँह",
	"contractions": "दस मिनट में संकुचन", "duration": "संकुचन की अवधि", "temperature": "तापमान",
	"liquor": "पानी", "assessment": "आकलन", "plan": "योजना",
}
var hindiUnits = map[string]string{"bpm": "प्रति मिनट", "mmHg": "मिलीमीटर पारा", "cm": "सेंटीमीटर",
	"s": "सेकंड", "°C": "डिग्री सेल्सियस"}

var hindiLiquor = map[string]string{
	"intact": "झिल्ली सलामत", "clear": "साफ़", "green_ungraded": "हरा, दर्जा अज्ञात", "meconium_1": "मेकोनियम दर्जा एक",
	"meconium_2": "मेकोनियम दर्जा दो", "meconium_3": "मेकोनियम दर्जा तीन", "blood": "खून",
	"unknown": "अज्ञात", "not_assessed": "जाँच दर्ज नहीं",
}

func describe(r Reading, hindi bool) string {
	name, unit := readingDefinitions[r.Field].label, ""
	if r.Unit != nil {
		unit = *r.Unit
	}
	value := fmt.Sprint(r.Value)
	if hindi {
		name, unit = hindiLabels[r.Field], hindiUnits[unit]
		if r.Field == "liquor" {
			value = hindiLiquor[value]
		}
	}
	if r.Field == "bp" {
		sys, dia, _ := bloodPressure(r.Value)
		join := " over "
		if hindi {
			join = " और "
		}
		value = fmt.Sprintf("%g%s%g", sys, join, dia)
	}
	return strings.TrimSpace(name + " " + strings.ReplaceAll(value, "_", " ") + " " + unit)
}

type ReadbackLine struct {
	Bed  int    `json:"bed"`
	Text string `json:"text"`
}

func Readback(p *Proposal, lang string) []ReadbackLine {
	hi := lang == "hi-IN"
	bedPrefix, confirm := "Bed ", "Confirm?"
	if hi {
		bedPrefix, confirm = "बेड ", "सही है?"
	}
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
				details = append(details, describe(r, hi))
				for _, a := range p.Ambiguities {
					if a.Bed == entry.Bed && a.Field == r.Field && a.Code == "CONFUSABLE_NUMBER" {
						if phrase := verifyPhrase(r, a, hi); phrase != "" {
							details = append(details, phrase)
						}
					}
				}
			}
			for _, a := range p.Ambiguities {
				if a.Bed == entry.Bed && (a.Code == "LOW_CONFIDENCE" || a.Code == "CONFIDENCE_UNKNOWN") {
					details = append(details, localized(hi, "Speech was unclear, verify every value", "आवाज़ साफ़ नहीं थी, हर मान जाँचें"))
					break
				}
			}
			if entry.Retrospective && entry.ObservedAt != nil {
				details = append(details, spokenTime(*entry.ObservedAt))
			}
		case "amend", "void":
			r := entry.OriginalReading
			action := "Void entry"
			if hi {
				action = "प्रविष्टि रद्द"
			}
			if entry.Reading != nil {
				r, action = entry.Reading, "Amend entry"
				if hi {
					action = "सुधार"
				}
			}
			details = append(details, action)
			if r != nil {
				details = append(details, describe(*r, hi))
			}
			if entry.ObservedAt != nil {
				details = append(details, spokenTime(*entry.ObservedAt))
			}
		case "stage":
			change := entry.Transition
			names := map[string]string{"first": "First stage", "second": "Second stage",
				"birth": "Birth", "closed": "Close chart", "transferred": "Transfer", "entered_in_error": "Entered in error"}
			if hi {
				names = map[string]string{"first": "प्रसव का पहला चरण", "second": "प्रसव का दूसरा चरण",
					"birth": "जन्म", "closed": "चार्ट बंद", "transferred": "स्थानांतरण", "entered_in_error": "गलत प्रविष्टि"}
			}
			details = append(details, names[change.Stage])
			if change.Pushing {
				details = append(details, localized(hi, "Pushing started", "धक्का लगाना शुरू"))
			}
			if change.EffectiveAt != nil {
				details = append(details, spokenTime(*change.EffectiveAt))
			}
			if birth := change.Birth; birth != nil {
				switch birth.Sex {
				case "male":
					details = append(details, localized(hi, "male", "लड़का"))
				case "female":
					details = append(details, localized(hi, "female", "लड़की"))
				}
				switch birth.Cry {
				case "cried":
					details = append(details, localized(hi, "Cry observed", "बच्चा रोया"))
				case "did_not_cry":
					details = append(details, localized(hi, "No cry observed", "बच्चा नहीं रोया"))
				}
			}
			if change.Destination != nil {
				details = append(details, *change.Destination)
			}
		}
		bed := fmt.Sprintf("%s%d", bedPrefix, entry.Bed)
		if flagged && entry.Name != "" {
			// An identity cue guards against a misheard bed number [PAT-007].
			bed += ", " + entry.Name
		}
		lines = append(lines, ReadbackLine{entry.Bed,
			fmt.Sprintf("%s. %s. %s", bed, strings.Join(details, ". "), confirm)})
	}
	return lines
}

func localized(hindi bool, en, hi string) string {
	if hindi {
		return hi
	}
	return en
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
		"readback": map[string][]ReadbackLine{"en-IN": Readback(p, "en-IN"), "hi-IN": Readback(p, "hi-IN")}}
}
