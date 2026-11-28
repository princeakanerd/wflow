package ward

import (
	"reflect"
	"slices"
	"strconv"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/input"
)

const profileID = "who-lcg-2021-demo-1"
const alertRepeat = 5 * time.Minute

type AlertEvent struct {
	Type       string  `json:"type"`
	Note       *string `json:"note"`
	ActorID    string  `json:"actorId"`
	RecordedAt Instant `json:"recordedAt"`
	Recipient  *string `json:"recipient,omitempty"`
	Channel    string  `json:"channel,omitempty"`
	Result     string  `json:"result,omitempty"`
}

type Alert struct {
	ID             string       `json:"id"`
	EncounterID    string       `json:"encounterId"`
	BedAtDetection *int         `json:"bedAtDetection"`
	Code           string       `json:"code"`
	Source         Finding      `json:"source"`
	ProfileID      string       `json:"profileId"`
	Status         string       `json:"status"`
	Current        bool         `json:"current"`
	DetectedAt     Instant      `json:"detectedAt"`
	Version        int          `json:"version"`
	Actions        []AlertEvent `json:"actions"`
	Deliveries     []AlertEvent `json:"deliveries"`
	// MutedUntil pauses audio repeats only; the visual alert stays [ALT-011].
	MutedUntil *Instant `json:"mutedUntil,omitempty"`
}

type AlertInput struct {
	Type            string  `json:"type"`
	ExpectedVersion int     `json:"expectedVersion"`
	Note            *string `json:"note"`
	Recipient       *string `json:"recipient"`
	Channel         string  `json:"channel"`
	Result          string  `json:"result"`
	Minutes         int     `json:"minutes"`
}

func (s *State) RefreshAlerts(now Instant) []string {
	changed := []string{}
	system := systemActor
	for _, e := range s.Encounters {
		rows := s.currentObservations(e.ID, now)
		active := map[string]bool{}
		for _, o := range rows {
			active[o.ID] = true
		}
		// A second-stage alert's source is the stage event itself. It stays
		// valid after birth (so the alert is "no longer current", not
		// "invalidated", which is reserved for corrected data).
		for _, ev := range e.StageHistory {
			if ev.Stage == "second" && !ev.Pushing {
				active["stage:"+e.ID+":"+ev.EffectiveAt.UTC().Format(timestampLayout)] = true
			}
		}
		findings := currentFindings(e, rows, now)
		activeCodes := map[string]bool{}
		for _, f := range findings {
			activeCodes[f.Code] = true
		}
		note := func(a *Alert, event string) {
			a.Version++
			s.audit(system, event, e.ID, now, map[string]any{"alertId": a.ID})
			changed = append(changed, a.ID)
		}
		for _, a := range s.Alerts {
			if a.EncounterID != e.ID || a.Status == "invalidated" {
				continue
			}
			if !active[a.Source.ObservationID] {
				a.Status, a.Current = "invalidated", false
				note(a, "alert_invalidated")
			} else if a.Current && !activeCodes[a.Code] {
				a.Current = false
				note(a, "alert_no_longer_current")
			}
		}
		// Keep the latest documented instance per condition. Iteration order follows chart time.
		for i, finding := range findings {
			if slices.ContainsFunc(findings[i+1:], func(next Finding) bool { return next.Code == finding.Code }) {
				continue
			}
			var same, existing *Alert
			for _, a := range s.Alerts {
				if a.EncounterID != e.ID || a.Code != finding.Code || a.Status == "invalidated" {
					continue
				}
				if a.Source.ObservationID == finding.ObservationID {
					same = a
				}
				if a.Current && a.Status != "resolved" {
					existing = a
				}
			}
			if same != nil {
				if !same.Current && same.Status != "resolved" {
					if existing != nil && existing != same {
						existing.Current = false
						note(existing, "alert_superseded")
					}
					same.Current = true
					note(same, "alert_current_again")
				}
				continue
			}
			if existing != nil {
				if finding.Field == "dilation" && reflect.DeepEqual(existing.Source.FirstAt, finding.FirstAt) {
					continue
				}
				existing.Current = false
				note(existing, "alert_superseded")
			}
			a := &Alert{ID: NewID(), EncounterID: e.ID, Code: finding.Code, Source: finding, ProfileID: profileID,
				Status: "open", Current: true, DetectedAt: now, Version: 1, Actions: []AlertEvent{}, Deliveries: []AlertEvent{}}
			if assignment := s.liveAssignment(e.ID); assignment != nil {
				a.BedAtDetection = &assignment.Bed
			}
			s.Alerts = append(s.Alerts, a)
			s.audit(system, "alert_detected", e.ID, now, map[string]any{"alertId": a.ID, "code": a.Code})
			changed = append(changed, a.ID)
		}
	}
	return changed
}

