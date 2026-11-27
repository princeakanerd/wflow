package ward

import (
	"time"

	"pehli-saans/backend/internal/fault"
)

type OfflineEntry struct {
	EntryInput
	EncounterID      string `json:"encounterId"`
	AssignmentID     string `json:"assignmentId"`
	ExpectedRevision int    `json:"expectedRevision"`
}

type OfflineRecord struct {
	SessionID          string         `json:"sessionId"`
	CapturedAt         Instant        `json:"capturedAt"`
	ConfirmedAt        Instant        `json:"confirmedAt"`
	Entries            []OfflineEntry `json:"entries"`
	VerifiedExceptions bool           `json:"verifiedExceptions"`
}

func (s *State) RecordOffline(actor Actor, in OfflineRecord, now Instant, wall time.Time) (RecordResult, error) {
	if in.CapturedAt.IsZero() || in.ConfirmedAt.IsZero() || in.ConfirmedAt.Before(in.CapturedAt.Time) || in.ConfirmedAt.After(now.Time) {
		return RecordResult{}, fault.Invalid("INVALID_TIME", "The offline capture and confirmation times are invalid.")
	}
	var entries []EntryInput
	for _, row := range in.Entries {
		target, encounter, err := s.target(row.Bed, in.CapturedAt, now)
		if err != nil {
			return RecordResult{}, err
		}
		if target.EncounterID != row.EncounterID || target.AssignmentID != row.AssignmentID {
			return RecordResult{}, fault.Conflict("STALE_ASSIGNMENT", "The offline record references another assignment.")
		}
		if err = checkRevision(encounter, row.ExpectedRevision); err != nil {
			return RecordResult{}, err
		}
		if row.ObservedAt == nil || row.ObservedAt.After(in.ConfirmedAt.Time) {
			return RecordResult{}, fault.Invalid("INVALID_TIME", "The observation must precede local confirmation.")
		}
		entries = append(entries, row.EntryInput)
	}
	p, err := s.Propose(actor, ProposalInput{Kind: "record", SessionID: in.SessionID,
		Entries: entries, Source: &SourceInput{Kind: "manual", CapturedAt: &in.CapturedAt}}, now, wall)
	if err != nil {
		return RecordResult{}, err
	}
	p.Source.Kind, p.Source.ClientConfirmedAt = "offline_manual", &in.ConfirmedAt
	p.Armed = true
	return s.ConfirmProposal(p, actor, in.VerifiedExceptions, now)
}
