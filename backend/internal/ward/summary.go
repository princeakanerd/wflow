package ward

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
)

// Spoken answers are fixed templates filled only with chart data
// [QRY-004, QRY-006, QRY-007, TTS-001]. Every value carries its age, and a
// missing value is said to be missing rather than replaced by a default.

// Answer is the same content in English and Hindi.
type Answer struct {
	English string `json:"en-IN"`
	Hindi   string `json:"hi-IN"`
}

var alertNames = map[string][2]string{
	"FHR_LOW": {"low fetal heart rate", "धड़कन कम"}, "FHR_HIGH": {"high fetal heart rate", "धड़कन ज़्यादा"},
	"PULSE_LOW": {"low maternal pulse", "नाड़ी कम"}, "PULSE_HIGH": {"high maternal pulse", "नाड़ी ज़्यादा"},
	"BP_SYSTOLIC_LOW": {"low blood pressure", "बीपी कम"}, "BP_SYSTOLIC_HIGH": {"high systolic pressure", "ऊपर का बीपी ज़्यादा"},
	"BP_DIASTOLIC_HIGH": {"high diastolic pressure", "नीचे का बीपी ज़्यादा"},
	"TEMPERATURE_LOW":   {"low temperature", "तापमान कम"}, "TEMPERATURE_HIGH": {"fever", "बुखार"},
	"CONTRACTIONS_LOW": {"too few contractions", "संकुचन कम"}, "CONTRACTIONS_HIGH": {"too many contractions", "संकुचन ज़्यादा"},
	"DURATION_LOW": {"short contractions", "संकुचन छोटे"}, "DURATION_HIGH": {"long contractions", "संकुचन लंबे"},
	"LIQUOR_BLOOD": {"blood in liquor", "पानी में खून"}, "LIQUOR_MECONIUM_3": {"thick meconium", "गाढ़ा मेकोनियम"},
	"DILATION_LAG": {"cervical progress review", "प्रगति की समीक्षा"},
}

var fieldNames = map[string][2]string{
	"fhr": {"FHR", "धड़कन"}, "pulse": {"pulse", "नाड़ी"}, "bp": {"BP", "बीपी"}, "temperature": {"temperature", "तापमान"},
	"contractions": {"contractions", "संकुचन"}, "dilation": {"cervix", "गर्भाशय का मुँह"},
}

var stageNames = map[string][2]string{
	"admission": {"admitted", "भर्ती"}, "first": {"first stage", "पहला चरण"}, "second": {"second stage", "दूसरा चरण"},
}

func pick(hindi bool, pair [2]string) string {
	if hindi {
		return pair[1]
	}
	return pair[0]
}

func (s *State) location() *time.Location {
	if loc, err := time.LoadLocation(s.Timezone); err == nil {
		return loc
	}
	return time.FixedZone("IST", 19_800)
}

func clockTime(at Instant, loc *time.Location) string { return at.In(loc).Format("15:04") }

// duration speaks whole minutes as "5 h 10 min" / "5 घंटे 10 मिनट".
func duration(minutes float64, hindi bool) string {
	m := int(math.Round(minutes))
	h, rest := m/60, m%60
	hu, mu := "h", "min"
	if hindi {
		hu, mu = "घंटे", "मिनट"
	}
	switch {
	case h == 0:
		return fmt.Sprintf("%d %s", rest, mu)
	case rest == 0:
		return fmt.Sprintf("%d %s", h, hu)
	default:
		return fmt.Sprintf("%d %s %d %s", h, hu, rest, mu)
	}
}

func valueText(o *Observation) string {
	if o.Field == "bp" {
		sys, dia, _ := bloodPressure(o.Value)
		return fmt.Sprintf("%g/%g", sys, dia)
	}
	return fmt.Sprint(o.Value)
}

