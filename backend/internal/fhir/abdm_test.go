package fhir

import (
	"encoding/json"
	"strings"
	"testing"
)

func profiled(t *testing.T, f Facility) (Bundle, []map[string]any) {
	t.Helper()
	s, e, wall := labouredWard(t)
	b, _ := build(t, s, e, wall)
	pb := ProfileABDM(b, f)
	raw, err := json.Marshal(pb)
	if err != nil {
		t.Fatal(err)
	}
	var generic struct {
		Entry []struct {
			Resource map[string]any `json:"resource"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, e := range generic.Entry {
		out = append(out, e.Resource)
	}
	return pb, out
}

func profilesOf(r map[string]any) []any {
	m, _ := r["meta"].(map[string]any)
	p, _ := m["profile"].([]any)
	return p
}

// TestABDMDischargeSummaryProfile checks the published NRCeS constraints
// (ndhm.in 6.5.0) the profiled bundle claims to meet [BFR-FHR-04].
func TestABDMDischargeSummaryProfile(t *testing.T) {
	b, resources := profiled(t, Facility{HFRID: "IN0910000123"})
	// DocumentBundle: meta.versionId, identifier system and value, document, timestamp.
	if b.Meta.VersionID != "1" || b.Meta.Profile[0] != ProfileDocumentBundle || b.Identifier.System == "" ||
		b.Identifier.Value == "" || b.Type != "document" || b.Timestamp == "" {
		t.Fatalf("bundle: %+v", b.Meta)
	}
	comp := resources[0]
	if comp["resourceType"] != "Composition" || profilesOf(comp)[0] != ProfileDischargeSummary {
		t.Fatal("the first entry is the profiled Composition (bdl-11)")
	}
	typ := comp["type"].(map[string]any)["coding"].([]any)[0].(map[string]any)
	if typ["system"] != SNOMED || typ["code"] != "373942005" || typ["display"] != "Discharge summary" {
		t.Fatalf("composition type %v", typ)
	}
	if comp["custodian"] == nil || len(comp["author"].([]any)) == 0 {
		t.Fatal("author and custodian")
	}
	var exam map[string]any
	titles := []string{}
	for _, s := range comp["section"].([]any) {
		sec := s.(map[string]any)
		titles = append(titles, sec["title"].(string))
		if sec["title"] == "Physical examination" {
			exam = sec
		}
	}
	if exam == nil || exam["code"].(map[string]any)["coding"].([]any)[0].(map[string]any)["code"] != "425044008" {
		t.Fatalf("sections %v", titles)
	}
	if strings.Count(strings.Join(titles, "|"), "Physical examination") != 1 {
		t.Fatalf("labour, birth and postpartum merge into one examination section: %v", titles)
	}

	var patients, orgs, loincObs, profiledObs int
	for _, r := range resources {
		switch r["resourceType"] {
		case "Patient":
			patients++
			if profilesOf(r)[0] != ProfilePatient {
				t.Error("patient profile")
			}
			ids := r["identifier"].([]any)
			if len(ids) == 0 {
				t.Fatal("NRCeS Patient needs an identifier (1..*)")
			}
			for _, x := range ids {
				id := x.(map[string]any)
				c := id["type"].(map[string]any)["coding"].([]any)[0].(map[string]any)
				if c["system"] == nil || c["code"] == nil || c["display"] == nil || id["value"] == "" {
					t.Errorf("identifier.type.coding needs system, code and display: %v", id)
				}
			}
		case "Organization":
			orgs++
			id := r["identifier"].([]any)[0].(map[string]any)
			if id["system"] != HFRSystem || id["value"] != "IN0910000123" || r["type"] == nil || r["name"] == "" {
				t.Errorf("organization: %v", r)
			}
		case "Observation":
			code := r["code"].(map[string]any)["coding"].([]any)[0].(map[string]any)
			if code["system"] == LOINC {
				loincObs++
				if code["display"] == nil || code["display"] == "" {
					t.Errorf("LOINC slice needs a display: %v", code)
				}
			}
			if len(profilesOf(r)) > 0 {
				profiledObs++
				if code["system"] != LOINC {
					t.Errorf("only LOINC-coded observations claim the profile: %v", code)
				}
			}
		}
	}
	if patients != 2 || orgs != 1 || loincObs == 0 || profiledObs != loincObs {
		t.Fatalf("patients %d orgs %d loinc %d profiled %d", patients, orgs, loincObs, profiledObs)
	}
}

func TestABDMWithoutRegistryIDUsesALocalIdentifier(t *testing.T) {
	_, resources := profiled(t, Facility{})
	for _, r := range resources {
		if r["resourceType"] == "Organization" {
			id := r["identifier"].([]any)[0].(map[string]any)
			if id["system"] != "urn:pehli-saans:facility" ||
				id["type"].(map[string]any)["coding"].([]any)[0].(map[string]any)["code"] != "OIN" {
				t.Fatalf("local facility identifier: %v", id)
			}
		}
	}
}

func TestPlainExportIsUnchangedByProfiling(t *testing.T) {
	s, e, wall := labouredWard(t)
	b, _ := build(t, s, e, wall)
	before, _ := json.Marshal(b)
	_ = ProfileABDM(b, Facility{})
	after, _ := json.Marshal(b)
	if string(before) != string(after) {
		t.Fatal("profiling must not mutate the plain bundle")
	}
	if strings.Contains(string(before), "nrces.in") || strings.Contains(string(before), `"versionId"`) {
		t.Fatal("the plain export claims no ABDM profile")
	}
}