func (s *State) RecordAlertEvent(actor Actor, alertID string, in AlertInput, now Instant) (*Alert, error) {
	for _, a := range s.Alerts {
		if a.ID != alertID {
			continue
		}
		if a.Version != in.ExpectedVersion {
			return nil, fault.Conflict("STALE_ALERT", "The alert changed. Refresh it first.")
		}
		if a.Status == "resolved" || a.Status == "invalidated" {
			return nil, fault.Conflict("ALERT_INACTIVE", "This alert is closed.")
		}
		if in.Note != nil && !input.Label(*in.Note, 1000) || in.Recipient != nil && !input.Label(*in.Recipient, 120) {
			return nil, fault.Invalid("INVALID_TEXT", "Invalid alert note or recipient.")
		}
		event := AlertEvent{Type: in.Type, Note: in.Note, ActorID: actor.ID, RecordedAt: now}
		states := map[string]string{"acknowledge": "acknowledged", "doctor_informed": "action_documented",
			"reassessment_pending": "reassessment_pending", "resolve": "resolved"}
		if in.Type == "mute" || in.Type == "unmute" {
			if !a.Current {
				return nil, fault.Conflict("ALERT_INACTIVE", "This alert is no longer current.")
			}
			if in.Type == "mute" {
				if in.Minutes < 1 || in.Minutes > 30 {
					return nil, fault.Invalid("INVALID_NUMBER", "Mute for 1 to 30 minutes; the visual alert stays.")
				}
				until := At(now.Add(time.Duration(in.Minutes) * time.Minute))
				a.MutedUntil = &until
			} else {
				a.MutedUntil = nil
			}
			a.Actions = append(a.Actions, event)
		} else if in.Type == "delivery" {
			if !a.Current || a.Status != "open" {
				return nil, fault.Conflict("ALERT_INACTIVE", "This alert is no longer awaiting delivery.")
			}
			if !slices.Contains([]string{"audio", "visual"}, in.Channel) ||
				!slices.Contains([]string{"delivered", "failed", "interrupted"}, in.Result) {
				return nil, fault.Invalid("INVALID_OPTION", "Unsupported delivery channel or result.")
			}
			event.Channel, event.Result = in.Channel, in.Result
			a.Deliveries = append(a.Deliveries, event)
		} else {
			next, ok := states[in.Type]
			if !ok {
				return nil, fault.Invalid("INVALID_OPTION", "Unsupported alert event.")
			}
			if in.Type == "acknowledge" && a.Status != "open" {
				return nil, fault.Conflict("ALERT_STATE", "This alert has already been acted on.")
			}
			if in.Type == "resolve" && actor.Role != "reviewer" {
				return nil, fault.New(403, "REVIEWER_REQUIRED", "Resolution requires a reviewer.")
			}
			if (in.Type == "reassessment_pending" || in.Type == "resolve") && in.Note == nil {
				return nil, fault.Invalid("REASON_REQUIRED", "Record the assessment or follow-up plan.")
			}
			if in.Type == "doctor_informed" {
				event.Recipient = in.Recipient
			}
			a.Status = next
			a.Actions = append(a.Actions, event)
		}
		a.Version++
		s.audit(actor, "alert_"+in.Type, a.EncounterID, now, map[string]any{"alertId": a.ID, "event": event})
		return a, nil
	}
	return nil, fault.New(404, "ALERT_NOT_FOUND", "Alert not found.")
}

type Notification struct {
	AlertID      string  `json:"alertId"`
	AlertVersion int     `json:"alertVersion"`
	Bed          int     `json:"bed"`
	Code         string  `json:"code"`
	Source       Finding `json:"source"`
	DueAt        Instant `json:"dueAt"`
	Message      string  `json:"message"`
	MessageHindi string  `json:"messageHindi"`
	// Messages holds the announcement in every catalogue language.
	Messages map[string]string `json:"messages"`
}

func (s *State) Notifications(now Instant) []Notification {
	out := []Notification{}
	for _, a := range s.Alerts {
		assignment := s.liveAssignment(a.EncounterID)
		if !a.Current || a.Status != "open" || assignment == nil || a.MutedUntil != nil && now.Before(a.MutedUntil.Time) {
			continue
		}
		due := a.DetectedAt
		for i := len(a.Deliveries) - 1; i >= 0; i-- {
			d := a.Deliveries[i]
			if d.Result == "delivered" && d.Channel == "audio" {
				due = At(d.RecordedAt.Add(alertRepeat))
				break
			}
		}
		if !now.Before(due.Time) {
			bed := strconv.Itoa(assignment.Bed)
			msgs := i18n.Each(func(c *i18n.Catalog) string {
				finding := findingMessage(a.Source, c)
				if actionAlerts[a.Code] {
					// These alerts carry an instruction, so say it.
					finding += " " + c.Alert(a.Code) + c.End
				}
				return c.Msg("notification", bed, finding)
			})
			out = append(out, Notification{a.ID, a.Version, assignment.Bed, a.Code, a.Source, due,
				msgs["en-IN"], msgs["hi-IN"], msgs})
		}
	}
	slices.SortStableFunc(out, func(a, b Notification) int { return a.DueAt.Compare(b.DueAt.Time) })
	return out
}

// actionAlerts name an immediate action, spoken after the finding.
var actionAlerts = map[string]bool{"PPH_TRIGGER": true, "UTERUS_SOFT": true}

func findingMessage(f Finding, c *i18n.Catalog) string {
	if f.Code == "SECOND_STAGE_LONG" {
		return c.Msg("secondStage", duration(float64(f.ThresholdMinutes), c)) + c.End
	}
	r := Reading{Field: f.Field, Value: f.Value}
	def := readingDefinitions[f.Field]
	if def.unit != "" {
		r.Unit = &def.unit
	}
	return describe(r, c) + c.End
}

func (s *State) VoiceAlert(bed int) (*Alert, error) {
	var found *Alert
	for _, a := range s.Alerts {
		if !a.Current || a.Status != "open" && a.Status != "acknowledged" {
			continue
		}
		assignment := s.liveAssignment(a.EncounterID)
		if assignment == nil || bed != 0 && assignment.Bed != bed {
			continue
		}
		if found != nil {
			return nil, fault.Conflict("AMBIGUOUS_ALERT", "Specify the alert and bed to document.")
		}
		found = a
	}
	if found == nil {
		return nil, fault.Conflict("AMBIGUOUS_ALERT", "Specify the alert and bed to document.")
	}
	return found, nil
}
