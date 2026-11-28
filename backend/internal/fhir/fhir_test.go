package fhir

import (
	"encoding/json"
	"testing"
	"time"

	"pehli-saans/backend/internal/abdm"
	"pehli-saans/backend/internal/ward"
)

var nurse = ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}

func confirm(t *testing.T, s *ward.State, in ward.ProposalInput, wall time.Time) {
	t.Helper()
	now := s.Now(wall)
	in.SessionID = "fhir-test"
	p, err := s.Propose(nurse, in, now, wall)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Arm(wall); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmProposal(p, nurse, true, now); err != nil {
		t.Fatal(err)
	}
}

func record(t *testing.T, s *ward.State, bed int, wall time.Time, obs ...ward.ObservationInput) {
	t.Helper()
	confirm(t, s, ward.ProposalInput{Kind: "record", Entries: []ward.EntryInput{{Bed: bed, Observations: obs}}}, wall)
}

func stage(t *testing.T, s *ward.State, bed int, in ward.StageInput, wall time.Time) {
	t.Helper()
	confirm(t, s, ward.ProposalInput{Kind: "stage", Bed: bed, StageChange: &in}, wall)
}

// labouredWard charts Meena (bed 3) through labour and birth.
func labouredWard(t *testing.T) (*ward.State, *ward.Encounter, time.Time) {
	t.Helper()
	s := ward.DemoState()
	wall := time.Now()
	e := s.Encounters[2]
	record(t, s, 3, wall,
		ward.ObservationInput{Field: "fhr", Value: 140.0},
		ward.ObservationInput{Field: "pulse", Value: 88.0},
		ward.ObservationInput{Field: "bp", Value: map[string]any{"systolic": 150.0, "diastolic": 95.0}},
		ward.ObservationInput{Field: "temperature", Value: 37.1},
		ward.ObservationInput{Field: "contractions", Value: 4.0},
		ward.ObservationInput{Field: "duration", Value: 45.0},
		ward.ObservationInput{Field: "liquor", Value: "clear"},
	)
	if _, _, err := s.Advance(30, wall); err != nil {
		t.Fatal(err)
	}
	mode := "spontaneous vaginal"
	stage(t, s, 3, ward.StageInput{Stage: "birth", Birth: &ward.Birth{Cry: "cried", Sex: "female", Mode: &mode}}, wall)
	record(t, s, 3, wall,
		ward.ObservationInput{Field: "apgar1", Value: 8.0},
		ward.ObservationInput{Field: "apgar5", Value: 9.0},
		ward.ObservationInput{Field: "birth_weight", Value: 2900.0},
		ward.ObservationInput{Field: "blood_loss", Value: 250.0},
		ward.ObservationInput{Field: "oxytocin", Value: 10.0},
	)
	if _, err := s.LinkABHA(nurse, e.ID, ward.ABHAInput{Number: "91-2345-6789-0123", Address: "meena.devi@abdm"}, s.Now(wall)); err != nil {
		t.Fatal(err)
	}
	return s, e, wall
}

