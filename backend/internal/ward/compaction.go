package ward

import "time"

// CompactProposals removes finished proposals (confirmed, cancelled or
// expired) whose reply window closed before cutoff, and returns them for
// archiving [BFR-NXT-08]. Every request decodes the snapshot, and finished
// proposals were 54% of it after the one-hour soak. Pending proposals and
// recent finished ones (still needed by "undo the last entry") stay.
func (s *State) CompactProposals(cutoff time.Time) []*Proposal {
	var keep, gone []*Proposal
	for _, p := range s.Proposals {
		if p.Status != "pending" && p.ExpiresAtMS < cutoff.UnixMilli() {
			gone = append(gone, p)
			continue
		}
		keep = append(keep, p)
	}
	if len(gone) == 0 {
		return nil
	}
	if s.ArchivedProposals == nil {
		s.ArchivedProposals = map[string]int{}
	}
	for _, p := range gone {
		s.ArchivedProposals[p.Status]++
		s.ArchivedProposals["source:"+p.Source.Kind]++
	}
	if keep == nil {
		keep = []*Proposal{}
	}
	s.Proposals = keep
	return gone
}
