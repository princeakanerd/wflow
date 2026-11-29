// Package fhir exports a labour encounter as an HL7 FHIR R4 document Bundle
// [BFR-FHR], so the chart can travel to a referral hospital, a public-health
// registry or the ABDM health-information exchange without retyping.
//
// Terminology: LOINC where a code exists and was checked against the LOINC
// database (fetal heart rate 55283-6, cervical dilation 115641-3, measured
// blood loss 81661-1, Apgar 9272-6/9274-2, birth weight 8339-4, amniotic
// fluid appearance 1887-9, parity 11977-6, delivery time 93857-1) and the
// FHIR vital-signs codes for pulse, blood pressure and temperature.
// Contraction count, contraction duration, uterine tone and skin-to-skin
// contact have no LOINC term, so they use this product's own code system
// rather than an invented code.
//
// Mother and newborn are linked as the HL7 Longitudinal Maternal & Infant
// Health IG expects: a RelatedPerson (natural mother, v3-RoleCode NMTH)
// whose patient is the newborn, referenced from the mother's Patient.link.
package fhir

import (
	"crypto/sha1"
	"fmt"
	"slices"
	"time"

	"pehli-saans/backend/internal/abdm"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/ward"
)

const (
	LOINC      = "http://loinc.org"
	UCUM       = "http://unitsofmeasure.org"
	LocalCodes = "urn:pehli-saans:codes:labour"
	roleCode   = "http://terminology.hl7.org/CodeSystem/v3-RoleCode"
	obsCat     = "http://terminology.hl7.org/CodeSystem/observation-category"
	actCode    = "http://terminology.hl7.org/CodeSystem/v3-ActCode"
	flagCat    = "http://terminology.hl7.org/CodeSystem/flag-category"
	birthTime  = "http://hl7.org/fhir/StructureDefinition/patient-birthTime"
	MediaType  = "application/fhir+json"
)

type Coding struct {
	System  string `json:"system,omitempty"`
	Code    string `json:"code,omitempty"`
	Display string `json:"display,omitempty"`
}

type CodeableConcept struct {
	Coding []Coding `json:"coding,omitempty"`
	Text   string   `json:"text,omitempty"`
}

type Reference struct {
	Reference string `json:"reference,omitempty"`
	Display   string `json:"display,omitempty"`
}

type Identifier struct {
	Type   *CodeableConcept `json:"type,omitempty"`
	System string           `json:"system,omitempty"`
	Value  string           `json:"value"`
}

type Quantity struct {
	Value  float64 `json:"value"`
	Unit   string  `json:"unit,omitempty"`
	System string  `json:"system,omitempty"`
	Code   string  `json:"code,omitempty"`
}

type Period struct {
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
}

type HumanName struct {
	Text string `json:"text"`
}

type Extension struct {
	URL           string `json:"url"`
	ValueDateTime string `json:"valueDateTime,omitempty"`
}

type PatientLink struct {
	Other Reference `json:"other"`
	Type  string    `json:"type"`
}

type Patient struct {
	ResourceType string        `json:"resourceType"`
	ID           string        `json:"id"`
	Meta         *Meta         `json:"meta,omitempty"`
	Identifier   []Identifier  `json:"identifier,omitempty"`
	Name         []HumanName   `json:"name"`
	Gender       string        `json:"gender"`
	BirthDate    string        `json:"birthDate,omitempty"`
	BirthDateExt *BirthDateExt `json:"_birthDate,omitempty"`
	Link         []PatientLink `json:"link,omitempty"`
}

// BirthDateExt carries the time of birth on Patient.birthDate.
type BirthDateExt struct {
	Extension []Extension `json:"extension"`
}

type RelatedPerson struct {
	ResourceType string            `json:"resourceType"`
	ID           string            `json:"id"`
	Patient      Reference         `json:"patient"`
	Relationship []CodeableConcept `json:"relationship"`
	Name         []HumanName       `json:"name"`
}

type Organization struct {
	ResourceType string            `json:"resourceType"`
	ID           string            `json:"id"`
	Meta         *Meta             `json:"meta,omitempty"`
	Identifier   []Identifier      `json:"identifier,omitempty"`
	Type         []CodeableConcept `json:"type,omitempty"`
	Name         string            `json:"name"`
}

type EncounterLocation struct {
	Location Reference `json:"location"`
}

