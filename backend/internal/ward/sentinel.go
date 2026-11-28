package ward

import (
	"slices"
	"time"

	"pehli-saans/backend/internal/i18n"
)

// The Labour Sentinel looks ahead on each chart [BFR-SEN]. Alerts fire when a
// published threshold is crossed; the sentinel says, before that, how long
// remains, so the nurse can arrange a vaginal examination or call the doctor
// in time instead of discovering a stalled labour at the next round.
//
// It is deterministic and explainable by design. Every insight comes from
// charted data and a cited threshold, states its basis, and never suggests a
// drug, procedure, delivery mode or diagnosis [CLN-013]. It reads the state
// and writes nothing, so it cannot create clinical records.

// Second-stage review thresholds. WHO's 2018 intrapartum care guideline: "in
// first labours, birth is usually completed within 3 hours whereas in
// subsequent labours, birth is usually completed within 2 hours". The Labour
// Care Guide chart itself has no second-stage time alert, so this is a
// separately configured policy, as CLN-011 requires.
const (
	secondStageNulliparous = 180
	secondStageMultiparous = 120
	secondStageSource      = "WHO recommendations: intrapartum care for a positive childbirth experience (2018), second-stage duration"
	cervixSource           = "WHO Labour Care Guide (2020), cervical dilatation lag times"
)

// watchFraction of a threshold after which the sentinel starts counting
// down. It is product configuration, not a WHO figure.
const watchFraction = 0.75

// referralPrepareAfter is how long an unresolved review alert stays open
// before the referral packet is assembled for the clinician.
const referralPrepareAfter = 15 * time.Minute

// referralNow names alerts whose finding warrants having the referral packet
// ready at once: stalled progress and postpartum haemorrhage.
var referralNow = map[string]bool{"DILATION_LAG": true, "SECOND_STAGE_LONG": true, "PPH_TRIGGER": true}

// Insight is one forward-looking, explainable observation about a bed.
type Insight struct {
	Code             string            `json:"code"`  // CERVIX_WATCH, SECOND_STAGE_WATCH, REFERRAL_READY
	Level            string            `json:"level"` // watch (counting down) or ready (packet assembled)
	EncounterID      string            `json:"encounterId"`
	Bed              int               `json:"bed"`
	ElapsedMinutes   float64           `json:"elapsedMinutes,omitempty"`
	ThresholdMinutes int               `json:"thresholdMinutes,omitempty"`
	RemainingMinutes float64           `json:"remainingMinutes,omitempty"`
	ThresholdAt      *Instant          `json:"thresholdAt,omitempty"`
	Basis            string            `json:"basis,omitempty"`
	Source           string            `json:"source,omitempty"`
	AlertIDs         []string          `json:"alertIds,omitempty"`
	Messages         map[string]string `json:"messages"`
}

// secondStageLimit returns the review threshold in minutes and its basis.
// Unknown parity takes the shorter limit: an earlier review is the safer
// error when the chart is incomplete.
func secondStageLimit(e *Encounter) (int, string) {
	switch {
	case e.Parity == nil:
		return secondStageMultiparous, "parity not recorded: shorter threshold applied"
	case *e.Parity == 0:
		return secondStageNulliparous, "nulliparous"
	default:
		return secondStageMultiparous, "multiparous"
	}
}

// stageSourceID identifies the second stage as an alert source. Alerts are
// normally tied to an observation; this one is tied to the stage event, and
// lapses with it.
func stageSourceID(e *Encounter) string {
	return "stage:" + e.ID + ":" + e.StageStartedAt.UTC().Format(timestampLayout)
}

// secondStageFinding reports a second stage that has reached its review
// threshold.
func secondStageFinding(e *Encounter, now Instant) *Finding {
	if e.Stage != "second" {
		return nil
	}
	limit, _ := secondStageLimit(e)
	if now.Sub(e.StageStartedAt.Time) < time.Duration(limit)*time.Minute {
		return nil
	}
	start := e.StageStartedAt
	return &Finding{Code: "SECOND_STAGE_LONG", Field: "stage", ObservationID: stageSourceID(e),
		Value: float64(limit), ObservedAt: start, FirstAt: &start, ThresholdMinutes: limit}
}

// Insights computes the sentinel's view of one bed.
func (s *State) insights(bed int, e *Encounter, rows []*Observation, now Instant) []Insight {
	out := []Insight{}
	watch := func(code string, elapsed float64, limit int, from Instant, basis, source string,
		text func(c *i18n.Catalog, elapsed, remaining string) string) {
		if elapsed < watchFraction*float64(limit) || elapsed >= float64(limit) {
			return
		}
		at := At(from.Add(time.Duration(limit) * time.Minute))
		remaining := float64(limit) - elapsed
		out = append(out, Insight{Code: code, Level: "watch", EncounterID: e.ID, Bed: bed,
			ElapsedMinutes: elapsed, ThresholdMinutes: limit, RemainingMinutes: remaining, ThresholdAt: &at,
			Basis: basis, Source: source, Messages: i18n.Each(func(c *i18n.Catalog) string {
				return text(c, duration(elapsed, c), duration(remaining, c))
			})})
	}
	switch e.Stage {
	case "first":
		if p := dilationProgress(rows, now); p != nil && !p.ReassessmentDue && !p.Conflicting {
			if limit, ok := lagLimits[p.Value]; ok {
				watch("CERVIX_WATCH", p.ElapsedMinutes, limit, p.FirstAt, "no progress documented since "+
					p.FirstAt.UTC().Format(time.RFC3339), cervixSource,
					func(c *i18n.Catalog, elapsed, remaining string) string {
						return c.Msg("watchCervix", p.Value, elapsed, remaining)
					})
			}
		}
	case "second":
		limit, basis := secondStageLimit(e)
		watch("SECOND_STAGE_WATCH", now.Sub(e.StageStartedAt.Time).Minutes(), limit, e.StageStartedAt, basis, secondStageSource,
			func(c *i18n.Catalog, elapsed, remaining string) string {
				return c.Msg("watchSecond", elapsed, remaining)
			})
	}
	var ready []string
	for _, a := range s.encounterAlerts(e.ID) {
		if !a.Current || a.Status == "resolved" || a.Status == "invalidated" {
			continue
		}
		if referralNow[a.Code] || now.Sub(a.DetectedAt.Time) >= referralPrepareAfter {
			ready = append(ready, a.ID)
		}
	}
	if len(ready) > 0 {
		out = append(out, Insight{Code: "REFERRAL_READY", Level: "ready", EncounterID: e.ID, Bed: bed, AlertIDs: ready,
			Basis: "unresolved review alert", Messages: i18n.Each(func(c *i18n.Catalog) string { return c.Msg("referralReady") })})
	}
	return out
}

// Insights lists the sentinel's insights for every occupied bed, the
// soonest threshold first.
func (s *State) Insights(now Instant) []Insight {
	out := []Insight{}
	for _, b := range s.View(now).Beds {
		if b.BedDetails != nil {
			out = append(out, b.Insights...)
		}
	}
	slices.SortStableFunc(out, func(a, b Insight) int {
		// Countdowns before packets; among countdowns, least time left first.
		if (a.Level == "watch") != (b.Level == "watch") {
			if a.Level == "watch" {
				return -1
			}
			return 1
		}
		switch {
		case a.RemainingMinutes < b.RemainingMinutes:
			return -1
		case a.RemainingMinutes > b.RemainingMinutes:
			return 1
		}
		return a.Bed - b.Bed
	})
	return out
}
