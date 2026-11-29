package ward

import (
	"slices"
	"strconv"
	"time"

	"pehli-saans/backend/internal/fault"
)

// ABDM exchange as a Health Information Provider [BFR-ABD-03..05]. The
// ward transaction only records intent and what the gateway said; the
// sweeper makes the gateway calls afterwards, so a crash never loses a
// request and a callback is always answered at once.
//
// A data request is honoured only for a consent the gateway itself granted
// for this facility, within its date range, and only for the care
// contexts that consent names. The data push URL comes from the request,
// so these checks are what stop the record being sent anywhere else.

type ABDMExchange struct {
	Links    []*CareContextLink `json:"links"`
	Consents []*ABDMConsent     `json:"consents"`
	Requests []*HIRequest       `json:"requests"`
}

// CareContextLink is one encounter linked as a care context on the
// mother's ABHA: request a link token, then link with it.
type CareContextLink struct {
	EncounterID string `json:"encounterId"`
	Reference   string `json:"reference"`
	Display     string `json:"display"`
	// Status: token_needed, token_requested, link_needed, linking, linked, failed.
	Status    string `json:"status"`
	RequestID string `json:"requestId,omitempty"`
	// LinkToken is stored with the ward; no API view includes it, and it
	// never appears in audit rows.
	LinkToken string  `json:"linkToken,omitempty"`
	Error     string  `json:"error,omitempty"`
	At        Instant `json:"at"`
	Attempts  int     `json:"attempts"`
}

// ABDMConsent is a consent artefact the gateway notified this HIP of.
type ABDMConsent struct {
	ID           string   `json:"id"`
	Status       string   `json:"status"` // GRANTED, REVOKED, EXPIRED, DENIED
	CareContexts []string `json:"careContexts"`
	HITypes      []string `json:"hiTypes"`
	From         Instant  `json:"from"`
	To           Instant  `json:"to"`
	EraseAt      Instant  `json:"dataEraseAt"`
	At           Instant  `json:"at"`
	RequestID    string   `json:"requestId"` // the notify callback's, echoed in on-notify
	Acked        bool     `json:"acked"`
}

// HIRequest is a health-information request for a granted consent.
type HIRequest struct {
	TransactionID string `json:"transactionId"`
	ConsentID     string `json:"consentId"`
	RequestID     string `json:"requestId"`
	PushURL       string `json:"dataPushUrl"`
	PeerKey       string `json:"peerKey"`
	PeerNonce     string `json:"peerNonce"`
	// Status: queued, acknowledged, transferred, failed, rejected.
	Status   string   `json:"status"`
	Reason   string   `json:"reason,omitempty"`
	Attempts int      `json:"attempts"`
	At       Instant  `json:"at"`
	DoneAt   *Instant `json:"doneAt,omitempty"`
	Acked    bool     `json:"acked"`
}

func (s *State) abdm() *ABDMExchange {
	if s.ABDM == nil {
		s.ABDM = &ABDMExchange{Links: []*CareContextLink{}, Consents: []*ABDMConsent{}, Requests: []*HIRequest{}}
	}
	return s.ABDM
}

// CareContextReference names an encounter as a care context.
func CareContextReference(encounterID string) string { return "LD-" + encounterID }

// RequestCareContextLink queues linking this encounter to the mother's ABHA.
func (s *State) RequestCareContextLink(actor Actor, encounterID string, now Instant) (*CareContextLink, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	e, err := s.encounter(encounterID)
	if err != nil {
		return nil, err
	}
	if e.ABHA == nil || e.ABHA.Number == "" && e.ABHA.Address == "" {
		return nil, fault.Conflict("ABHA_REQUIRED", "Link the mother's ABHA first.")
	}
	if e.Age == nil {
		return nil, fault.Conflict("AGE_REQUIRED", "ABDM needs the mother's year of birth: record her age first.")
	}
	x := s.abdm()
	for _, l := range x.Links {
		if l.EncounterID == e.ID && l.Status != "failed" {
			return l, nil // already linked or under way
		}
	}
	l := &CareContextLink{EncounterID: e.ID, Reference: CareContextReference(e.ID),
		Display: "Labour and delivery, " + s.FacilityName() + ", " + e.AdmittedAt.Format("2 Jan 2006"),
		Status:  "token_needed", At: now}
	x.Links = append(x.Links, l)
	s.audit(actor, "abdm_link_requested", e.ID, now, map[string]any{"careContext": l.Reference})
	return l, nil
}

// LinkWork is gateway work the sweeper should do for one link.
type LinkWork struct {
	EncounterID, Reference, Display, Step, RequestID string
	ABHANumber, ABHAAddress, Name, Gender, Token     string
	YearOfBirth                                      int
}