type Encounter struct {
	ResourceType    string              `json:"resourceType"`
	ID              string              `json:"id"`
	Status          string              `json:"status"`
	Class           Coding              `json:"class"`
	Type            []CodeableConcept   `json:"type"`
	Subject         Reference           `json:"subject"`
	Period          Period              `json:"period"`
	Location        []EncounterLocation `json:"location,omitempty"`
	ServiceProvider Reference           `json:"serviceProvider"`
}

type Component struct {
	Code          CodeableConcept `json:"code"`
	ValueQuantity *Quantity       `json:"valueQuantity,omitempty"`
}

type Observation struct {
	ResourceType         string            `json:"resourceType"`
	ID                   string            `json:"id"`
	Meta                 *Meta             `json:"meta,omitempty"`
	Status               string            `json:"status"`
	Category             []CodeableConcept `json:"category"`
	Code                 CodeableConcept   `json:"code"`
	Subject              Reference         `json:"subject"`
	Encounter            Reference         `json:"encounter"`
	EffectiveDateTime    string            `json:"effectiveDateTime"`
	Issued               string            `json:"issued,omitempty"`
	ValueQuantity        *Quantity         `json:"valueQuantity,omitempty"`
	ValueCodeableConcept *CodeableConcept  `json:"valueCodeableConcept,omitempty"`
	ValueString          *string           `json:"valueString,omitempty"`
	ValueInteger         *int              `json:"valueInteger,omitempty"`
	ValueDateTime        string            `json:"valueDateTime,omitempty"`
	Component            []Component       `json:"component,omitempty"`
	Note                 []Annotation      `json:"note,omitempty"`
}

type Annotation struct {
	Text string `json:"text"`
}

type Dosage struct {
	Dose Quantity `json:"dose"`
}

type MedicationAdministration struct {
	ResourceType              string          `json:"resourceType"`
	ID                        string          `json:"id"`
	Status                    string          `json:"status"`
	MedicationCodeableConcept CodeableConcept `json:"medicationCodeableConcept"`
	Subject                   Reference       `json:"subject"`
	Context                   Reference       `json:"context"`
	EffectiveDateTime         string          `json:"effectiveDateTime"`
	Dosage                    Dosage          `json:"dosage"`
}

type Flag struct {
	ResourceType string            `json:"resourceType"`
	ID           string            `json:"id"`
	Status       string            `json:"status"`
	Category     []CodeableConcept `json:"category"`
	Code         CodeableConcept   `json:"code"`
	Subject      Reference         `json:"subject"`
	Period       Period            `json:"period"`
	Encounter    Reference         `json:"encounter"`
}

type Section struct {
	Title string           `json:"title"`
	Code  *CodeableConcept `json:"code,omitempty"`
	Text  *Narrative       `json:"text,omitempty"`
	Entry []Reference      `json:"entry,omitempty"`
}

type Narrative struct {
	Status string `json:"status"`
	Div    string `json:"div"`
}

type Composition struct {
	ResourceType string          `json:"resourceType"`
	ID           string          `json:"id"`
	Meta         *Meta           `json:"meta,omitempty"`
	Identifier   *Identifier     `json:"identifier,omitempty"`
	Status       string          `json:"status"`
	Type         CodeableConcept `json:"type"`
	Subject      Reference       `json:"subject"`
	Encounter    Reference       `json:"encounter"`
	Date         string          `json:"date"`
	Author       []Reference     `json:"author"`
	Title        string          `json:"title"`
	Custodian    *Reference      `json:"custodian,omitempty"`
	Section      []Section       `json:"section"`
}

type Entry struct {
	FullURL  string `json:"fullUrl"`
	Resource any    `json:"resource"`
}

type Meta struct {
	VersionID   string   `json:"versionId,omitempty"`
	LastUpdated string   `json:"lastUpdated,omitempty"`
	Profile     []string `json:"profile,omitempty"`
}

type Bundle struct {
	ResourceType string     `json:"resourceType"`
	ID           string     `json:"id"`
	Meta         Meta       `json:"meta"`
	Identifier   Identifier `json:"identifier"`
	Type         string     `json:"type"`
	Timestamp    string     `json:"timestamp"`
	Entry        []Entry    `json:"entry"`
}

// code describes how one charted field maps to FHIR.
type code struct {
	system, code, display string
	category              string // vital-signs or exam
	unit, ucum            string
	newborn               bool
	kind                  string // quantity, integer, concept, text
}

