package fhir

import (
	"slices"
	"strings"

	"pehli-saans/backend/internal/abdm"
)

// ABDM profiling [BFR-FHR-04]. ABDM exchanges a referral or transfer out of
// the labour room as a DischargeSummaryRecord document (NRCeS FHIR
// Implementation Guide for ABDM, package ndhm.in 6.5.0). ProfileABDM turns
// the plain R4 labour record into that shape. It claims an NRCeS profile
// only on resources it makes meet that profile's published constraints:
//
//   - Bundle (DocumentBundle): meta.versionId, identifier, timestamp.
//   - Composition (DischargeSummaryRecord): SNOMED CT 373942005 "Discharge
//     summary"; the labour, birth and postpartum readings in the profile's
//     PhysicalExamination section (SNOMED CT 425044008); custodian.
//   - Patient: every identifier typed (v2-0203 MR for the facility record,
//     the NRCeS ABHA code for the ABHA number and address).
//   - Organization: a typed identifier (the Health Facility Registry ID
//     when configured) and organization-type "prov".
//   - Observation: those coded in LOINC (the profile's LOINC slice). Readings
//     with no LOINC term stay plain R4 observations, unprofiled.
//
// Everything else (Encounter, RelatedPerson, MedicationAdministration,
// Flag) is valid R4 without a profile claim. Conformance is checked with
// the HL7 validator against the ndhm.in package (docs/FHIR_VALIDATION.md).

// NRCeS profile canonicals, ndhm.in 6.5.0.
const (
	nrces                   = "https://nrces.in/ndhm/fhir/r4/StructureDefinition/"
	ProfileDocumentBundle   = nrces + "DocumentBundle"
	ProfileDischargeSummary = nrces + "DischargeSummaryRecord"
	ProfilePatient          = nrces + "Patient"
	ProfileOrganization     = nrces + "Organization"
	ProfileObservation      = nrces + "Observation"

	SNOMED            = "http://snomed.info/sct"
	identifierTypes   = "https://nrces.in/ndhm/fhir/r4/CodeSystem/ndhm-identifier-type-code"
	v20203            = "http://terminology.hl7.org/CodeSystem/v2-0203"
	organizationTypes = "http://terminology.hl7.org/CodeSystem/organization-type"
	// HFRSystem is the identifier system of ABDM's Health Facility
	// Registry, as used in NRCeS examples.
	HFRSystem = "https://facility.ndhm.gov.in"
)

// Facility identifies the facility for ABDM: its Health Facility Registry
// ID once registered, else none (a local identifier is used).
type Facility struct {
	HFRID string
}

func coded(system, code, display string) *CodeableConcept {
	return &CodeableConcept{Coding: []Coding{{System: system, Code: code, Display: display}}}
}

// abdmSections maps the record's sections onto the profile. The labour,
// birth and postpartum readings are the physical examination; the others
// are open sections (the profile's section slicing is open).
var abdmSections = map[string]struct {
	title string
	code  *CodeableConcept
}{
	"Labour":        {"Physical examination", coded(SNOMED, "425044008", "Physical exam section")},
	"Birth":         {"Physical examination", coded(SNOMED, "425044008", "Physical exam section")},
	"Postpartum":    {"Physical examination", coded(SNOMED, "425044008", "Physical exam section")},
	"Medications":   {"Medications administered", coded(LOINC, "29549-3", "Medication administered Narrative")},
	"Newborn":       {"Newborn", nil},
	"Review alerts": {"Review alerts", nil},
}

// ProfileABDM returns the bundle profiled for ABDM exchange.
func ProfileABDM(b Bundle, f Facility) Bundle {
	out := b
	out.Meta = Meta{VersionID: "1", LastUpdated: b.Meta.LastUpdated, Profile: []string{ProfileDocumentBundle}}
	out.Entry = make([]Entry, len(b.Entry))
	var org Reference
	for i, e := range b.Entry {
		switch r := e.Resource.(type) {
		case Organization:
			r.Meta = &Meta{Profile: []string{ProfileOrganization}}
			r.Type = []CodeableConcept{*coded(organizationTypes, "prov", "Healthcare Provider")}
			if f.HFRID != "" {
				r.Identifier = []Identifier{{Type: coded(identifierTypes, "NHRR", "National Health Resource Repository (NHRR) ID"),
					System: HFRSystem, Value: f.HFRID}}
			} else {
				r.Identifier = []Identifier{{Type: coded(identifierTypes, "OIN", "Other identifier"),
					System: "urn:pehli-saans:facility", Value: r.ID}}
			}
			org = ref(r.ID)
			e.Resource = r
		case Patient:
			r.Meta = &Meta{Profile: []string{ProfilePatient}}
			r.Identifier = abdmIdentifiers(r)
			e.Resource = r
		case Observation:
			if len(r.Code.Coding) > 0 && r.Code.Coding[0].System == LOINC {
				r.Meta = &Meta{Profile: []string{ProfileObservation}}
			}
			e.Resource = r
		}
		out.Entry[i] = e
	}
	if comp, ok := out.Entry[0].Resource.(Composition); ok {
		comp.Meta = &Meta{Profile: []string{ProfileDischargeSummary}}
		comp.Identifier = &Identifier{System: "urn:ietf:rfc:3986", Value: "urn:uuid:" + comp.ID}
		comp.Type = *coded(SNOMED, "373942005", "Discharge summary")
		if org.Reference != "" {
			comp.Custodian = &org
		}
		comp.Section = abdmSectionsOf(comp.Section)
		out.Entry[0].Resource = comp
	}
	return out
}

func abdmSectionsOf(in []Section) []Section {
	var out []Section
	index := map[string]int{}
	for _, s := range in {
		m, ok := abdmSections[s.Title]
		if !ok {
			out = append(out, s)
			continue
		}
		if i, seen := index[m.title]; seen {
			out[i].Entry = append(out[i].Entry, s.Entry...)
			continue
		}
		index[m.title] = len(out)
		out = append(out, Section{Title: m.title, Code: m.code, Text: s.Text, Entry: slices.Clone(s.Entry)})
	}
	return out
}

// abdmIdentifiers types every identifier, as the NRCeS Patient profile
// requires: the facility record as v2-0203 MR, the ABHA number and address
// with the NRCeS ABHA code. A patient without one gets the record's own ID
// as her medical record number, because the profile needs at least one.
func abdmIdentifiers(p Patient) []Identifier {
	var out []Identifier
	for _, id := range p.Identifier {
		switch {
		case id.System == abdm.NumberSystem:
			id.Type = coded(identifierTypes, "ABHA", "Ayushman Bharat Health Account (ABHA) ID")
		case id.Type != nil && strings.HasPrefix(id.Type.Text, "ABHA address"):
			id.Type = coded(identifierTypes, "ABHA", "Ayushman Bharat Health Account (ABHA) ID")
			id.Type.Text = "ABHA address"
		default:
			id.Type = coded(v20203, "MR", "Medical record number")
		}
		out = append(out, id)
	}
	if !hasMR(out) {
		out = append([]Identifier{{Type: coded(v20203, "MR", "Medical record number"),
			System: "urn:pehli-saans:patient", Value: p.ID}}, out...)
	}
	return out
}

func hasMR(ids []Identifier) bool {
	for _, id := range ids {
		if id.Type != nil && len(id.Type.Coding) > 0 && id.Type.Coding[0].Code == "MR" {
			return true
		}
	}
	return false
}
