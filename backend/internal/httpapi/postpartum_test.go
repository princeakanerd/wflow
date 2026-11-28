package httpapi_test

import (
	"strings"
	"testing"

	"pehli-saans/backend/internal/ward"
)

// TestPostpartumMonitoring covers BFR-PPC-01–05 end to end: after birth the
// bed stays assigned, postpartum readings are charted by voice, the WHO
// E-MOTIVE trigger raises an alert, and breastfeeding is due within an hour.
func TestPostpartumMonitoring(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "pp", "transcript": "Bed 1 baby hua, 10:52, ladka, roya"}))).Encounters[0]
	if born.Stage != "birth" {
		t.Fatalf("stage %s", born.Stage)
	}
	// The bed is still held: postpartum readings go to the same mother.
	rec := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "pp", "transcript": "Bed 1 blood loss 350 ml and pulse 104"})))
	if len(rec.Observations) != 2 {
		t.Fatalf("postpartum readings: %+v", rec.Observations)
	}
	report := parsed[ward.EncounterReport](t, a.get(t, "/encounters/"+born.ID+"/report"))
	codes := map[string]bool{}
	for _, al := range report.Alerts {
		codes[al.Code] = al.Current
	}
	if !codes["PPH_TRIGGER"] {
		t.Fatalf("350 ml with pulse 104 must trigger the first-response bundle: %v", codes)
	}
	a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "pp", "transcript": "बेड 1, बच्चेदानी नरम"})))
	notes := a.get(t, "/notifications")
	if !strings.Contains(string(notes.body), "first-response bundle") || !strings.Contains(string(notes.body), "soft uterus") {
		t.Fatalf("notifications: %s", notes.body)
	}
	// Breastfeeding is due one hour after birth.
	a.post(t, "/demo/advance", map[string]int{"minutes": 70}).require(t, 200)
	due := parsed[struct {
		Tasks []ward.DueTask `json:"tasks"`
	}](t, a.get(t, "/due?fields=all"))
	found := false
	for _, task := range due.Tasks {
		found = found || task.Bed == 1 && task.Field == "breastfeeding" && task.Status == "overdue"
	}
	if !found {
		t.Fatalf("breastfeeding reminder missing: %+v", due.Tasks)
	}
	a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "pp", "transcript": "Bed 1 breastfeeding started"})))
	readback := a.post(t, "/voice/interpret", map[string]any{"sessionId": "pp2", "transcript": "Bed 1 APGAR 8 and 9"})
	if !strings.Contains(string(readback.body), "APGAR at 1 minute 8") || !strings.Contains(string(readback.body), "एक मिनट पर एपगार 8") {
		t.Fatalf("read-back: %s", readback.body)
	}
}
