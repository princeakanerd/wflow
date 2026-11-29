package ward

import (
	"testing"
	"time"
)

// TestHIRequestsOutsideTheConsentAreRefused: the push URL comes from the
// request, so these checks are what keep the record from going anywhere
// the mother did not agree to.
func TestHIRequestsOutsideTheConsentAreRefused(t *testing.T) {
	s := DemoState()
	now := At(time.Date(2026, 11, 29, 6, 0, 0, 0, time.UTC))
	s.ConsentNotified(ConsentNotice{ConsentID: "c1", Status: "GRANTED", CareContexts: []string{"LD-x"},
		From: now.Add(-48 * time.Hour), To: now.Add(time.Hour), EraseAt: now.Add(24 * time.Hour)}, now)
	ok := HIRequestNotice{ConsentID: "c1", From: now.Add(-24 * time.Hour), To: now.Time, KeyExpiry: now.Add(time.Hour)}
	cases := map[string]func(n *HIRequestNotice){
		"":                               func(*HIRequestNotice) {},
		"unknown consent":                func(n *HIRequestNotice) { n.ConsentID = "c2" },
		"date range outside the consent": func(n *HIRequestNotice) { n.From = now.Add(-72 * time.Hour) },
		"key material expired":           func(n *HIRequestNotice) { n.KeyExpiry = now.Add(-time.Minute) },
	}
	i := 0
	for reason, mutate := range cases {
		n := ok
		i++
		n.TransactionID = "t" + string(rune('0'+i))
		mutate(&n)
		r := s.HIRequested(n, now)
		if reason == "" && r.Status != "queued" || reason != "" && (r.Status != "rejected" || r.Reason != reason) {
			t.Errorf("%q: %s %s", reason, r.Status, r.Reason)
		}
	}
	late := ok
	late.TransactionID = "late"
	if r := s.HIRequested(late, At(now.Add(25*time.Hour))); r.Reason != "consent past its erase date" {
		t.Errorf("after the erase date: %s", r.Reason)
	}
	s.ConsentNotified(ConsentNotice{ConsentID: "c1", Status: "REVOKED"}, now)
	for _, r := range s.ABDM.Requests {
		if r.Status == "queued" {
			t.Fatal("revoking a consent stops its queued requests")
		}
	}
}
