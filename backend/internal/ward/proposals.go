package ward

import (
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
)

type EntryInput struct {
	Bed          int                `json:"bed"`
	ObservedAt   *Instant           `json:"observedAt"`
	Observations []ObservationInput `json:"observations"`
}

type ProposalInput struct {
	Kind             string       `json:"kind"`
	SessionID        string       `json:"sessionId"`
	Source           *SourceInput `json:"source"`
	Entries          []EntryInput `json:"entries"`
	ObservationID    string       `json:"observationId"`
	ExpectedRevision int          `json:"expectedRevision"`
	Reason           string       `json:"reason"`
	Value            any          `json:"value"`
	Unit             *string      `json:"unit"`
	Bed              int          `json:"bed"`
	EncounterID      string       `json:"encounterId"`
	StageChange      *StageInput  `json:"stageChange"`
	Ambiguities      []Ambiguity  `json:"ambiguities"`
}

type StageTransition struct {
	StageInput
	ExpectedRevision int `json:"expectedRevision"`
}

type ProposalEntry struct {
	AssignmentID      string           `json:"assignmentId,omitempty"`
	EncounterID       string           `json:"encounterId"`
	EncounterRevision int              `json:"encounterRevision"`
	Bed               int              `json:"bed"`
	Name              string           `json:"name"`
	ObservedAt        *Instant         `json:"observedAt,omitempty"`
	Retrospective     bool             `json:"retrospective"`
	Readings          []Reading        `json:"readings,omitempty"`
	Transition        *StageTransition `json:"transition,omitempty"`
	OriginalID        string           `json:"originalId,omitempty"`
	OriginalReading   *Reading         `json:"originalReading,omitempty"`
	Reading           *Reading         `json:"reading,omitempty"`
	RequiresRepeat    bool             `json:"requiresRepeat"`
	Reason            string           `json:"reason,omitempty"`
}

type Proposal struct {
	ID          string          `json:"id"`
	Version     int             `json:"version"`
	Kind        string          `json:"kind"`
	Status      string          `json:"status"`
	ActorID     string          `json:"actorId"`
	SessionID   string          `json:"sessionId"`
	DeviceID    string          `json:"deviceId"`
	Source      Source          `json:"source"`
	CapturedAt  Instant         `json:"capturedAt"`
	CreatedAt   Instant         `json:"createdAt"`
	UpdatedAt   *Instant        `json:"updatedAt,omitempty"`
	ConfirmedAt *Instant        `json:"confirmedAt,omitempty"`
	Entries     []ProposalEntry `json:"entries"`
	Armed       bool            `json:"armed"`
	ExpiresAtMS int64           `json:"expiresAtMs"`
	Ambiguities []Ambiguity     `json:"ambiguities"`
}

type ProposalRef struct {
	SessionID string `json:"sessionId"`
	Version   int    `json:"version"`
}

type Confirmation struct {
	ProposalRef
	VerifiedExceptions bool `json:"verifiedExceptions"`
}

type RevisionInput struct {
	ProposalRef
	Bed    int          `json:"bed"`
	Field  string       `json:"field"`
	Value  any          `json:"value"`
	Unit   *string      `json:"unit"`
	Source *SourceInput `json:"source"`
}

type RecordResult struct {
	Proposal      *Proposal      `json:"proposal"`
	Observations  []*Observation `json:"observations"`
	Encounters    []*Encounter   `json:"encounters"`
	ChangedAlerts []string       `json:"changedAlerts"`
}

func (s *State) target(bed int, capturedAt, now Instant) (ProposalEntry, *Encounter, error) {
	if err := CheckBed(bed); err != nil {
		return ProposalEntry{}, nil, err
	}
	a := s.AssignmentAt(bed, capturedAt)
	if a == nil {
		return ProposalEntry{}, nil, fault.Conflict("BED_EMPTY", "No encounter is assigned to this bed at that time.")
	}
	e, err := s.encounter(a.EncounterID)
	if err != nil {
		return ProposalEntry{}, nil, err
	}
	if !e.recordable() || s.AssignmentAt(bed, now) != a {
		return ProposalEntry{}, nil, fault.Conflict("STALE_ASSIGNMENT", "The bed assignment changed. Verify the patient.")
	}
	return ProposalEntry{AssignmentID: a.ID, EncounterID: e.ID, EncounterRevision: e.Revision,
		Bed: bed, Name: e.Name}, e, nil
}

