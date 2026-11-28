package ward

import (
	"pehli-saans/backend/internal/abdm"
	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
)

// ABHALink ties an encounter to the mother's Ayushman Bharat Health Account
// so her labour record can travel with her: in the FHIR export, on a
// referral, and later through the ABDM exchange [BFR-ABD-01].
type ABHALink struct {
	Number  string `json:"number,omitempty"`  // 12-3456-7890-1234
	Address string `json:"address,omitempty"` // name@abdm
	// Verified stays false until the ABDM gateway confirms the identity;
	// Method says how it was obtained.
	Verified bool    `json:"verified"`
	Method   string  `json:"method"`
	LinkedAt Instant `json:"linkedAt"`
	LinkedBy string  `json:"linkedBy"`
}

// ABHAInput links (number and/or address) or removes (remove + reason).
type ABHAInput struct {
	Number  string `json:"number,omitempty"`
	Address string `json:"address,omitempty"`
	Remove  bool   `json:"remove,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// LinkABHA records or removes the mother's ABHA. Audit rows never hold the
// full number.
func (s *State) LinkABHA(actor Actor, encounterID string, in ABHAInput, now Instant) (*Encounter, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	e, err := s.encounter(encounterID)
	if err != nil {
		return nil, err
	}
	if in.Remove {
		if in.Number != "" || in.Address != "" {
			return nil, fault.Invalid("INVALID_OPTION", "Send either an ABHA to link or remove with a reason, not both.")
		}
		if e.ABHA == nil {
			return nil, fault.Conflict("ABHA_NOT_LINKED", "No ABHA is linked to this encounter.")
		}
		if !input.Label(in.Reason, 300) {
			return nil, fault.Invalid("REASON_REQUIRED", "Enter why the ABHA link is being removed.")
		}
		e.ABHA = nil
		e.Revision++
		s.audit(actor, "abha_unlinked", e.ID, now, map[string]any{"reason": in.Reason})
		return e, nil
	}
	if in.Number == "" && in.Address == "" {
		return nil, fault.Invalid("ABHA_REQUIRED", "Enter an ABHA number, an ABHA address, or both.")
	}
	link := &ABHALink{Method: "self-declared", LinkedAt: now, LinkedBy: actor.ID}
	if in.Number != "" {
		if link.Number, err = abdm.NormalizeNumber(in.Number); err != nil {
			return nil, fault.Invalid("INVALID_ABHA_NUMBER", err.Error())
		}
	}
	if in.Address != "" {
		if link.Address, err = abdm.NormalizeAddress(in.Address); err != nil {
			return nil, fault.Invalid("INVALID_ABHA_ADDRESS", err.Error())
		}
	}
	e.ABHA = link
	e.Revision++
	details := map[string]any{"method": link.Method, "hasAddress": link.Address != ""}
	if link.Number != "" {
		details["number"] = abdm.MaskNumber(link.Number)
	}
	s.audit(actor, "abha_linked", e.ID, now, details)
	return e, nil
}
