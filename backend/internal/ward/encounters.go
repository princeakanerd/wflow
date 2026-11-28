package ward

import (
	"fmt"
	"strings"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/input"
)

type StageEvent struct {
	Stage       string  `json:"stage"`
	EffectiveAt Instant `json:"effectiveAt"`
	RecordedAt  Instant `json:"recordedAt"`
	ActorID     string  `json:"actorId"`
	Pushing     bool    `json:"pushing"`
	Reason      *string `json:"reason"`
	Destination *string `json:"destination"`
	Birth       *Birth  `json:"birth"`
}

type Birth struct {
	Mode *string `json:"mode"`
	Cry  string  `json:"cry"`
	Sex  string  `json:"sex"`
}

type Encounter struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	Age              *int         `json:"age"`
	Parity           *int         `json:"parity"`
	Stage            string       `json:"stage"`
	StageStartedAt   Instant      `json:"stageStartedAt"`
	PushingStartedAt *Instant     `json:"pushingStartedAt,omitempty"`
	AdmittedAt       Instant      `json:"admittedAt"`
	RecorderID       string       `json:"recorderId"`
	Revision         int          `json:"revision"`
	RegistrationID   *string      `json:"registrationId"`
	LabourOnset      *Instant     `json:"labourOnset"`
	MembraneRupture  *Instant     `json:"membraneRuptureAt"`
	RiskNotes        *string      `json:"riskNotes"`
	StageHistory     []StageEvent `json:"stageHistory"`
	// Language is the mother's preferred language, for counselling, the
	// interpreter phrasebook and referral explanations [BFR-LNG-12].
	Language string `json:"language,omitempty"`
	// ABHA is the mother's Ayushman Bharat Health Account [BFR-ABD-01].
	ABHA *ABHALink `json:"abha,omitempty"`
}

func (e *Encounter) monitored() bool { return e.Stage == "first" || e.Stage == "second" }

// postpartum is the fourth stage: after birth the mother stays on her bed
// for monitoring until the chart is closed or she is transferred
// [BFR-PPC-01]. Haemorrhage is most likely in these first hours.
func (e *Encounter) postpartum() bool { return e.Stage == "birth" }

// recordable reports whether observations may be charted.
func (e *Encounter) recordable() bool { return e.active() || e.postpartum() }
func (e *Encounter) active() bool     { return e.Stage == "admission" || e.monitored() }

type Assignment struct {
	ID          string   `json:"id"`
	EncounterID string   `json:"encounterId"`
	Bed         int      `json:"bed"`
	StartedAt   Instant  `json:"startedAt"`
	EndedAt     *Instant `json:"endedAt"`
}

func (s *State) encounter(id string) (*Encounter, error) {
	for _, e := range s.Encounters {
		if e.ID == id {
			return e, nil
		}
	}
	return nil, fault.New(404, "ENCOUNTER_NOT_FOUND", "Encounter not found.")
}

func (s *State) AssignmentAt(bed int, at Instant) *Assignment {
	for _, a := range s.Assignments {
		if a.Bed == bed && !at.Before(a.StartedAt.Time) && (a.EndedAt == nil || at.Before(a.EndedAt.Time)) {
			return a
		}
	}
	return nil
}

func (s *State) liveAssignment(encounter string) *Assignment {
	for _, a := range s.Assignments {
		if a.EncounterID == encounter && a.EndedAt == nil {
			return a
		}
	}
	return nil
}

type AdmitInput struct {
	Name            string   `json:"name"`
	Bed             int      `json:"bed"`
	Age             *int     `json:"age"`
	Parity          *int     `json:"parity"`
	Stage           string   `json:"stage"`
	AdmittedAt      *Instant `json:"admittedAt"`
	StageStartedAt  *Instant `json:"stageStartedAt"`
	RegistrationID  *string  `json:"registrationId"`
	LabourOnset     *Instant `json:"labourOnset"`
	MembraneRupture *Instant `json:"membraneRuptureAt"`
	Language        string   `json:"language,omitempty"`
	RiskNotes       *string  `json:"riskNotes"`
}

func CheckBed(bed int) error {
	if bed < 1 || bed > BedCount {
		return fault.Invalid("INVALID_NUMBER", fmt.Sprintf("Bed must be from 1 to %d.", BedCount))
	}
	return nil
}