func bedSentence(bed BedView, now Instant, loc *time.Location, hindi bool) string {
	e := bed.Encounter
	parts := []string{fmt.Sprintf("%s %d, %s, %s", pick(hindi, [2]string{"Bed", "बेड"}), bed.Bed, e.Name, pick(hindi, stageNames[e.Stage]))}
	if p := bed.Progress; p != nil {
		if hindi {
			parts = append(parts, fmt.Sprintf("गर्भाशय का मुँह %g सेंटीमीटर, पहली बार %s पर दर्ज, %s से; आखिरी जाँच %s",
				p.Value, clockTime(p.FirstAt, loc), duration(p.ElapsedMinutes, true), clockTime(p.LatestAt, loc)))
		} else {
			parts = append(parts, fmt.Sprintf("Cervix %g cm, first documented at %s, %s ago; last checked %s",
				p.Value, clockTime(p.FirstAt, loc), duration(p.ElapsedMinutes, false), clockTime(p.LatestAt, loc)))
		}
		if p.ReassessmentDue {
			parts = append(parts, pick(hindi, [2]string{"cervical reassessment due", "दोबारा जाँच बाकी"}))
		}
	} else {
		parts = append(parts, pick(hindi, [2]string{"cervix not recorded", "गर्भाशय की जाँच दर्ज नहीं"}))
	}
	for _, field := range []string{"fhr", "bp", "pulse", "temperature"} {
		o := bed.Latest[field]
		if o == nil {
			if field == "fhr" {
				parts = append(parts, pick(hindi, [2]string{"FHR not recorded", "धड़कन दर्ज नहीं"}))
			}
			continue
		}
		age := duration(now.Sub(o.ObservedAt.Time).Minutes(), hindi)
		if hindi {
			parts = append(parts, fmt.Sprintf("%s %s, %s पहले", fieldNames[field][1], valueText(o), age))
		} else {
			parts = append(parts, fmt.Sprintf("%s %s, %s ago", fieldNames[field][0], valueText(o), age))
		}
	}
	var due []string
	for _, r := range bed.Reminders {
		name := pick(hindi, fieldNames[r.Field])
		switch r.Status {
		case "overdue":
			due = append(due, name+" "+pick(hindi, [2]string{"overdue by ", ""})+duration(r.OverdueMinutes, hindi)+pick(hindi, [2]string{"", " देर"}))
		case "due":
			due = append(due, name+" "+pick(hindi, [2]string{"due now", "अभी"}))
		case "initial_required":
			due = append(due, name+" "+pick(hindi, [2]string{"never recorded", "कभी दर्ज नहीं"}))
		}
	}
	if len(due) > 0 {
		parts = append(parts, pick(hindi, [2]string{"Due: ", "बाकी: "})+strings.Join(due, ", "))
	}
	var open []string
	for _, a := range bed.Alerts {
		if a.Current && a.Status != "resolved" && a.Status != "invalidated" {
			open = append(open, pick(hindi, alertNames[a.Code]))
		}
	}
	if len(open) > 0 {
		parts = append(parts, pick(hindi, [2]string{"Open review: ", "खुली समीक्षा: "})+strings.Join(open, ", "))
	}
	sep := ". "
	if hindi {
		sep = "। "
	}
	return strings.Join(parts, sep) + strings.TrimSpace(sep)
}

// BedSummary answers "Bed chaar ka haal?" from confirmed chart data.
func (s *State) BedSummary(bedNumber int, now Instant) (Answer, error) {
	if err := CheckBed(bedNumber); err != nil {
		return Answer{}, err
	}
	bed := s.View(now).Beds[bedNumber-1]
	if bed.Encounter == nil {
		return Answer{}, fault.New(404, "BED_EMPTY", "No active encounter at this bed.")
	}
	loc := s.location()
	return Answer{bedSentence(bed, now, loc, false), bedSentence(bed, now, loc, true)}, nil
}

// DueSummary answers "Kiski dhadkan baaki hai?", most overdue first. It keeps
// "last reading N minutes ago" separate from "overdue by M minutes" [DEM-006].
func DueSummary(view WardView) Answer {
	tasks := DueList(view)
	if len(tasks) == 0 {
		return Answer{"No FHR checks are due.", "अभी किसी की धड़कन बाकी नहीं है।"}
	}
	var en, hi []string
	for _, t := range tasks {
		switch t.Status {
		case "overdue":
			en = append(en, fmt.Sprintf("Bed %d: FHR overdue by %s", t.Bed, duration(t.OverdueMinutes, false)))
			hi = append(hi, fmt.Sprintf("बेड %d: धड़कन %s देर", t.Bed, duration(t.OverdueMinutes, true)))
		case "due":
			en = append(en, fmt.Sprintf("Bed %d: FHR due now", t.Bed))
			hi = append(hi, fmt.Sprintf("बेड %d: धड़कन अभी", t.Bed))
		default:
			en = append(en, fmt.Sprintf("Bed %d: FHR never recorded", t.Bed))
			hi = append(hi, fmt.Sprintf("बेड %d: धड़कन कभी दर्ज नहीं", t.Bed))
		}
		if t.AgeMinutes != nil {
			en[len(en)-1] += fmt.Sprintf(", last reading %s ago", duration(*t.AgeMinutes, false))
			hi[len(hi)-1] += fmt.Sprintf(", आखिरी जाँच %s पहले", duration(*t.AgeMinutes, true))
		}
	}
	return Answer{strings.Join(en, ". ") + ".", strings.Join(hi, "। ") + "।"}
}