func build(t *testing.T, s *ward.State, e *ward.Encounter, wall time.Time) (Bundle, []map[string]any) {
	t.Helper()
	now := s.Now(wall)
	s.RefreshAlerts(now)
	rec, err := s.ExportRecord(e.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	bundle := Build(rec)
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var generic struct {
		Entry []struct {
			FullURL  string         `json:"fullUrl"`
			Resource map[string]any `json:"resource"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	resources := []map[string]any{}
	for _, entry := range generic.Entry {
		resources = append(resources, entry.Resource)
	}
	return bundle, resources
}

// collectRefs walks a decoded resource for every "reference" string.
func collectRefs(v any, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if s, ok := child.(string); ok && k == "reference" {
				*out = append(*out, s)
			}
			collectRefs(child, out)
		}
	case []any:
		for _, child := range x {
			collectRefs(child, out)
		}
	}
}

func TestDocumentBundleIsSelfContained(t *testing.T) {
	s, e, wall := labouredWard(t)
	bundle, resources := build(t, s, e, wall)
	if bundle.Type != "document" || bundle.ResourceType != "Bundle" || bundle.Identifier.Value == "" {
		t.Fatalf("bundle header: %+v", bundle)
	}
	if resources[0]["resourceType"] != "Composition" {
		t.Fatal("a document bundle starts with its Composition")
	}
	urls := map[string]bool{}
	for _, entry := range bundle.Entry {
		if urls[entry.FullURL] {
			t.Fatalf("duplicate fullUrl %s", entry.FullURL)
		}
		urls[entry.FullURL] = true
	}
	var refs []string
	for _, r := range resources {
		if r["resourceType"] == nil || r["id"] == nil {
			t.Fatalf("resource without type or id: %v", r)
		}
		collectRefs(r, &refs)
	}
	for _, r := range refs {
		if !urls[r] {
			t.Errorf("reference %s does not resolve inside the bundle", r)
		}
	}
	// Re-exporting gives the same resource IDs (stable for upserts).
	again, _ := build(t, s, e, wall)
	if again.Entry[1].FullURL != bundle.Entry[1].FullURL {
		t.Fatal("resource IDs must be stable across exports")
	}
}

func find(resources []map[string]any, kind, code string) map[string]any {
	for _, r := range resources {
		if r["resourceType"] != kind {
			continue
		}
		if code == "" {
			return r
		}
		c, _ := r["code"].(map[string]any)
		codings, _ := c["coding"].([]any)
		for _, x := range codings {
			if x.(map[string]any)["code"] == code {
				return r
			}
		}
	}
	return nil
}

func TestTerminologyAndValues(t *testing.T) {
	s, e, wall := labouredWard(t)
	_, resources := build(t, s, e, wall)
	var charted map[string]any
	for _, r := range resources {
		if c, ok := r["code"].(map[string]any); ok && r["resourceType"] == "Observation" &&
			c["coding"].([]any)[0].(map[string]any)["code"] == "55283-6" && r["valueQuantity"].(map[string]any)["value"] == 140.0 {
			charted = r
		}
	}
	if charted == nil {
		t.Fatal("charted FHR 140 missing")
	}
	q := charted["valueQuantity"].(map[string]any)
	if q["code"] != "/min" || q["system"] != UCUM || charted["category"].([]any)[0].(map[string]any)["coding"].([]any)[0].(map[string]any)["code"] != "exam" {
		t.Fatalf("FHR: %v", charted)
	}
	bp := find(resources, "Observation", "85354-9")
	components, _ := bp["component"].([]any)
	if len(components) != 2 {
		t.Fatalf("BP components: %v", bp)
	}
	sys := components[0].(map[string]any)
	if sys["code"].(map[string]any)["coding"].([]any)[0].(map[string]any)["code"] != "8480-6" ||
		sys["valueQuantity"].(map[string]any)["value"] != 150.0 {
		t.Fatalf("systolic: %v", sys)
	}
	if find(resources, "Observation", "1887-9")["valueCodeableConcept"].(map[string]any)["text"] == "" {
		t.Fatal("liquor needs a readable value")
	}
	contractions := find(resources, "Observation", "contractions-10min")
	if contractions["code"].(map[string]any)["coding"].([]any)[0].(map[string]any)["system"] != LocalCodes {
		t.Fatal("codes without a LOINC term use the local system")
	}
	if p := find(resources, "Observation", "11977-6"); p == nil || p["valueInteger"] != 2.0 {
		t.Fatalf("parity: %v", p)
	}
	med := find(resources, "MedicationAdministration", "")
	if med == nil || med["dosage"].(map[string]any)["dose"].(map[string]any)["value"] != 10.0 {
		t.Fatalf("oxytocin: %v", med)
	}
	// BP 150/95 raised review alerts; they travel as Flags.
	if find(resources, "Flag", "BP_SYSTOLIC_HIGH") == nil {
		t.Fatal("review alerts are exported as Flags")
	}
}

func TestMotherAndNewbornAreLinked(t *testing.T) {
	s, e, wall := labouredWard(t)
	_, resources := build(t, s, e, wall)
	var mother, baby, related map[string]any
	for _, r := range resources {
		switch r["resourceType"] {
		case "Patient":
			if r["gender"] == "female" && baby == nil && mother == nil {
				mother = r
			} else {
				baby = r
			}
		case "RelatedPerson":
			related = r
		}
	}
	if mother == nil || baby == nil || related == nil {
		t.Fatal("expected mother, newborn and RelatedPerson")
	}
	if related["patient"].(map[string]any)["reference"] != "urn:uuid:"+baby["id"].(string) {
		t.Fatal("RelatedPerson.patient must be the newborn")
	}
	rel := related["relationship"].([]any)[0].(map[string]any)["coding"].([]any)[0].(map[string]any)
	if rel["code"] != "NMTH" {
		t.Fatalf("relationship %v", rel)
	}
	link := mother["link"].([]any)[0].(map[string]any)
	if link["type"] != "seealso" || link["other"].(map[string]any)["reference"] != "urn:uuid:"+related["id"].(string) {
		t.Fatalf("mother link %v", link)
	}
	if baby["birthDate"] == "" || baby["_birthDate"] == nil {
		t.Fatal("newborn needs a birth date and time")
	}
	apgar := find(resources, "Observation", "9272-6")
	if apgar["subject"].(map[string]any)["reference"] != "urn:uuid:"+baby["id"].(string) || apgar["valueInteger"] != 8.0 {
		t.Fatalf("APGAR belongs to the newborn: %v", apgar)
	}
	if find(resources, "Observation", "81661-1")["subject"].(map[string]any)["reference"] != "urn:uuid:"+mother["id"].(string) {
		t.Fatal("blood loss belongs to the mother")
	}
	var abha bool
	for _, id := range mother["identifier"].([]any) {
		m := id.(map[string]any)
		if m["system"] == abdm.NumberSystem && m["value"] == "91-2345-6789-0123" {
			abha = true
		}
	}
	if !abha {
		t.Fatal("ABHA number with the ABDM identifier system")
	}
}

func TestAmendedAndVoidedObservations(t *testing.T) {
	s := ward.DemoState()
	wall := time.Now()
	e := s.Encounters[2]
	record(t, s, 3, wall, ward.ObservationInput{Field: "fhr", Value: 144.0}, ward.ObservationInput{Field: "pulse", Value: 90.0})
	var fhrID, pulseID string
	for _, o := range s.Observations {
		if o.EncounterID == e.ID && o.Field == "fhr" && o.Value == 144.0 {
			fhrID = o.ID
		}
		if o.EncounterID == e.ID && o.Field == "pulse" {
			pulseID = o.ID
		}
	}
	// expectedRevision is the encounter's revision.
	confirm(t, s, ward.ProposalInput{Kind: "amend", ObservationID: fhrID, ExpectedRevision: e.Revision, Value: 148.0, Reason: "misheard"}, wall)
	confirm(t, s, ward.ProposalInput{Kind: "void", ObservationID: pulseID, ExpectedRevision: e.Revision, Reason: "wrong bed"}, wall)
	_, resources := build(t, s, e, wall)
	var statuses []string
	for _, r := range resources {
		if r["resourceType"] != "Observation" {
			continue
		}
		code := r["code"].(map[string]any)["coding"].([]any)[0].(map[string]any)["code"]
		if code == "8867-4" {
			t.Fatal("a voided observation must not be exported")
		}
		if code == "55283-6" {
			statuses = append(statuses, r["status"].(string)+":"+formatValue(r))
		}
	}
	// The seeded 142 stays; 144 is replaced by its amendment.
	if len(statuses) != 2 || statuses[0] != "final:142" || statuses[1] != "amended:148" {
		t.Fatalf("FHR exports: %v", statuses)
	}
}

func formatValue(r map[string]any) string {
	q := r["valueQuantity"].(map[string]any)
	b, _ := json.Marshal(q["value"])
	return string(b)
}