func (s *State) recordEntries(entries []EntryInput, source Source, capturedAt, now Instant) ([]ProposalEntry, error) {
	if len(entries) < 1 || len(entries) > 6 {
		return nil, fault.Invalid("INVALID_ENTRIES", "Supply readings for one to six beds.")
	}
	seenBeds := map[int]bool{}
	out := make([]ProposalEntry, 0, len(entries))
	for _, in := range entries {
		if seenBeds[in.Bed] {
			return nil, fault.Invalid("DUPLICATE_BED", "Group observations for the same bed.")
		}
		seenBeds[in.Bed] = true
		entry, e, err := s.target(in.Bed, capturedAt, now)
		if err != nil {
			return nil, err
		}
		if len(in.Observations) < 1 || len(in.Observations) > 10 {
			return nil, fault.Invalid("INVALID_ENTRIES", "Supply one to ten readings per bed.")
		}
		at := capturedAt
		if in.ObservedAt != nil {
			at = *in.ObservedAt
		}
		if at.After(now.Time) || at.Before(e.AdmittedAt.Time) {
			return nil, fault.Invalid("INVALID_TIME", "The observation time is outside the encounter.")
		}
		entry.ObservedAt = &at
		entry.Retrospective = at.Before(capturedAt.Time)
		seenFields := map[string]bool{}
		for _, row := range in.Observations {
			if seenFields[row.Field] {
				return nil, fault.Invalid("DUPLICATE_FIELD", "An observation field appears more than once.")
			}
			seenFields[row.Field] = true
			r, err := reading(row)
			if err != nil {
				return nil, err
			}
			if row.Evidence != nil && (source.Transcript == nil || !input.Label(*row.Evidence, 1200) ||
				!strings.Contains(*source.Transcript, *row.Evidence)) {
				return nil, fault.Invalid("INVALID_EVIDENCE", "The cited evidence is absent from the transcript.")
			}
			r.RequiresRepeat = s.needsRepeat(entry.EncounterID, r, at, "")
			entry.Readings = append(entry.Readings, r)
		}
		out = append(out, entry)
	}
	return out, nil
}

func (s *State) amendment(actor Actor, in ProposalInput, now Instant) (ProposalEntry, error) {
	orig := s.observation(in.ObservationID)
	if orig == nil {
		return ProposalEntry{}, fault.New(404, "OBSERVATION_NOT_FOUND", "Observation not found.")
	}
	e, err := s.encounter(orig.EncounterID)
	if err != nil {
		return ProposalEntry{}, err
	}
	if err = checkRevision(e, in.ExpectedRevision); err != nil {
		return ProposalEntry{}, err
	}
	current := false
	for _, row := range s.currentObservations(e.ID, now) {
		current = current || row.ID == orig.ID
	}
	if !current {
		return ProposalEntry{}, fault.Conflict("STALE_OBSERVATION", "This observation already changed.")
	}
	if orig.ActorID != actor.ID && actor.Role != "reviewer" {
		return ProposalEntry{}, fault.New(403, "AMENDMENT_NOT_ALLOWED", "This recorder cannot amend the selected observation.")
	}
	if !input.Label(in.Reason, 400) {
		return ProposalEntry{}, fault.Invalid("INVALID_TEXT", "Enter an amendment reason.")
	}
	entry := ProposalEntry{OriginalID: orig.ID, EncounterID: e.ID, EncounterRevision: e.Revision,
		Bed: orig.Bed, Name: e.Name, Reason: strings.TrimSpace(in.Reason), ObservedAt: &orig.ObservedAt,
		OriginalReading: &orig.Reading}
	if a := s.liveAssignment(e.ID); a != nil {
		entry.Bed = a.Bed
	}
	if in.Kind == "amend" {
		r, err := reading(ObservationInput{Field: orig.Field, Value: in.Value, Unit: in.Unit})
		if err != nil {
			return ProposalEntry{}, err
		}
		entry.Reading = &r
		entry.RequiresRepeat = s.needsRepeat(e.ID, r, orig.ObservedAt, orig.RootID)
	}
	return entry, nil
}

