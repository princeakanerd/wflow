// Package ward implements the labour ward domain and its core rules.
package ward

import (
	"crypto/rand"
	"encoding/hex"

	"pehli-saans/backend/internal/fault"
)

const BedCount = 6

func NewID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type Actor struct {
	ID       string `json:"id"`
	Initials string `json:"initials"`
	Role     string `json:"role"`
	// DeviceID is the recording device or session, kept separate from the
	// clinician [USR-002]. Empty when the client did not identify itself.
	DeviceID string `json:"deviceId,omitempty"`
}

// systemActor performs automatic actions such as expiry and escalation.
var systemActor = Actor{ID: "system", Initials: "SYS", Role: "system", DeviceID: "server"}

// device returns the device to record for an action and where it came from:
// the request's own device header, else the actor's open shift, else none.
func (s *State) device(actor Actor) (id, source string) {
	if actor.Role == "system" || actor.Role == "seed" {
		return actor.DeviceID, "server"
	}
	if actor.DeviceID != "" {
		return actor.DeviceID, "request"
	}
	if sh := s.CurrentShift(actor.ID); sh != nil {
		return sh.DeviceID, "shift"
	}
	return "", "none"
}

func (actor Actor) RequireWriter() error {
	if actor.Role == "observer" {
		return fault.New(403, "READ_ONLY", "This role has read-only access.")
	}
	return nil
}

type State struct {
	Revision int    `json:"revision"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	DemoNow  *int64 `json:"demoNow"`
	// DemoAnchorMS is the wall time at which the simulated clock started
	// running; nil means the simulated clock is paused.
	DemoAnchorMS *int64           `json:"demoAnchorMs,omitempty"`
	Encounters   []*Encounter     `json:"encounters"`
	Assignments  []*Assignment    `json:"assignments"`
	Observations []*Observation   `json:"observations"`
	Proposals    []*Proposal      `json:"proposals"`
	Alerts       []*Alert         `json:"alerts"`
	Deferrals    []Deferral       `json:"deferrals"`
	Audit        []map[string]any `json:"audit"`
	Shifts       []*Shift         `json:"shifts"`
	HandoverAcks []HandoverAck    `json:"handoverAcks"`
	Notes        []*Note          `json:"notes,omitempty"`
	// ArchivedProposals counts proposals moved out of the snapshot, by
	// status and by "source:<kind>", so pilot metrics stay complete.
	ArchivedProposals map[string]int `json:"archivedProposals,omitempty"`
	// FollowUps and CommunityTasks carry postpartum care after discharge
	// [BFR-FUP].
	FollowUps      []*FollowUp      `json:"followUps,omitempty"`
	CommunityTasks []*CommunityTask `json:"communityTasks,omitempty"`
	// ABDM is this facility's exchange with the ABDM gateway as a Health
	// Information Provider [BFR-ABD-03..05].
	ABDM *ABDMExchange `json:"abdm,omitempty"`
}

// Record appends an audit row for an action taken outside this package.
func (s *State) Record(actor Actor, event, encounter string, at Instant, details map[string]any) {
	s.audit(actor, event, encounter, at, details)
}

func (s *State) audit(actor Actor, event, encounter string, at Instant, details map[string]any) {
	device, source := s.device(actor)
	row := map[string]any{"id": NewID(), "actorId": actor.ID, "actorInitials": actor.Initials,
		"type": event, "encounterId": encounter, "at": at, "deviceId": device, "deviceSource": source}
	for k, v := range details {
		row[k] = v
	}
	s.Audit = append(s.Audit, row)
}
