package service

import (
	"encoding/json"

	"pehli-saans/backend/internal/ward"
)

// Request bodies that have no domain type of their own. They are named so
// the OpenAPI description can be generated from the same types the handlers
// decode [BFR-NXT-02].

// Empty is a body that must be the empty object {}.
type Empty struct{}

// MoveInput moves an encounter to another bed.
type MoveInput struct {
	Bed              int `json:"bed"`
	ExpectedRevision int `json:"expectedRevision"`
}

// AdvanceInput moves the simulated clock forward.
type AdvanceInput struct {
	Minutes int `json:"minutes"`
}

// ShiftStartInput starts a shift; deviceId may be omitted when the request
// carries X-Device-ID.
type ShiftStartInput struct {
	DeviceID string `json:"deviceId,omitempty"`
}

// ClockInput selects the clock mode: paused, running or real.
type ClockInput struct {
	Mode string `json:"mode"`
}

// ReplaceInput resets the demo ward (confirm "RESET") or restores a backup
// (confirm "RESTORE" and backupId).
type ReplaceInput struct {
	Confirm  string `json:"confirm"`
	BackupID string `json:"backupId,omitempty"`
}

// SyncInput is a batch of queued offline events.
type SyncInput struct {
	Events []SyncEvent `json:"events"`
}

// SyncEvent is one queued offline command.
type SyncEvent struct {
	Key       string          `json:"key"`
	Operation string          `json:"operation"`
	Target    string          `json:"target,omitempty"`
	Body      json.RawMessage `json:"body"`
}

// VoiceInput is a typed or recognised transcript to interpret.
type VoiceInput struct {
	Transcript string `json:"transcript"`
	Language   string `json:"language,omitempty"`
	// FallbackLanguage is used with language "auto" when detection is
	// unsure, normally the nurse's own language.
	FallbackLanguage string `json:"fallbackLanguage,omitempty"`
	// Kind is "typed", "speech" (our recogniser), "dictation" (text a
	// dictation app such as Wispr Flow typed into the box) or "fixture".
	Kind            string         `json:"kind,omitempty"`
	Provider        *string        `json:"provider,omitempty"`
	CapturedAt      *ward.Instant  `json:"capturedAt,omitempty"`
	SessionID       string         `json:"sessionId"`
	ProposalID      string         `json:"proposalId,omitempty"`
	ProposalVersion int            `json:"proposalVersion,omitempty"`
	AudioClipID     string         `json:"audioClipId,omitempty"`
	BedAssignments  map[int]string `json:"bedAssignments,omitempty"`
	// Confidence is the recogniser's score for kind "speech", if known; it
	// is ignored for "dictation".
	Confidence *float64 `json:"confidence,omitempty"`
}

// LanguageInput sets the mother's preferred language.
type LanguageInput struct {
	Language string `json:"language"`
}

// AnswerInput is a mother's typed or transcribed reply.
type AnswerInput struct {
	Text     string `json:"text"`
	Language string `json:"language"`
}