func (s *State) stageEntry(actor Actor, input ProposalInput, capturedAt, now Instant) (ProposalEntry, error) {
	var entry ProposalEntry
	var e *Encounter
	var err error
	if input.EncounterID != "" && input.Bed == 0 {
		e, err = s.encounter(input.EncounterID)
		if err != nil {
			return entry, err
		}
		if err := checkRevision(e, input.ExpectedRevision); err != nil {
			return entry, err
		}
		if e.Stage != "birth" && e.Stage != "transferred" {
			return entry, fault.Conflict("INVALID_STAGE_CHANGE", "Use the active bed for stage changes.")
		}
		for _, a := range s.Assignments {
			if a.EncounterID == e.ID {
				entry.Bed = a.Bed
			}
		}
		entry.EncounterID, entry.EncounterRevision, entry.Name = e.ID, e.Revision, e.Name
	} else {
		entry, e, err = s.target(input.Bed, capturedAt, now)
		if err != nil {
			return entry, err
		}
	}
	in := *input.StageChange
	if in.EffectiveAt == nil {
		in.EffectiveAt = &capturedAt
	}
	event, err := preparingStage(e, actor, in, now)
	if err != nil {
		return entry, err
	}
	in.Stage = event.Stage
	in.Birth = event.Birth
	entry.Transition = &StageTransition{StageInput: in, ExpectedRevision: e.Revision}
	return entry, nil
}

func (s *State) Propose(actor Actor, in ProposalInput, now Instant, wall time.Time) (*Proposal, error) {
	if !input.ID(in.SessionID) {
		return nil, fault.Invalid("INVALID_ID", "Session ID must be a stable identifier.")
	}
	src, err := sourceFrom(in.Source)
	if err != nil {
		return nil, err
	}
	captured := now
	if in.Source != nil && in.Source.CapturedAt != nil {
		captured = *in.Source.CapturedAt
	}
	if captured.After(now.Time) {
		return nil, fault.Invalid("INVALID_TIME", "Capture time is in the future.")
	}
	for _, p := range s.Proposals {
		if p.ActorID == actor.ID && p.SessionID == in.SessionID && p.Status == "pending" && p.ExpiresAtMS >= wall.UnixMilli() {
			return nil, fault.Conflict("CONFIRMATION_PENDING", "Finish or cancel the pending proposal first.")
		}
	}
	var entries []ProposalEntry
	switch in.Kind {
	case "record":
		entries, err = s.recordEntries(in.Entries, src, captured, now)
	case "stage":
		if in.StageChange == nil {
			return nil, fault.Invalid("INVALID_OPTION", "Supply the stage transition.")
		}
		var entry ProposalEntry
		entry, err = s.stageEntry(actor, in, captured, now)
		entries = []ProposalEntry{entry}
	case "amend", "void":
		var entry ProposalEntry
		entry, err = s.amendment(actor, in, now)
		entries = []ProposalEntry{entry}
	default:
		return nil, fault.Invalid("INVALID_OPTION", "Proposal type is unsupported.")
	}
	if err != nil {
		return nil, err
	}
	if err = checkAmbiguities(in.Ambiguities, entries); err != nil {
		return nil, err
	}
	if in.Ambiguities == nil {
		in.Ambiguities = []Ambiguity{}
	}
	device, _ := s.device(actor)
	p := &Proposal{ID: NewID(), Version: 1, Kind: in.Kind, Status: "pending", ActorID: actor.ID,
		SessionID: in.SessionID, DeviceID: device, Source: src, CapturedAt: captured, CreatedAt: now, Entries: entries,
		ExpiresAtMS: wall.Add(2 * time.Minute).UnixMilli(), Ambiguities: in.Ambiguities}
	s.Proposals = append(s.Proposals, p)
	return p, nil
}