// ClaimLinkWork marks links whose next gateway call is due and returns them.
func (s *State) ClaimLinkWork(now Instant) []LinkWork {
	if s.ABDM == nil {
		return nil
	}
	var out []LinkWork
	for _, l := range s.ABDM.Links {
		if l.Status != "token_needed" && l.Status != "link_needed" {
			continue
		}
		e, err := s.encounter(l.EncounterID)
		if err != nil || e.ABHA == nil || e.Age == nil {
			l.Status, l.Error = "failed", "encounter or ABHA no longer available"
			continue
		}
		w := LinkWork{EncounterID: e.ID, Reference: l.Reference, Display: l.Display, ABHANumber: e.ABHA.Number,
			ABHAAddress: e.ABHA.Address, Name: e.Name, Gender: "F", Token: l.LinkToken,
			YearOfBirth: now.Year() - *e.Age}
		l.RequestID = NewID()
		l.Attempts++
		if l.Status == "token_needed" {
			w.Step, l.Status = "token", "token_requested"
		} else {
			w.Step, l.Status = "link", "linking"
		}
		w.RequestID = l.RequestID
		out = append(out, w)
	}
	return out
}

// LinkCallFailed returns a link to its previous step for a retry, or fails
// it after three attempts.
func (s *State) LinkCallFailed(requestID, reason string) {
	for _, l := range s.abdm().Links {
		if l.RequestID != requestID {
			continue
		}
		l.Error = reason
		switch {
		case l.Attempts >= 3:
			l.Status = "failed"
		case l.Status == "token_requested":
			l.Status = "token_needed"
		case l.Status == "linking":
			l.Status = "link_needed"
		}
	}
}

// LinkTokenIssued stores the token the gateway issued for a link request.
func (s *State) LinkTokenIssued(requestID, token, gatewayError string, now Instant) bool {
	for _, l := range s.abdm().Links {
		if l.RequestID != requestID || l.Status != "token_requested" {
			continue
		}
		if gatewayError != "" || token == "" {
			l.Status, l.Error = "failed", firstNonEmpty(gatewayError, "no link token")
		} else {
			l.LinkToken, l.Status, l.Error = token, "link_needed", ""
		}
		s.audit(systemActor, "abdm_link_token", l.EncounterID, now, map[string]any{"ok": l.Status == "link_needed"})
		return true
	}
	return false
}

