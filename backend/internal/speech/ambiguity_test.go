package speech

import (
	"testing"
	"time"

	"pehli-saans/backend/internal/ward"
)

func codes(cmd Command) map[string]ward.Ambiguity {
	out := map[string]ward.Ambiguity{}
	for _, a := range cmd.Ambiguities {
		out[a.Code] = a
	}
	return out
}

func TestAmbiguityAnnotation(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	high := 0.93
	low := 0.31

	spokenWords := codes(InterpretWith("बेड चार, धड़कन एक सौ चार", now, Options{Speech: true, Confidence: &high}))
	if a, ok := spokenWords["CONFUSABLE_NUMBER"]; !ok || a.Bed != 4 || a.Field != "fhr" || a.Alternatives[0] != 140 {
		t.Fatalf("spoken चार must be flagged: %+v", spokenWords)
	}
	if _, ok := spokenWords["LOW_CONFIDENCE"]; ok {
		t.Fatal("high confidence must not be flagged as low")
	}

	if got := InterpretWith("Bed 4 FHR 104", now, Options{}); len(got.Ambiguities) != 0 {
		t.Fatalf("typed digits are exact: %+v", got.Ambiguities)
	}
	if got := InterpretWith("Bed 4 FHR 104", now, Options{Speech: true, Confidence: &high}); len(got.Ambiguities) != 0 {
		t.Fatalf("confident recognised digits need no flag: %+v", got.Ambiguities)
	}
	unknown := codes(InterpretWith("Bed 4 FHR 104", now, Options{Speech: true}))
	if _, ok := unknown["CONFIDENCE_UNKNOWN"]; !ok {
		t.Fatal("missing confidence must be treated as unknown, not high")
	}
	if _, ok := unknown["CONFUSABLE_NUMBER"]; !ok {
		t.Fatal("unknown confidence must flag confusable values")
	}
	lowConf := codes(InterpretWith("Bed 2 FHR 132", now, Options{Speech: true, Confidence: &low}))
	if _, ok := lowConf["LOW_CONFIDENCE"]; !ok {
		t.Fatal("low confidence not flagged")
	}
	if _, ok := lowConf["CONFUSABLE_NUMBER"]; ok {
		t.Fatal("132 has no confusable alternative")
	}
	repaired := codes(InterpretWith("बेर दो, धरकन 132", now, Options{Speech: true, Confidence: &high}))
	if a, ok := repaired["KEYWORD_REPAIRED"]; !ok || a.Heard != "धरकन" {
		t.Fatalf("keyword repair not surfaced: %+v", repaired)
	}
	if got := InterpretWith("kiski dhadkan baaki hai", now, Options{Speech: true}); len(got.Ambiguities) != 0 {
		t.Fatal("queries carry no ambiguity")
	}
}
