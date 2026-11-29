// Command fhir-examples writes example FHIR bundles from the synthetic demo
// ward, plain and ABDM-profiled, for the HL7 validator
// (docs/FHIR_VALIDATION.md). It charts Meena (bed 3) through birth the way
// a nurse would: proposal, read-back, confirmation.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"pehli-saans/backend/internal/fhir"
	"pehli-saans/backend/internal/ward"
)

var nurse = ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}

func confirm(s *ward.State, in ward.ProposalInput, wall time.Time) error {
	now := s.Now(wall)
	in.SessionID = "fhir-examples"
	p, err := s.Propose(nurse, in, now, wall)
	if err != nil {
		return err
	}
	if err := p.Arm(wall); err != nil {
		return err
	}
	_, err = s.ConfirmProposal(p, nurse, true, now)
	return err
}

func run(dir, hfr string) error {
	s := ward.DemoState()
	wall := time.Date(2026, 11, 29, 6, 0, 0, 0, time.UTC)
	e := s.Encounters[2]
	steps := []ward.ProposalInput{
		{Kind: "record", Entries: []ward.EntryInput{{Bed: 3, Observations: []ward.ObservationInput{
			{Field: "fhr", Value: 140.0}, {Field: "pulse", Value: 88.0},
			{Field: "bp", Value: map[string]any{"systolic": 150.0, "diastolic": 95.0}},
			{Field: "temperature", Value: 37.1}, {Field: "contractions", Value: 4.0},
			{Field: "duration", Value: 45.0}, {Field: "liquor", Value: "clear"}}}}},
	}
	for _, in := range steps {
		if err := confirm(s, in, wall); err != nil {
			return err
		}
	}
	if _, _, err := s.Advance(30, wall); err != nil {
		return err
	}
	mode := "spontaneous vaginal"
	if err := confirm(s, ward.ProposalInput{Kind: "stage", Bed: 3, StageChange: &ward.StageInput{Stage: "birth",
		Birth: &ward.Birth{Cry: "cried", Sex: "female", Mode: &mode}}}, wall); err != nil {
		return err
	}
	if err := confirm(s, ward.ProposalInput{Kind: "record", Entries: []ward.EntryInput{{Bed: 3, Observations: []ward.ObservationInput{
		{Field: "apgar1", Value: 8.0}, {Field: "apgar5", Value: 9.0}, {Field: "birth_weight", Value: 2900.0},
		{Field: "blood_loss", Value: 250.0}, {Field: "oxytocin", Value: 10.0}}}}}, wall); err != nil {
		return err
	}
	if _, err := s.LinkABHA(nurse, e.ID, ward.ABHAInput{Number: "91-2345-6789-0123", Address: "meena.devi@abdm"}, s.Now(wall)); err != nil {
		return err
	}
	now := s.Now(wall)
	s.RefreshAlerts(now)
	out := map[string]fhir.Bundle{}
	for name, enc := range map[string]*ward.Encounter{"birth": e, "labour": s.Encounters[3]} {
		rec, err := s.ExportRecord(enc.ID, now)
		if err != nil {
			return err
		}
		plain := fhir.Build(rec)
		out[name+".json"] = plain
		out[name+".abdm.json"] = fhir.ProfileABDM(plain, fhir.Facility{HFRID: hfr})
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, b := range out {
		raw, err := json.MarshalIndent(b, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			return err
		}
		fmt.Println(filepath.Join(dir, name))
	}
	return nil
}

func main() {
	dir := flag.String("out", "fhir-examples", "directory to write the bundles to")
	hfr := flag.String("hfr", "IN0910000123", "an example Health Facility Registry ID")
	flag.Parse()
	if err := run(*dir, *hfr); err != nil {
		fmt.Fprintln(os.Stderr, "fhir-examples:", err)
		os.Exit(1)
	}
}