func (s *State) PendingProposal(actor Actor, id string, ref ProposalRef, wall time.Time) (*Proposal, error) {
	for _, p := range s.Proposals {
		if p.ID != id || p.ActorID != actor.ID || p.SessionID != ref.SessionID {
			continue
		}
		if p.Status != "pending" || p.ExpiresAtMS < wall.UnixMilli() {
			return nil, fault.Conflict("PROPOSAL_EXPIRED", "This proposal is no longer pending.")
		}
		if p.Version != ref.Version {
			return nil, fault.Conflict("STALE_PROPOSAL", "Review the latest proposal version.")
		}
		return p, nil
	}
	return nil, fault.New(404, "PROPOSAL_NOT_FOUND", "Proposal not found for this session.")
}

// ArmWindow is how long a spoken read-back waits for "haan" once it has
// been heard. It was 15 s, but with press-to-talk the nurse must press the
// mic, answer, press again and wait for the recogniser: a real "haan, save
// karo" arrived after 21 s and was refused. Thirty seconds still keeps an
// old read-back from being confirmed by a later, unrelated "yes".
const ArmWindow = 30 * time.Second

func (p *Proposal) Arm(wall time.Time) error {
	if p.Armed {
		return fault.Conflict("PROPOSAL_ALREADY_ARMED", "The response window is already active.")
	}
	p.Armed = true
	p.ExpiresAtMS = min(p.ExpiresAtMS, wall.Add(ArmWindow).UnixMilli())
	return nil
}

func (s *State) ReviseProposal(p *Proposal, in RevisionInput, now Instant, wall time.Time) (*Source, error) {
	if p.Kind != "record" {
		return nil, fault.Invalid("UNSUPPORTED_CORRECTION", "Use a new draft to change this proposal.")
	}
	var match *Reading
	var entry *ProposalEntry
	for i := range p.Entries {
		e := &p.Entries[i]
		for j := range e.Readings {
			r := &e.Readings[j]
			if (in.Bed == 0 || in.Bed == e.Bed) && (in.Field == "" || in.Field == r.Field) {
				if match != nil {
					return nil, fault.Invalid("AMBIGUOUS_CORRECTION", "Specify the bed and field to correct.")
				}
				match, entry = r, e
			}
		}
	}
	if match == nil {
		return nil, fault.Invalid("AMBIGUOUS_CORRECTION", "Specify the bed and field to correct.")
	}
	if in.Unit == nil {
		in.Unit = match.OriginalUnit
	}
	replacement, err := reading(ObservationInput{Field: match.Field, Value: in.Value, Unit: in.Unit})
	if err != nil {
		return nil, err
	}
	src, err := sourceFrom(in.Source)
	if err != nil {
		return nil, err
	}
	replacement.RevisionSource = &src
	replacement.RequiresRepeat = s.needsRepeat(entry.EncounterID, replacement, *entry.ObservedAt, "")
	*match = replacement
	// The nurse has stated this value explicitly; its earlier ambiguity no
	// longer applies. Utterance-level confidence flags remain.
	kept := p.Ambiguities[:0:0]
	for _, a := range p.Ambiguities {
		if a.Bed != entry.Bed || a.Field != match.Field {
			kept = append(kept, a)
		}
	}
	p.Ambiguities = kept
	p.Version++
	p.Armed = false
	p.ExpiresAtMS = wall.Add(2 * time.Minute).UnixMilli()
	p.UpdatedAt = &now
	return &src, nil
}