func (s *State) Admit(actor Actor, in AdmitInput, now Instant) (*Encounter, *Assignment, error) {
	if err := CheckBed(in.Bed); err != nil {
		return nil, nil, err
	}
	if !input.Label(in.Name, 80) {
		return nil, nil, fault.Invalid("INVALID_TEXT", "Enter a patient name or alias.")
	}
	if in.Age != nil && (*in.Age < 0 || *in.Age > 130) || in.Parity != nil && (*in.Parity < 0 || *in.Parity > 40) {
		return nil, nil, fault.Invalid("INVALID_NUMBER", "Age or parity is outside the accepted range.")
	}
	if in.RegistrationID != nil && !input.Label(*in.RegistrationID, 120) ||
		in.RiskNotes != nil && !input.Label(*in.RiskNotes, 1000) {
		return nil, nil, fault.Invalid("INVALID_TEXT", "Invalid registration ID or risk notes.")
	}
	if s.AssignmentAt(in.Bed, now) != nil {
		return nil, nil, fault.Conflict("BED_OCCUPIED", "This bed already has an active encounter.")
	}
	stage := in.Stage
	if stage == "" {
		stage = "admission"
	}
	if in.Language != "" && !i18n.Has(in.Language) {
		return nil, nil, fault.Invalid("INVALID_OPTION", "language must be one from GET /languages.")
	}
	e := &Encounter{ID: NewID(), Name: strings.TrimSpace(in.Name), Age: in.Age, Parity: in.Parity, Language: in.Language,
		Stage: stage, AdmittedAt: now, RecorderID: actor.ID, Revision: 1, RegistrationID: in.RegistrationID,
		LabourOnset: in.LabourOnset, MembraneRupture: in.MembraneRupture, RiskNotes: in.RiskNotes}
	if !e.active() {
		return nil, nil, fault.Invalid("INVALID_OPTION", "Initial stage is unsupported.")
	}
	if in.AdmittedAt != nil {
		e.AdmittedAt = *in.AdmittedAt
	}
	e.StageStartedAt = e.AdmittedAt
	if in.StageStartedAt != nil {
		e.StageStartedAt = *in.StageStartedAt
	}
	for _, t := range []*Instant{&e.AdmittedAt, &e.StageStartedAt, e.LabourOnset, e.MembraneRupture} {
		if t != nil && t.After(now.Time) {
			return nil, nil, fault.Invalid("INVALID_TIME", "An encounter timestamp is in the future.")
		}
	}
	e.StageHistory = []StageEvent{{Stage: stage, EffectiveAt: e.StageStartedAt, RecordedAt: now, ActorID: actor.ID}}
	a := &Assignment{ID: NewID(), EncounterID: e.ID, Bed: in.Bed, StartedAt: now}
	s.Encounters = append(s.Encounters, e)
	s.Assignments = append(s.Assignments, a)
	s.audit(actor, "encounter_admitted", e.ID, now, map[string]any{"assignmentId": a.ID, "bed": a.Bed, "stage": stage})
	return e, a, nil
}

func checkRevision(e *Encounter, expected int) error {
	if e.Revision != expected {
		return fault.Conflict("STALE_ENCOUNTER", "The encounter changed. Refresh and review it again.")
	}
	return nil
}

func (s *State) Move(actor Actor, encounterID string, bed, revision int, now Instant) (*Encounter, *Assignment, error) {
	e, err := s.encounter(encounterID)
	if err != nil {
		return nil, nil, err
	}
	if err = checkRevision(e, revision); err != nil {
		return nil, nil, err
	}
	if err = CheckBed(bed); err != nil {
		return nil, nil, err
	}
	old := s.liveAssignment(e.ID)
	if !e.active() || old == nil {
		return nil, nil, fault.Conflict("ENCOUNTER_INACTIVE", "Only active encounters can move beds.")
	}
	if s.AssignmentAt(bed, now) != nil {
		return nil, nil, fault.Conflict("BED_OCCUPIED", "This bed already has an active encounter.")
	}
	old.EndedAt = &now
	a := &Assignment{ID: NewID(), EncounterID: e.ID, Bed: bed, StartedAt: now}
	s.Assignments = append(s.Assignments, a)
	e.Revision++
	s.audit(actor, "bed_moved", e.ID, now, map[string]any{"from": old.Bed, "to": bed})
	return e, a, nil
}

type StageInput struct {
	Stage       string   `json:"stage"`
	EffectiveAt *Instant `json:"effectiveAt"`
	Reason      *string  `json:"reason"`
	Destination *string  `json:"destination"`
	Birth       *Birth   `json:"birth"`
	Pushing     bool     `json:"pushing"`
}

