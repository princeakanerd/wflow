package service

import (
	"testing"
	"time"

	"pehli-saans/backend/internal/assistant"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func f(v float64) *float64 { return &v }

// TestCanonicalCommandsParseBack: every reading the model may report is
// written in words the grammar reads back to exactly that reading.
func TestCanonicalCommandsParseBack(t *testing.T) {
	now := ward.At(time.Date(2026, 11, 30, 5, 10, 0, 0, time.UTC))
	for _, x := range []assistant.Spoken{
		{Field: "fhr", Value: f(140)}, {Field: "pulse", Value: f(88)}, {Field: "bp", Value: f(120), Value2: f(80)},
		{Field: "temperature", Value: f(37.5)}, {Field: "dilation", Value: f(6)}, {Field: "contractions", Value: f(3)},
		{Field: "duration", Value: f(40)}, {Field: "liquor", Text: "clear"}, {Field: "blood_loss", Value: f(250)},
		{Field: "uterine_tone", Text: "firm"}, {Field: "birth_weight", Value: f(2900)}, {Field: "oxytocin", Value: f(10)},
		{Field: "breastfeeding", Text: "started"}, {Field: "apgar1", Value: f(8)},
	} {
		text := canonicalCommand(3, []assistant.Spoken{x})
		cmd := speech.InterpretWith(text, now, speech.Options{})
		if cmd.Intent != "record" || len(cmd.Entries) != 1 || cmd.Entries[0].Bed != 3 || len(cmd.Entries[0].Observations) != 1 ||
			cmd.Entries[0].Observations[0].Field != x.Field {
			t.Errorf("%s: %q -> %s %+v", x.Field, text, cmd.Intent, cmd.Entries)
		}
	}
	// Several at once.
	text := canonicalCommand(2, []assistant.Spoken{{Field: "fhr", Value: f(132)}, {Field: "bp", Value: f(110), Value2: f(70)}})
	if cmd := speech.InterpretWith(text, now, speech.Options{}); len(cmd.Entries) != 1 || len(cmd.Entries[0].Observations) != 2 {
		t.Errorf("two readings: %q -> %+v", text, cmd)
	}
}

func TestOnlySaidNumbersAreKept(t *testing.T) {
	heard := speech.SpokenNumbers("heart rate ek sau chalis, bed 3", "hi-IN")
	if !grounded(assistant.Spoken{Field: "fhr", Value: f(140)}, heard) {
		t.Fatal("140 was said")
	}
	if grounded(assistant.Spoken{Field: "fhr", Value: f(144)}, heard) {
		t.Fatal("144 was not said")
	}
	if grounded(assistant.Spoken{Field: "fhr"}, heard) {
		t.Fatal("no value, not grounded")
	}
}
