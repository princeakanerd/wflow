package ward

import (
	"time"
)

// pphTrigger is the WHO 2023 / E-MOTIVE first-response trigger: measured
// blood loss of 500 ml or more, or 300 ml or more with an abnormal vital
// sign (pulse 100 or more, or systolic pressure below 100) [BFR-PPC-03].
func postpartumFindings(rows []*Observation, now Instant) []Finding {
	var out []Finding
	last := latestRows(rows)
	if o := last["blood_loss"]; o != nil {
		v, _ := number(o.Value)
		abnormal := false
		if p := last["pulse"]; p != nil && now.Sub(p.ObservedAt.Time) <= 30*time.Minute {
			pv, _ := number(p.Value)
			abnormal = pv >= 100
		}
		if b := last["bp"]; b != nil && now.Sub(b.ObservedAt.Time) <= 30*time.Minute {
			sys, _, ok := bloodPressure(b.Value)
			abnormal = abnormal || ok && sys < 100
		}
		if v >= 500 || v >= 300 && abnormal {
			out = append(out, Finding{Code: "PPH_TRIGGER", Field: "blood_loss", ObservationID: o.ID, Value: o.Value, ObservedAt: o.ObservedAt})
		}
	}
	if o := last["uterine_tone"]; o != nil && o.Value == "soft" {
		out = append(out, Finding{Code: "UTERUS_SOFT", Field: "uterine_tone", ObservationID: o.ID, Value: o.Value, ObservedAt: o.ObservedAt})
	}
	return out
}

func reviewCodes(field string, value any) []string {
	v, valid := number(value)
	if !valid && field != "bp" && field != "liquor" {
		return nil
	}
	var low, high bool
	var name string
	switch field {
	case "fhr":
		name, low, high = "FHR", v < 110, v >= 160
	case "pulse":
		name, low, high = "PULSE", v < 60, v >= 120
	case "temperature":
		name, low, high = "TEMPERATURE", v < 35, v >= 37.5
	case "contractions":
		name, low, high = "CONTRACTIONS", v <= 2, v > 5
	case "duration":
		name, low, high = "DURATION", v < 20, v > 60
	case "bp":
		sys, dia, ok := bloodPressure(value)
		if !ok {
			return nil
		}
		codes := []string{}
		if sys < 80 {
			codes = append(codes, "BP_SYSTOLIC_LOW")
		} else if sys >= 140 {
			codes = append(codes, "BP_SYSTOLIC_HIGH")
		}
		if dia >= 90 {
			codes = append(codes, "BP_DIASTOLIC_HIGH")
		}
		return codes
	case "liquor":
		finding, _ := value.(string)
		switch finding {
		case "blood":
			return []string{"LIQUOR_BLOOD"}
		case "meconium_3":
			return []string{"LIQUOR_MECONIUM_3"}
		}
	}
	if low {
		return []string{name + "_LOW"}
	}
	if high {
		return []string{name + "_HIGH"}
	}
	return nil
}

type Progress struct {
	Value           float64 `json:"value"`
	FirstAt         Instant `json:"firstAt"`
	LatestAt        Instant `json:"latestAt"`
	ObservationID   string  `json:"observationId"`
	ElapsedMinutes  float64 `json:"elapsedMinutes"`
	ReassessmentDue bool    `json:"reassessmentDue"`
	Conflicting     bool    `json:"conflicting"`
}

func dilationProgress(rows []*Observation, now Instant) *Progress {
	var selected []*Observation
	for _, row := range rows {
		if row.Field == "dilation" {
			selected = append(selected, row)
		}
	}
	if len(selected) == 0 {
		return nil
	}
	last := selected[len(selected)-1]
	value, ok := number(last.Value)
	if !ok {
		return nil
	}
	first, conflict := last.ObservedAt, false
	for i := len(selected) - 2; i >= 0; i-- {
		row := selected[i]
		v, _ := number(row.Value)
		if v != value {
			conflict = conflict || row.ObservedAt.Equal(last.ObservedAt.Time)
			break
		}
		first = row.ObservedAt
	}
	return &Progress{value, first, last.ObservedAt, last.ID, now.Sub(first.Time).Minutes(),
		now.Sub(last.ObservedAt.Time) >= 4*time.Hour, conflict}
}

type Finding struct {
	Code             string   `json:"code"`
	Field            string   `json:"field"`
	ObservationID    string   `json:"observationId"`
	Value            any      `json:"value"`
	ObservedAt       Instant  `json:"observedAt"`
	FirstAt          *Instant `json:"firstAt,omitempty"`
	ThresholdMinutes int      `json:"thresholdMinutes,omitempty"`
}

var lagLimits = map[float64]int{5: 360, 6: 300, 7: 180, 8: 150, 9: 120}

func currentFindings(e *Encounter, rows []*Observation, now Instant) []Finding {
	var out []Finding
	if !e.monitored() && !e.postpartum() {
		return out
	}
	if e.postpartum() {
		out = append(out, postpartumFindings(rows, now)...)
	}
	last := latestRows(rows)
	for _, o := range rows {
		if o.ObservedAt.Equal(last[o.Field].ObservedAt.Time) {
			for _, code := range reviewCodes(o.Field, o.Value) {
				out = append(out, Finding{Code: code, Field: o.Field, ObservationID: o.ID,
					Value: o.Value, ObservedAt: o.ObservedAt})
			}
		}
	}
	if f := secondStageFinding(e, now); f != nil {
		out = append(out, *f)
	}
	if e.Stage == "first" {
		p := dilationProgress(rows, now)
		if p != nil && !p.ReassessmentDue && !p.Conflicting {
			if limit, ok := lagLimits[p.Value]; ok && p.ElapsedMinutes >= float64(limit) {
				out = append(out, Finding{Code: "DILATION_LAG", Field: "dilation", ObservationID: p.ObservationID,
					Value: p.Value, ObservedAt: p.LatestAt, FirstAt: &p.FirstAt, ThresholdMinutes: limit})
			}
		}
	}
	return out
}