var codes = map[string]code{
	"fhr":           {LOINC, "55283-6", "Fetal Heart rate", "exam", "beats/min", "/min", false, "quantity"},
	"pulse":         {LOINC, "8867-4", "Heart rate", "vital-signs", "beats/min", "/min", false, "quantity"},
	"temperature":   {LOINC, "8310-5", "Body temperature", "vital-signs", "°C", "Cel", false, "quantity"},
	"dilation":      {LOINC, "115641-3", "Cervical dilation [Length]", "exam", "cm", "cm", false, "quantity"},
	"contractions":  {LocalCodes, "contractions-10min", "Uterine contractions in 10 minutes", "exam", "per 10 min", "", false, "quantity"},
	"duration":      {LocalCodes, "contraction-duration", "Uterine contraction duration", "exam", "s", "s", false, "quantity"},
	"liquor":        {LOINC, "1887-9", "Appearance of Amniotic fluid", "exam", "", "", false, "concept"},
	"blood_loss":    {LOINC, "81661-1", "Blood loss [Volume] Measured", "exam", "mL", "mL", false, "quantity"},
	"uterine_tone":  {LocalCodes, "uterine-tone", "Uterine tone", "exam", "", "", false, "concept"},
	"apgar1":        {LOINC, "9272-6", "1 minute Apgar Score", "exam", "", "", true, "integer"},
	"apgar5":        {LOINC, "9274-2", "5 minute Apgar Score", "exam", "", "", true, "integer"},
	"birth_weight":  {LOINC, "8339-4", "Birth weight Measured", "exam", "g", "g", true, "quantity"},
	"breastfeeding": {LOINC, "63895-7", "Breastfeeding status", "exam", "", "", false, "concept"},
	"skin_to_skin":  {LocalCodes, "skin-to-skin", "Skin-to-skin contact", "exam", "", "", true, "concept"},
	"assessment":    {LocalCodes, "clinical-assessment", "Clinical assessment", "exam", "", "", false, "text"},
	"plan":          {LocalCodes, "care-plan", "Plan of care", "exam", "", "", false, "text"},
}

// uuid derives a stable RFC 4122 version-5 style UUID from a name, so
// exporting the same encounter twice yields the same resource IDs.
func uuid(name string) string {
	h := sha1.Sum([]byte("pehli-saans/fhir/" + name))
	h[6] = h[6]&0x0f | 0x50
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

func ts(t ward.Instant) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func ref(id string) Reference { return Reference{Reference: "urn:uuid:" + id} }

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	}
	return 0, false
}

type builder struct {
	entries  []Entry
	sections map[string][]Reference
	order    []string
}

func (b *builder) add(id string, resource any, section string) Reference {
	b.entries = append(b.entries, Entry{FullURL: "urn:uuid:" + id, Resource: resource})
	r := ref(id)
	if section != "" {
		if _, ok := b.sections[section]; !ok {
			b.order = append(b.order, section)
		}
		b.sections[section] = append(b.sections[section], r)
	}
	return r
}