// HandoverChunk is one bed of a spoken handover, so a client can pause,
// repeat or skip bed by bed without acknowledging anything [HND-004].
type HandoverChunk struct {
	Bed          int    `json:"bed"`
	EncounterID  string `json:"encounterId"`
	Text         string `json:"text"`
	PendingCount int    `json:"pendingCount"`
}

func (s *State) HandoverSpeech(now Instant, bedNumber int, hindi bool, wall time.Time) ([]HandoverChunk, error) {
	loc := s.location()
	chunks := []HandoverChunk{}
	for _, bed := range s.View(now).Beds {
		if bed.Encounter == nil || bedNumber != 0 && bed.Bed != bedNumber {
			continue
		}
		pending := 0
		for _, p := range s.Proposals {
			if p.Status == "pending" && p.ExpiresAtMS >= wall.UnixMilli() &&
				slices.ContainsFunc(p.Entries, func(e ProposalEntry) bool { return e.EncounterID == bed.Encounter.ID }) {
				pending++
			}
		}
		text := bedSentence(bed, now, loc, hindi)
		if pending > 0 {
			text += " " + fmt.Sprintf(pick(hindi, [2]string{"%d unconfirmed entry pending.", "%d प्रविष्टि की पुष्टि बाकी।"}), pending)
		}
		chunks = append(chunks, HandoverChunk{bed.Bed, bed.Encounter.ID, text, pending})
	}
	if bedNumber != 0 && len(chunks) == 0 {
		return nil, fault.New(404, "BED_EMPTY", "No active encounter at this bed.")
	}
	return chunks, nil
}

// DueTasks returns FHR tasks, or every monitored parameter when all is true.
func DueTasks(view WardView, all bool) []DueTask {
	if !all {
		return DueList(view)
	}
	tasks := []DueTask{}
	for _, bed := range view.Beds {
		if bed.BedDetails == nil {
			continue
		}
		for _, task := range bed.Reminders {
			if slices.Contains([]string{"initial_required", "due", "overdue"}, task.Status) {
				tasks = append(tasks, DueTask{bed.Bed, task})
			}
		}
	}
	slices.SortStableFunc(tasks, func(a, b DueTask) int {
		switch {
		case a.OverdueMinutes > b.OverdueMinutes:
			return -1
		case a.OverdueMinutes < b.OverdueMinutes:
			return 1
		}
		return a.Bed - b.Bed
	})
	return tasks
}

// Profile describes the active clinical configuration [SET-003, SET-005].
func Profile() map[string]any {
	rules := []map[string]any{
		{"id": "RULE-001", "field": "fhr", "low": "<110", "high": ">=160", "unit": "bpm"},
		{"id": "RULE-002", "field": "pulse", "low": "<60", "high": ">=120", "unit": "bpm"},
		{"id": "RULE-003", "field": "bp", "systolicLow": "<80", "systolicHigh": ">=140", "diastolicHigh": ">=90", "unit": "mmHg"},
		{"id": "RULE-004", "field": "temperature", "low": "<35.0", "high": ">=37.5", "unit": "°C"},
		{"id": "RULE-005", "field": "contractions", "low": "<=2", "high": ">5", "unit": "/10 min"},
		{"id": "RULE-006", "field": "duration", "low": "<20", "high": ">60", "unit": "s"},
		{"id": "RULE-007", "field": "dilation", "lagMinutes": map[string]int{"5": 360, "6": 300, "7": 180, "8": 150, "9": 120}},
		{"id": "RULE-009", "field": "liquor", "flags": []string{"blood", "meconium_3"}},
	}
	sched := []map[string]any{}
	for _, r := range schedule {
		sched = append(sched, map[string]any{"field": r.field, "firstStageMinutes": r.first, "secondStageMinutes": r.second})
	}
	return map[string]any{"profileId": profileID, "source": "WHO Labour Care Guide (2021), demonstration profile",
		"clinicalValidation": "not validated for patient care", "bedCount": BedCount, "rules": rules, "schedule": sched,
		"alertRepeatMinutes": int(alertRepeat / time.Minute), "proposalWindowSeconds": 120, "replyWindowSeconds": 15,
		"exceptionsRequiringRecheck": []string{"fhr <50 or >220", "contractions >7 per 10 min", "cervix lower than previous"},
		"muteMaxMinutes":             30}
}
