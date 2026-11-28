package ward

import (
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
)

// ShiftEvent is one change in a shift's state.
type ShiftEvent struct {
	Type string  `json:"type"`
	At   Instant `json:"at"`
}

// Shift records who is recording on which device [USR-002, USR-005].
type Shift struct {
	ID        string       `json:"id"`
	ActorID   string       `json:"actorId"`
	DeviceID  string       `json:"deviceId"`
	Status    string       `json:"status"` // active, paused, ended
	StartedAt Instant      `json:"startedAt"`
	EndedAt   *Instant     `json:"endedAt,omitempty"`
	Events    []ShiftEvent `json:"events"`
}

// CurrentShift returns the actor's active or paused shift.
func (s *State) CurrentShift(actorID string) *Shift {
	for _, sh := range s.Shifts {
		if sh.ActorID == actorID && sh.Status != "ended" {
			return sh
		}
	}
	return nil
}

func (s *State) pendingFor(actorID string, wall time.Time) bool {
	for _, p := range s.Proposals {
		if p.ActorID == actorID && p.Status == "pending" && p.ExpiresAtMS >= wall.UnixMilli() {
			return true
		}
	}
	return false
}

func (s *State) StartShift(actor Actor, deviceID string, now Instant) (*Shift, error) {
	switch {
	case deviceID == "":
		deviceID = actor.DeviceID
	case actor.DeviceID != "" && actor.DeviceID != deviceID:
		return nil, fault.Invalid("DEVICE_MISMATCH", "The shift's device ID differs from this request's X-Device-ID.")
	}
	if !input.ID(deviceID) {
		return nil, fault.Invalid("INVALID_ID", "Device ID must be a stable identifier.")
	}
	if s.CurrentShift(actor.ID) != nil {
		return nil, fault.Conflict("SHIFT_ACTIVE", "End the current shift before starting another.")
	}
	sh := &Shift{ID: NewID(), ActorID: actor.ID, DeviceID: deviceID, Status: "active", StartedAt: now,
		Events: []ShiftEvent{{"start", now}}}
	s.Shifts = append(s.Shifts, sh)
	s.audit(actor, "shift_started", "", now, map[string]any{"shiftId": sh.ID, "deviceId": deviceID})
	return sh, nil
}

// ChangeShift pauses, resumes or ends a shift. Pausing or ending is refused
// while the actor still has an unconfirmed proposal: its reply context must
// not survive a change of recorder [USR-007]. Ending a shift never closes
// encounters, alerts or observation timers [USR-006].
func (s *State) ChangeShift(actor Actor, id, change string, now Instant, wall time.Time) (*Shift, error) {
	var sh *Shift
	for _, candidate := range s.Shifts {
		if candidate.ID == id {
			sh = candidate
		}
	}
	if sh == nil {
		return nil, fault.New(404, "SHIFT_NOT_FOUND", "Shift not found.")
	}
	if sh.ActorID != actor.ID {
		return nil, fault.New(403, "SHIFT_NOT_OWNED", "Only the recorder can change this shift.")
	}
	allowed := map[string]string{"pause": "active", "resume": "paused"}
	switch {
	case change == "end" && sh.Status != "ended":
	case allowed[change] != "" && sh.Status == allowed[change]:
	default:
		return nil, fault.Conflict("INVALID_SHIFT_CHANGE", "This shift change is unavailable.")
	}
	if change != "resume" && s.pendingFor(actor.ID, wall) {
		return nil, fault.Conflict("CONFIRMATION_PENDING", "Confirm or cancel the pending proposal first.")
	}
	sh.Status = map[string]string{"pause": "paused", "resume": "active", "end": "ended"}[change]
	if change == "end" {
		sh.EndedAt = &now
	}
	sh.Events = append(sh.Events, ShiftEvent{change, now})
	s.audit(actor, "shift_"+change, "", now, map[string]any{"shiftId": sh.ID})
	return sh, nil
}

// HandoverAck records that a handover snapshot was received [HND-006].
type HandoverAck struct {
	ID           string  `json:"id"`
	WardRevision int     `json:"wardRevision"`
	Stale        bool    `json:"stale"`
	Bed          int     `json:"bed,omitempty"`
	Outgoing     string  `json:"outgoing"`
	Incoming     string  `json:"incoming"`
	Note         *string `json:"note,omitempty"`
	ActorID      string  `json:"actorId"`
	RecordedAt   Instant `json:"recordedAt"`
}

type HandoverAckInput struct {
	WardRevision int     `json:"wardRevision"`
	Bed          int     `json:"bed"`
	Outgoing     string  `json:"outgoing"`
	Incoming     string  `json:"incoming"`
	Note         *string `json:"note"`
}

func (s *State) AcknowledgeHandover(actor Actor, in HandoverAckInput, now Instant) (HandoverAck, error) {
	if in.WardRevision < 1 || in.WardRevision > s.Revision {
		return HandoverAck{}, fault.Invalid("INVALID_REVISION", "Acknowledge a handover snapshot the server produced.")
	}
	if in.Bed != 0 {
		if err := CheckBed(in.Bed); err != nil {
			return HandoverAck{}, err
		}
	}
	if !input.Label(in.Outgoing, 80) || !input.Label(in.Incoming, 80) || in.Note != nil && !input.Label(*in.Note, 500) {
		return HandoverAck{}, fault.Invalid("INVALID_TEXT", "Name the outgoing and incoming staff.")
	}
	ack := HandoverAck{ID: NewID(), WardRevision: in.WardRevision, Stale: in.WardRevision != s.Revision, Bed: in.Bed,
		Outgoing: in.Outgoing, Incoming: in.Incoming, Note: in.Note, ActorID: actor.ID, RecordedAt: now}
	s.HandoverAcks = append(s.HandoverAcks, ack)
	s.audit(actor, "handover_acknowledged", "", now, map[string]any{"ackId": ack.ID, "stale": ack.Stale})
	return ack, nil
}
