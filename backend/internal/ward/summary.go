package ward

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/speech/lang"
)

// Spoken answers are fixed templates filled only with chart data
// [QRY-004, QRY-006, QRY-007, TTS-001]. Every value carries its age, and a
// missing value is said to be missing rather than replaced by a default.

// Answer is the same content in every catalogue language, keyed by locale
// ("en-IN", "hi-IN", "ta-IN", ...).
type Answer map[string]string

func answer(f func(*i18n.Catalog) string) Answer { return Answer(i18n.Each(f)) }

func (s *State) location() *time.Location {
	if loc, err := time.LoadLocation(s.Timezone); err == nil {
		return loc
	}
	return time.FixedZone("IST", 19_800)
}

func clockTime(at Instant, loc *time.Location) string { return at.In(loc).Format("15:04") }

// duration speaks whole minutes as "5 h 10 min" / "5 घंटे 10 मिनट".
func duration(minutes float64, c *i18n.Catalog) string {
	m := int(math.Round(minutes))
	h, rest := m/60, m%60
	hu, mu := c.Msg("hours"), c.Msg("minutes")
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

func bedSentence(bed BedView, now Instant, loc *time.Location, c *i18n.Catalog) string {
	e := bed.Encounter
	head := []string{c.Msg("bed", bed.Bed), lang.TransliterateName(e.Name, c.Locale)}
	if st := c.StageName(e.Stage); st != "" {
		head = append(head, st)
	}
	parts := []string{strings.Join(head, c.ListSep())}
	if p := bed.Progress; p != nil {
		parts = append(parts, c.Msg("cervix", p.Value, clockTime(p.FirstAt, loc), duration(p.ElapsedMinutes, c), clockTime(p.LatestAt, loc)))
		if p.ReassessmentDue {
			parts = append(parts, c.Msg("reassess"))
		}
	} else {
		parts = append(parts, c.Msg("cervixMissing"))
	}
	for _, field := range []string{"fhr", "bp", "pulse", "temperature"} {
		o := bed.Latest[field]
		if o == nil {
			if field == "fhr" {
				parts = append(parts, c.Msg("fhrMissing"))
			}
			continue
		}
		parts = append(parts, c.Msg("valueAgo", c.Field(field), valueText(o), duration(now.Sub(o.ObservedAt.Time).Minutes(), c)))
	}
	var due []string
	for _, r := range bed.Reminders {
		name := c.Field(r.Field)
		switch r.Status {
		case "overdue":
			due = append(due, c.Msg("overdue", name, duration(r.OverdueMinutes, c)))
		case "due":
			due = append(due, c.Msg("dueNow", name))
		case "initial_required":
			due = append(due, c.Msg("never", name))
		}
	}
	if len(due) > 0 {
		parts = append(parts, c.Msg("duePrefix")+strings.Join(due, c.ListSep()))
	}
	var open []string
	for _, a := range bed.Alerts {
		if a.Current && a.Status != "resolved" && a.Status != "invalidated" {
			open = append(open, c.Alert(a.Code))
		}
	}
	if len(open) > 0 {
		parts = append(parts, c.Msg("openReview")+strings.Join(open, c.ListSep()))
	}
	return strings.Join(parts, c.Sentence) + strings.TrimSpace(c.Sentence)
}

// BedSummary answers "Bed chaar ka haal?" from confirmed chart data.
func (s *State) BedSummary(bedNumber int, now Instant) (Answer, error) {
	if err := CheckBed(bedNumber); err != nil {
		return nil, err
	}
	bed := s.View(now).Beds[bedNumber-1]
	if bed.Encounter == nil {
		return nil, fault.New(404, "BED_EMPTY", "No active encounter at this bed.")
	}
	loc := s.location()
	return answer(func(c *i18n.Catalog) string { return bedSentence(bed, now, loc, c) }), nil
}

// DueSummary answers "Kiski dhadkan baaki hai?", most overdue first. It keeps
// "last reading N minutes ago" separate from "overdue by M minutes" [DEM-006].
func DueSummary(view WardView) Answer {
	tasks := DueList(view)
	return answer(func(c *i18n.Catalog) string {
		if len(tasks) == 0 {
			return c.Msg("noDue")
		}
		var lines []string
		for _, t := range tasks {
			var line string
			switch t.Status {
			case "overdue":
				line = c.Msg("dueOverdue", t.Bed, duration(t.OverdueMinutes, c))
			case "due":
				line = c.Msg("dueNowBed", t.Bed)
			default:
				line = c.Msg("dueNever", t.Bed)
			}
			if t.AgeMinutes != nil {
				line += c.Msg("lastReading", duration(*t.AgeMinutes, c))
			}
			lines = append(lines, line)
		}
		return c.Join(lines)
	})
}

// HandoverChunk is one bed of a spoken handover, so a client can pause,
// repeat or skip bed by bed without acknowledging anything [HND-004].
type HandoverChunk struct {
	Bed          int    `json:"bed"`
	EncounterID  string `json:"encounterId"`
	Text         string `json:"text"`
	PendingCount int    `json:"pendingCount"`
}

func (s *State) HandoverSpeech(now Instant, bedNumber int, locale string, wall time.Time) ([]HandoverChunk, error) {
	loc, c := s.location(), i18n.Get(locale)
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
		text := bedSentence(bed, now, loc, c)
		if pending > 0 {
			text += " " + c.Msg("pending", pending)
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
		{"id": "RULE-013", "field": "second_stage", "nulliparousMinutes": secondStageNulliparous,
			"multiparousMinutes": secondStageMultiparous, "unknownParity": "multiparous threshold", "source": secondStageSource},
	}
	sched := []map[string]any{}
	for _, r := range schedule {
		sched = append(sched, map[string]any{"field": r.field, "firstStageMinutes": r.first, "secondStageMinutes": r.second})
	}
	return map[string]any{"profileId": profileID, "source": "WHO Labour Care Guide (2021), demonstration profile",
		"clinicalValidation": "not validated for patient care", "bedCount": BedCount, "rules": rules, "schedule": sched,
		"alertRepeatMinutes": int(alertRepeat / time.Minute), "proposalWindowSeconds": 120, "replyWindowSeconds": 15,
		"exceptionsRequiringRecheck": []string{"fhr <50 or >220", "contractions >7 per 10 min", "cervix lower than previous"},
		"muteMaxMinutes":             30,
		"sentinel": map[string]any{"watchFraction": watchFraction, "referralPrepareMinutes": int(referralPrepareAfter / time.Minute),
			"referralNowCodes": []string{"DILATION_LAG", "SECOND_STAGE_LONG", "PPH_TRIGGER"},
			"note":             "Countdown start and referral timing are product configuration, not WHO figures."}}
}