func preparingStage(e *Encounter, actor Actor, in StageInput, now Instant) (StageEvent, error) {
	stage := in.Stage
	if stage == "" {
		stage = e.Stage
	}
	isInitial := e.Stage == "admission" || e.Stage == "first"
	allowed := (e.Stage == "admission" && stage == "first") ||
		(isInitial && stage == "second") ||
		(e.Stage == "second" && stage == "second" && in.Pushing && e.PushingStartedAt == nil) ||
		(e.active() && (stage == "birth" || stage == "transferred" || stage == "entered_in_error")) ||
		((e.Stage == "birth" || e.Stage == "transferred") && stage == "closed")
	if !allowed || in.Pushing && stage != "second" {
		return StageEvent{}, fault.Conflict("INVALID_STAGE_CHANGE", "This stage transition is unavailable.")
	}
	if in.Birth != nil && stage != "birth" || in.Destination != nil && stage != "transferred" {
		return StageEvent{}, fault.Invalid("INVALID_OPTION", "Details do not match the stage transition.")
	}
	at := now
	if in.EffectiveAt != nil {
		at = *in.EffectiveAt
	}
	if at.After(now.Time) || at.Before(e.StageHistory[len(e.StageHistory)-1].EffectiveAt.Time) {
		return StageEvent{}, fault.Invalid("INVALID_TIME", "The event time is outside the encounter timeline.")
	}
	if (stage == "transferred" || stage == "entered_in_error") && in.Reason == nil ||
		in.Reason != nil && !input.Label(*in.Reason, 500) {
		return StageEvent{}, fault.Invalid("REASON_REQUIRED", "Enter a reason for the transition.")
	}
	if stage == "transferred" && (in.Destination == nil || !input.Label(*in.Destination, 120)) {
		return StageEvent{}, fault.Invalid("INVALID_TEXT", "Enter the transfer destination.")
	}
	event := StageEvent{Stage: stage, EffectiveAt: at, RecordedAt: now, ActorID: actor.ID,
		Pushing: in.Pushing, Reason: in.Reason, Destination: in.Destination, Birth: in.Birth}
	if stage == "birth" {
		birth := Birth{Cry: "unknown", Sex: "unknown"}
		if in.Birth != nil {
			birth = *in.Birth
			if birth.Cry == "" {
				birth.Cry = "unknown"
			}
			if birth.Sex == "" {
				birth.Sex = "unknown"
			}
		}
		if birth.Cry != "unknown" && birth.Cry != "cried" && birth.Cry != "did_not_cry" ||
			birth.Sex != "unknown" && birth.Sex != "male" && birth.Sex != "female" ||
			birth.Mode != nil && !input.Label(*birth.Mode, 120) {
			return StageEvent{}, fault.Invalid("INVALID_OPTION", "Birth details are unsupported.")
		}
		event.Birth = &birth
	}
	return event, nil
}

func (s *State) applyStage(e *Encounter, actor Actor, event StageEvent, now Instant) {
	if e.Stage != event.Stage {
		e.StageStartedAt = event.EffectiveAt
	}
	e.Stage = event.Stage
	if event.Pushing {
		e.PushingStartedAt = &event.EffectiveAt
	}
	e.Revision++
	e.StageHistory = append(e.StageHistory, event)
	if a := s.liveAssignment(e.ID); a != nil && !e.recordable() {
		a.EndedAt = &now
	}
	s.audit(actor, "stage_changed", e.ID, now, map[string]any{
		"stage": event.Stage, "effectiveAt": event.EffectiveAt, "recordedAt": event.RecordedAt,
		"pushing": event.Pushing, "reason": event.Reason, "destination": event.Destination, "birth": event.Birth,
	})
}

// SetLanguage records the mother's preferred language.
func (s *State) SetLanguage(actor Actor, encounterID, language string, now Instant) (*Encounter, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	e, err := s.encounter(encounterID)
	if err != nil {
		return nil, err
	}
	if !i18n.Has(language) {
		return nil, fault.Invalid("INVALID_OPTION", "language must be one from GET /languages.")
	}
	e.Language = language
	e.Revision++
	s.audit(actor, "language_set", e.ID, now, map[string]any{"language": language})
	return e, nil
}

// EncounterByID returns an encounter for callers outside the package.
func (s *State) EncounterByID(id string) (*Encounter, error) { return s.encounter(id) }
