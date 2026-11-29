package speech

import (
	"testing"
	"time"

	"pehli-saans/backend/internal/ward"
)

// TestBedNamedLast: nurses often name the bed last. It is read exactly as
// if named first; anything less clear still asks which bed.
func TestBedNamedLast(t *testing.T) {
	now := ward.At(time.Date(2026, 11, 30, 5, 10, 0, 0, time.UTC))
	for _, c := range []struct {
		said   string
		bed    int
		field  string
		value  float64
		intent string
	}{
		{"FHR 140, Bed 4", 4, "fhr", 140, "record"},
		{"FHR 140 bed 4", 4, "fhr", 140, "record"},
		{"Pulse 88 for bed 2", 2, "pulse", 88, "record"},
		{"dhadkan ek sau chalis, bed teen", 3, "fhr", 140, "record"},
		{"dhadkan 140 bed 3 ki", 3, "fhr", 140, "record"},
		{"Bed 4, FHR 140", 4, "fhr", 140, "record"},
		{"FHR 140", 0, "", 0, "clarify"},
		{"bed sheet badal do", 0, "", 0, "other"},
	} {
		cmd := Interpret(c.said, now)
		if cmd.Intent != c.intent {
			t.Errorf("%q: intent %s, want %s", c.said, cmd.Intent, c.intent)
			continue
		}
		if c.intent != "record" {
			continue
		}
		if len(cmd.Entries) != 1 || cmd.Entries[0].Bed != c.bed || len(cmd.Entries[0].Observations) != 1 {
			t.Errorf("%q: %+v", c.said, cmd.Entries)
			continue
		}
		o := cmd.Entries[0].Observations[0]
		if o.Field != c.field || o.Value != c.value {
			t.Errorf("%q: %s=%v, want %s=%v", c.said, o.Field, o.Value, c.field, c.value)
		}
	}
}