// CareContextLinked records the gateway's answer to a link call.
func (s *State) CareContextLinked(requestID, gatewayError string, now Instant) bool {
	for _, l := range s.abdm().Links {
		if l.RequestID != requestID || l.Status != "linking" {
			continue
		}
		if gatewayError != "" {
			l.Status, l.Error = "failed", gatewayError
		} else {
			l.Status, l.Error = "linked", ""
		}
		s.audit(systemActor, "abdm_care_context_"+l.Status, l.EncounterID, now, map[string]any{"careContext": l.Reference})
		return true
	}
	return false
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ConsentNotice is what the gateway's consent notification carries.
type ConsentNotice struct {
	ConsentID, Status, RequestID string
	CareContexts, HITypes        []string
	From, To, EraseAt            time.Time
}

// ConsentNotified records or updates a consent. A revoked or expired
// consent stops any request for it that has not been sent yet.
func (s *State) ConsentNotified(n ConsentNotice, now Instant) *ABDMConsent {
	x := s.abdm()
	var c *ABDMConsent
	for _, existing := range x.Consents {
		if existing.ID == n.ConsentID {
			c = existing
		}
	}
	if c == nil {
		c = &ABDMConsent{ID: n.ConsentID}
		x.Consents = append(x.Consents, c)
	}
	c.Status, c.RequestID, c.Acked, c.At = n.Status, n.RequestID, false, now
	if len(n.CareContexts) > 0 {
		c.CareContexts, c.HITypes = n.CareContexts, n.HITypes
		c.From, c.To, c.EraseAt = At(n.From), At(n.To), At(n.EraseAt)
	}
	if c.Status != "GRANTED" {
		for _, r := range x.Requests {
			if r.ConsentID == c.ID && (r.Status == "queued" || r.Status == "acknowledged") {
				r.Status, r.Reason = "rejected", "consent "+c.Status
			}
		}
	}
	s.audit(systemActor, "abdm_consent_"+c.Status, "", now, map[string]any{"consentId": c.ID, "careContexts": len(c.CareContexts)})
	return c
}

// HIRequestNotice is what a health-information request carries.
type HIRequestNotice struct {
	TransactionID, ConsentID, RequestID, PushURL, PeerKey, PeerNonce string
	From, To, KeyExpiry                                              time.Time
}

// HIRequested queues a request, or records it as rejected with the reason.
// It is rejected unless its consent was granted to this HIP, is current,
// covers the requested dates, and its key has not expired.
func (s *State) HIRequested(n HIRequestNotice, now Instant) *HIRequest {
	x := s.abdm()
	for _, r := range x.Requests {
		if r.TransactionID == n.TransactionID {
			return r // redelivered
		}
	}
	r := &HIRequest{TransactionID: n.TransactionID, ConsentID: n.ConsentID, RequestID: n.RequestID, PushURL: n.PushURL,
		PeerKey: n.PeerKey, PeerNonce: n.PeerNonce, Status: "queued", At: now}
	var c *ABDMConsent
	for _, existing := range x.Consents {
		if existing.ID == n.ConsentID {
			c = existing
		}
	}
	switch {
	case c == nil:
		r.Status, r.Reason = "rejected", "unknown consent"
	case c.Status != "GRANTED":
		r.Status, r.Reason = "rejected", "consent "+c.Status
	case now.After(c.EraseAt.Time):
		r.Status, r.Reason = "rejected", "consent past its erase date"
	case n.From.Before(c.From.Time) || n.To.After(c.To.Time):
		r.Status, r.Reason = "rejected", "date range outside the consent"
	case !n.KeyExpiry.IsZero() && now.After(n.KeyExpiry):
		r.Status, r.Reason = "rejected", "key material expired"
	}
	x.Requests = append(x.Requests, r)
	s.audit(systemActor, "abdm_hi_request_"+r.Status, "", now, map[string]any{"consentId": n.ConsentID, "transactionId": n.TransactionID})
	return r
}

// TransferWork is one data request ready to send: the care contexts of its
// consent that are this facility's encounters.
type TransferWork struct {
	Request    HIRequest
	Encounters []string
	References []string
	Ack        bool // the on-request acknowledgement is still due
}

// ClaimTransfers returns requests whose acknowledgement or transfer is due.
func (s *State) ClaimTransfers() []TransferWork {
	if s.ABDM == nil {
		return nil
	}
	var out []TransferWork
	for _, r := range s.ABDM.Requests {
		if r.Status == "rejected" && !r.Acked {
			out = append(out, TransferWork{Request: *r, Ack: true})
			continue
		}
		if r.Status != "queued" && r.Status != "acknowledged" {
			continue
		}
		w := TransferWork{Request: *r, Ack: !r.Acked}
		for _, c := range s.ABDM.Consents {
			if c.ID != r.ConsentID {
				continue
			}
			for _, ref := range c.CareContexts {
				for _, l := range s.ABDM.Links {
					if l.Reference == ref && l.Status == "linked" {
						w.Encounters, w.References = append(w.Encounters, l.EncounterID), append(w.References, ref)
					}
				}
			}
		}
		r.Attempts++
		out = append(out, w)
	}
	return out
}

// TransferAcked marks the on-request acknowledgement as sent.
func (s *State) TransferAcked(transactionID string) {
	for _, r := range s.abdm().Requests {
		if r.TransactionID == transactionID {
			r.Acked = true
			if r.Status == "queued" {
				r.Status = "acknowledged"
			}
		}
	}
}

// TransferDone records a transfer's outcome; a failure is retried twice.
func (s *State) TransferDone(transactionID, failure string, now Instant) {
	for _, r := range s.abdm().Requests {
		if r.TransactionID != transactionID || r.Status != "acknowledged" {
			continue
		}
		if failure == "" {
			r.Status, r.DoneAt, r.Reason = "transferred", &now, ""
		} else if r.Attempts >= 3 {
			r.Status, r.DoneAt, r.Reason = "failed", &now, failure
		} else {
			r.Reason = failure
		}
		s.audit(systemActor, "abdm_transfer_"+r.Status, "", now, map[string]any{"transactionId": r.TransactionID,
			"consentId": r.ConsentID, "attempts": strconv.Itoa(r.Attempts)})
	}
}

// ConsentAckWork lists consent notifications still to acknowledge.
func (s *State) ConsentAckWork() []ABDMConsent {
	if s.ABDM == nil {
		return nil
	}
	var out []ABDMConsent
	for _, c := range s.ABDM.Consents {
		if !c.Acked {
			out = append(out, *c)
		}
	}
	return out
}

// ConsentAcked marks a consent notification as acknowledged.
func (s *State) ConsentAcked(consentID, requestID string) {
	for _, c := range s.abdm().Consents {
		if c.ID == consentID && c.RequestID == requestID {
			c.Acked = true
		}
	}
}

// LinkFor returns an encounter's care-context link, if any.
func (s *State) LinkFor(encounterID string) *CareContextLink {
	if s.ABDM == nil {
		return nil
	}
	i := slices.IndexFunc(s.ABDM.Links, func(l *CareContextLink) bool { return l.EncounterID == encounterID })
	if i < 0 {
		return nil
	}
	return s.ABDM.Links[i]
}