func (s *State) ConfirmProposal(p *Proposal, actor Actor, verified bool, now Instant) (RecordResult, error) {
	if !p.Armed {
		return RecordResult{}, fault.Conflict("READBACK_REQUIRED", "Complete the read-back before confirming.")
	}
	result := RecordResult{Proposal: p, Observations: []*Observation{}, Encounters: []*Encounter{}, ChangedAlerts: []string{}}
	for _, entry := range p.Entries {
		e, err := s.encounter(entry.EncounterID)
		if err != nil {
			return result, err
		}
		if entry.AssignmentID != "" {
			a := s.AssignmentAt(entry.Bed, now)
			if !e.recordable() || a == nil || a.ID != entry.AssignmentID {
				return result, fault.Conflict("STALE_ASSIGNMENT", "The bed assignment changed. Verify the patient.")
			}
		}
		if err := checkRevision(e, entry.EncounterRevision); err != nil {
			return result, err
		}
		if !verified {
			repeat := entry.RequiresRepeat
			for _, r := range entry.Readings {
				repeat = repeat || r.RequiresRepeat
			}
			if repeat {
				return result, fault.Conflict("RECHECK_REQUIRED", "Repeat and verify the exceptional reading.")
			}
		}
		result.Encounters = append(result.Encounters, e)
	}
	for i, entry := range p.Entries {
		e := result.Encounters[i]
		if p.Kind == "stage" {
			event, err := preparingStage(e, actor, entry.Transition.StageInput, now)
			if err != nil {
				return result, err
			}
			s.applyStage(e, actor, event, now)
			continue
		}
		rows := saveReadings(s, entry, p, actor, now)
		result.Observations = append(result.Observations, rows...)
		s.Observations = append(s.Observations, rows...)
		e.Revision++
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		s.audit(actor, "observation_"+p.Kind, e.ID, now, map[string]any{"proposalId": p.ID, "observationIds": ids})
	}
	p.Status = "confirmed"
	p.ConfirmedAt = &now
	result.ChangedAlerts = s.RefreshAlerts(now)
	return result, nil
}

func (s *State) PrepareVoiceUndo(actor Actor, bed int, now Instant, in *ProposalInput) error {
	if bed == 0 {
		return fault.Conflict("BED_REQUIRED", "Specify the bed whose entry should be voided.")
	}
	_, encounter, err := s.target(bed, now, now)
	if err != nil {
		return err
	}
	var latest *Observation
	for i := len(s.Observations) - 1; i >= 0; i-- {
		if o := s.Observations[i]; o.EncounterID == encounter.ID {
			latest = o
			break
		}
	}
	if latest == nil || latest.ActorID != actor.ID || latest.Status != "active" {
		return fault.Conflict("UNDO_UNAVAILABLE", "Select an exact observation to void from the chart.")
	}
	for _, p := range s.Proposals {
		if p.ID == latest.ProposalID && p.Kind == "record" && len(p.Entries) == 1 && len(p.Entries[0].Readings) == 1 {
			in.Kind, in.ObservationID, in.ExpectedRevision, in.Reason =
				"void", latest.ID, encounter.Revision, "Recorder requested a voice void"
			return nil
		}
	}
	return fault.Conflict("AMBIGUOUS_UNDO", "Select the exact field to void from the chart.")
}

// ExpireProposals marks pending proposals whose reply window has passed as
// expired. An expired proposal is never consent and can no longer be armed,
// revised or confirmed. It returns the IDs that changed.
func (s *State) ExpireProposals(now Instant, wall time.Time) []string {
	changed := []string{}
	system := systemActor
	for _, p := range s.Proposals {
		if p.Status != "pending" || p.ExpiresAtMS >= wall.UnixMilli() {
			continue
		}
		p.Status = "expired"
		encounter := ""
		if len(p.Entries) > 0 {
			encounter = p.Entries[0].EncounterID
		}
		s.audit(system, "proposal_expired", encounter, now, map[string]any{"proposalId": p.ID, "version": p.Version})
		changed = append(changed, p.ID)
	}
	return changed
}