// Build turns an export record into a FHIR R4 document Bundle.
func Build(rec ward.ExportRecord) Bundle {
	e := rec.Encounter
	b := &builder{sections: map[string][]Reference{}}
	org := uuid("organization/" + rec.Facility)
	mother := uuid("patient/" + e.ID)
	enc := uuid("encounter/" + e.ID)
	b.add(org, Organization{ResourceType: "Organization", ID: org, Name: rec.Facility}, "")

	mp := Patient{ResourceType: "Patient", ID: mother, Name: []HumanName{{Text: e.Name}}, Gender: "female"}
	if e.RegistrationID != nil {
		mp.Identifier = append(mp.Identifier, Identifier{Type: &CodeableConcept{Text: "Facility registration number"},
			System: "urn:pehli-saans:registration", Value: *e.RegistrationID})
	}
	if e.ABHA != nil && e.ABHA.Number != "" {
		mp.Identifier = append(mp.Identifier, Identifier{Type: &CodeableConcept{Text: "ABHA number"},
			System: abdm.NumberSystem, Value: e.ABHA.Number})
	}
	if e.ABHA != nil && e.ABHA.Address != "" {
		mp.Identifier = append(mp.Identifier, Identifier{Type: &CodeableConcept{Text: "ABHA address"}, Value: e.ABHA.Address})
	}

	status, period := "in-progress", Period{Start: ts(e.AdmittedAt)}
	if e.Stage == "closed" || e.Stage == "transferred" {
		status, period.End = "finished", ts(e.StageHistory[len(e.StageHistory)-1].EffectiveAt)
	}
	encounter := Encounter{ResourceType: "Encounter", ID: enc, Status: status,
		Class: Coding{System: actCode, Code: "IMP", Display: "inpatient encounter"},
		Type:  []CodeableConcept{{Text: "Labour and delivery"}}, Subject: ref(mother), Period: period,
		ServiceProvider: ref(org)}
	if rec.Bed > 0 {
		encounter.Location = []EncounterLocation{{Location: Reference{Display: fmt.Sprintf("Labour room bed %d", rec.Bed)}}}
	}

	var newborn string
	if rec.Birth != nil {
		newborn = uuid("newborn/" + e.ID)
		gender := "unknown"
		if rec.Birth.Birth != nil && (rec.Birth.Birth.Sex == "male" || rec.Birth.Birth.Sex == "female") {
			gender = rec.Birth.Birth.Sex
		}
		loc, err := time.LoadLocation(rec.Timezone)
		if err != nil {
			loc = time.UTC
		}
		child := Patient{ResourceType: "Patient", ID: newborn, Name: []HumanName{{Text: "Baby of " + e.Name}},
			Gender: gender, BirthDate: rec.Birth.EffectiveAt.In(loc).Format("2006-01-02"),
			BirthDateExt: &BirthDateExt{Extension: []Extension{{URL: birthTime, ValueDateTime: ts(rec.Birth.EffectiveAt)}}}}
		mom := uuid("relatedperson/" + e.ID)
		mp.Link = []PatientLink{{Other: ref(mom), Type: "seealso"}}
		b.add(mother, mp, "")
		b.add(newborn, child, "Newborn")
		b.add(mom, RelatedPerson{ResourceType: "RelatedPerson", ID: mom, Patient: ref(newborn),
			Relationship: []CodeableConcept{{Coding: []Coding{{System: roleCode, Code: "NMTH", Display: "natural mother"}}}},
			Name:         []HumanName{{Text: e.Name}}}, "")
	} else {
		b.add(mother, mp, "")
	}
	b.add(enc, encounter, "")

	category := func(c string) []CodeableConcept {
		display := map[string]string{"vital-signs": "Vital Signs", "exam": "Exam"}[c]
		return []CodeableConcept{{Coding: []Coding{{System: obsCat, Code: c, Display: display}}}}
	}
	if e.Parity != nil {
		id, p := uuid("parity/"+e.ID), *e.Parity
		b.add(id, Observation{ResourceType: "Observation", ID: id, Status: "final", Category: category("exam"),
			Code:    CodeableConcept{Coding: []Coding{{System: LOINC, Code: "11977-6", Display: "[#] Parity"}}},
			Subject: ref(mother), Encounter: ref(enc), EffectiveDateTime: ts(e.AdmittedAt), ValueInteger: &p}, "Labour")
	}
	if rec.Birth != nil {
		id := uuid("delivery/" + e.ID)
		o := Observation{ResourceType: "Observation", ID: id, Status: "final", Category: category("exam"),
			Code:    CodeableConcept{Coding: []Coding{{System: LOINC, Code: "93857-1", Display: "Date and time of obstetric delivery"}}},
			Subject: ref(mother), Encounter: ref(enc), EffectiveDateTime: ts(rec.Birth.EffectiveAt),
			ValueDateTime: ts(rec.Birth.EffectiveAt)}
		if rec.Birth.Birth != nil && rec.Birth.Birth.Mode != nil {
			o.Note = []Annotation{{Text: "Mode of birth: " + *rec.Birth.Birth.Mode}}
		}
		b.add(id, o, "Birth")
	}

	en := i18n.English()
	for _, o := range rec.Observations {
		id := uuid("observation/" + o.ID)
		if o.Field == "oxytocin" {
			v, _ := number(o.Value)
			b.add(id, MedicationAdministration{ResourceType: "MedicationAdministration", ID: id, Status: "completed",
				MedicationCodeableConcept: CodeableConcept{Text: "Oxytocin"}, Subject: ref(mother), Context: ref(enc),
				EffectiveDateTime: ts(o.ObservedAt), Dosage: Dosage{Dose: Quantity{Value: v, Unit: "IU", System: UCUM, Code: "[iU]"}}},
				"Medications")
			continue
		}
		c, ok := codes[o.Field]
		if !ok && o.Field != "bp" {
			continue
		}
		obs := Observation{ResourceType: "Observation", ID: id, Status: "final", Subject: ref(mother),
			Encounter: ref(enc), EffectiveDateTime: ts(o.ObservedAt), Issued: ts(o.RecordedAt)}
		if o.Revision > 1 {
			obs.Status = "amended"
		}
		section := "Labour"
		if o.Field == "bp" {
			sys, dia := bp(o.Value)
			obs.Category = category("vital-signs")
			obs.Code = CodeableConcept{Coding: []Coding{{System: LOINC, Code: "85354-9", Display: "Blood pressure panel with all children optional"}}}
			obs.Component = []Component{
				{Code: CodeableConcept{Coding: []Coding{{System: LOINC, Code: "8480-6", Display: "Systolic blood pressure"}}},
					ValueQuantity: &Quantity{Value: sys, Unit: "mmHg", System: UCUM, Code: "mm[Hg]"}},
				{Code: CodeableConcept{Coding: []Coding{{System: LOINC, Code: "8462-4", Display: "Diastolic blood pressure"}}},
					ValueQuantity: &Quantity{Value: dia, Unit: "mmHg", System: UCUM, Code: "mm[Hg]"}},
			}
			b.add(id, obs, section)
			continue
		}
		obs.Category = category(c.category)
		obs.Code = CodeableConcept{Coding: []Coding{{System: c.system, Code: c.code, Display: c.display}}, Text: en.Label(o.Field)}
		if c.newborn && newborn != "" {
			obs.Subject, section = ref(newborn), "Newborn"
		} else if slices.Contains([]string{"blood_loss", "uterine_tone", "breastfeeding"}, o.Field) {
			section = "Postpartum"
		}
		switch c.kind {
		case "quantity":
			v, _ := number(o.Value)
			obs.ValueQuantity = &Quantity{Value: v, Unit: c.unit}
			if c.ucum != "" {
				obs.ValueQuantity.System, obs.ValueQuantity.Code = UCUM, c.ucum
			}
		case "integer":
			v, _ := number(o.Value)
			n := int(v)
			obs.ValueInteger = &n
		case "concept":
			text := fmt.Sprint(o.Value)
			if o.Field == "liquor" {
				text = en.LiquorValue(text)
			}
			obs.ValueCodeableConcept = &CodeableConcept{Text: text}
		case "text":
			text := fmt.Sprint(o.Value)
			obs.ValueString = &text
		}
		b.add(id, obs, section)
	}

	for _, a := range rec.Alerts {
		id := uuid("flag/" + a.ID)
		status := "active"
		if !a.Current || a.Status == "resolved" {
			status = "inactive"
		}
		b.add(id, Flag{ResourceType: "Flag", ID: id, Status: status,
			Category: []CodeableConcept{{Coding: []Coding{{System: flagCat, Code: "clinical", Display: "Clinical"}}}},
			Code:     CodeableConcept{Coding: []Coding{{System: LocalCodes, Code: a.Code}}, Text: en.Alert(a.Code)},
			Subject:  ref(mother), Period: Period{Start: ts(a.DetectedAt)}, Encounter: ref(enc)}, "Review alerts")
	}

	compStatus := "preliminary"
	if status == "finished" {
		compStatus = "final"
	}
	comp := Composition{ResourceType: "Composition", ID: uuid("composition/" + e.ID), Status: compStatus,
		Type:    CodeableConcept{Coding: []Coding{{System: LOINC, Code: "15508-5", Display: "Labor and delivery records"}}},
		Subject: ref(mother), Encounter: ref(enc), Date: ts(rec.GeneratedAt), Author: []Reference{ref(org)},
		Title: "Labour care record: " + e.Name}
	for _, title := range b.order {
		comp.Section = append(comp.Section, Section{Title: title, Entry: b.sections[title]})
	}
	if len(comp.Section) == 0 {
		comp.Section = []Section{{Title: "Labour", Text: &Narrative{Status: "generated",
			Div: `<div xmlns="http://www.w3.org/1999/xhtml">No observations recorded.</div>`}}}
	}
	// Each generated document is its own instance; the resources inside
	// keep stable IDs across exports.
	bundleID := uuid("bundle/" + e.ID + "/" + ts(rec.GeneratedAt))
	entries := append([]Entry{{FullURL: "urn:uuid:" + comp.ID, Resource: comp}}, b.entries...)
	return Bundle{ResourceType: "Bundle", ID: bundleID, Meta: Meta{LastUpdated: ts(rec.GeneratedAt)},
		Identifier: Identifier{System: "urn:ietf:rfc:3986", Value: "urn:uuid:" + bundleID}, Type: "document",
		Timestamp: ts(rec.GeneratedAt), Entry: entries}
}

func bp(v any) (float64, float64) {
	m, _ := v.(map[string]any)
	sys, _ := number(m["systolic"])
	dia, _ := number(m["diastolic"])
	return sys, dia
}
