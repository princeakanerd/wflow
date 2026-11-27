package ward

import (
	"testing"
	"time"
)

func TestExpireProposalsMarksOnlyLapsedPending(t *testing.T) {
	s := DemoState()
	wall := time.Now()
	now := s.Now(wall)
	in := ProposalInput{Kind: "record", SessionID: "exp", Entries: []EntryInput{
		{Bed: 1, Observations: []ObservationInput{{Field: "fhr", Value: 140}}}}}
	p, err := s.Propose(nurse, in, now, wall)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.ExpireProposals(now, wall.Add(time.Minute)); len(got) != 0 || p.Status != "pending" {
		t.Fatalf("expired too early: %v %s", got, p.Status)
	}
	got := s.ExpireProposals(now, wall.Add(3*time.Minute))
	if len(got) != 1 || got[0] != p.ID || p.Status != "expired" {
		t.Fatalf("not expired: %v %s", got, p.Status)
	}
	if again := s.ExpireProposals(now, wall.Add(4*time.Minute)); len(again) != 0 {
		t.Fatalf("expired twice: %v", again)
	}
	if last := s.Audit[len(s.Audit)-1]; last["type"] != "proposal_expired" || last["proposalId"] != p.ID {
		t.Fatalf("expiry not audited: %v", last)
	}
	_, err = s.PendingProposal(nurse, p.ID, ProposalRef{"exp", 1}, wall.Add(4*time.Minute))
	requireFault(t, err, "PROPOSAL_EXPIRED")
	// A new proposal for the same session is allowed once the old one expired.
	if _, err := s.Propose(nurse, in, now, wall.Add(4*time.Minute)); err != nil {
		t.Fatalf("session blocked by an expired proposal: %v", err)
	}
}
