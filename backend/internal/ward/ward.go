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
}

func (s *State) audit(actor Actor, event, encounter string, at Instant, details map[string]any) {
	row := map[string]any{"id": NewID(), "actorId": actor.ID, "actorInitials": actor.Initials,
		"type": event, "encounterId": encounter, "at": at}
	for k, v := range details {
		row[k] = v
	}
	s.Audit = append(s.Audit, row)
}
