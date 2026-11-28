package ward

import (
	"pehli-saans/backend/internal/i18n"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestConfusableAlternatives(t *testing.T) {
	cases := map[float64][]float64{
		104: {140}, 140: {104, 114}, 114: {140}, 4: {40}, 40: {4, 14}, 160: {106, 116}, 116: {160},
		132: {}, 136: {}, 100: {}, 90: {9, 19},
	}
	for v, want := range cases {
		if got := ConfusableAlternatives(v); !reflect.DeepEqual(got, want) {
			t.Errorf("%v: got %v want %v", v, got, want)
		}
	}
	for _, v := range []float64{37.5, -4, 1000} {
		if got := ConfusableAlternatives(v); got != nil {
			t.Errorf("%v must have no alternatives, got %v", v, got)
		}
	}
	if spellDigits(104, i18n.Get("en-IN")) != "one zero four" || spellDigits(37.5, i18n.Get("hi-IN")) != "तीन सात दशमलव पाँच" {
		t.Fatal("digit spelling")
	}
}

func TestAmbiguityReadbackAndRevision(t *testing.T) {
	s := DemoState()
	wall := time.Now()
	now := s.Now(wall)
	in := ProposalInput{Kind: "record", SessionID: "amb", Entries: []EntryInput{
		{Bed: 4, Observations: []ObservationInput{{Field: "fhr", Value: 104.0}}}},
		Ambiguities: []Ambiguity{{Bed: 4, Field: "fhr", Code: "CONFUSABLE_NUMBER", Alternatives: []float64{140}},
			{Bed: 4, Code: "CONFIDENCE_UNKNOWN"}}}
	p, err := s.Propose(nurse, in, now, wall)
	if err != nil {
		t.Fatal(err)
	}
	en := Readback(p, "en-IN")[0].Text
	hi := Readback(p, "hi-IN")[0].Text
	for _, want := range []string{"Bed 4, Pooja", "Check: one zero four, not one four zero", "Speech was unclear"} {
		if !strings.Contains(en, want) {
			t.Errorf("English read-back %q lacks %q", en, want)
		}
	}
	if !strings.Contains(hi, "जाँचें: एक शून्य चार, एक चार शून्य नहीं") {
		t.Errorf("Hindi read-back %q lacks the digit check", hi)
	}
	if _, err := s.ReviseProposal(p, RevisionInput{ProposalRef: ProposalRef{"amb", 1}, Field: "fhr", Value: 140.0}, now, wall); err != nil {
		t.Fatal(err)
	}
	if len(p.Ambiguities) != 1 || p.Ambiguities[0].Code != "CONFIDENCE_UNKNOWN" {
		t.Fatalf("revision must clear only the resolved field: %+v", p.Ambiguities)
	}
	plain, err := s.Propose(nurse, ProposalInput{Kind: "record", SessionID: "plain", Entries: in.Entries}, now, wall)
	if err != nil {
		t.Fatal(err)
	}
	if line := Readback(plain, "en-IN")[0].Text; strings.Contains(line, "Pooja") || strings.Contains(line, "Check") {
		t.Fatalf("unflagged read-back must stay short and not name the patient: %q", line)
	}
}

func TestRejectsMalformedAmbiguities(t *testing.T) {
	s := DemoState()
	wall := time.Now()
	now := s.Now(wall)
	entries := []EntryInput{{Bed: 1, Observations: []ObservationInput{{Field: "fhr", Value: 140.0}}}}
	for i, bad := range [][]Ambiguity{
		{{Bed: 2, Code: "LOW_CONFIDENCE"}},
		{{Bed: 1, Code: "MADE_UP"}},
		{{Bed: 1, Field: "nonsense", Code: "CONFUSABLE_NUMBER"}},
		{{Bed: 1, Code: "KEYWORD_REPAIRED", Heard: strings.Repeat("x", 61)}},
	} {
		_, err := s.Propose(nurse, ProposalInput{Kind: "record", SessionID: "bad" + string(rune('a'+i)), Entries: entries, Ambiguities: bad}, now, wall)
		requireFault(t, err, "INVALID_AMBIGUITY")
	}
}
