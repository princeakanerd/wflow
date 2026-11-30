package speech

import (
	"testing"
	"time"

	"pehli-saans/backend/internal/ward"
)

func TestBedNamedLastInOtherScripts(t *testing.T) {
	now := ward.At(time.Date(2026, 11, 30, 5, 10, 0, 0, time.UTC))
	for _, c := range []struct{ said, locale string }{
		{"धड़कन 140, बेड 4", "hi-IN"},
		{"बच्चे की धड़कन एक सौ चालीस, बेड चार", "hi-IN"},
		{"FHR 140, Bed 4", "en-IN"},
		{"FHR 140, Bed 4", "ta-IN"},
		{"बेड चार, बच्चे की धड़कन एक सौ चालीस", "hi-IN"},
		{"Bed 4, bachche ki dhadkan 140", "hi-IN"},
		{"baby's heartbeat 140, bed 4", "en-IN"},
	} {
		cmd := InterpretLocale(c.said, c.locale, now, Options{})
		if cmd.Intent != "record" || len(cmd.Entries) != 1 || cmd.Entries[0].Bed != 4 || cmd.Entries[0].Observations[0].Value != 140.0 {
			t.Errorf("%s %q: %s %+v", c.locale, c.said, cmd.Intent, cmd.Entries)
		}
	}
}

// A Hindi sentence detected as Marathi or Nepali still reads "बच्चे की
// धड़कन" as the fetal heart rate.
func TestBabyHeartbeatThroughOtherDevanagariFrontEnds(t *testing.T) {
	now := ward.At(time.Date(2026, 11, 30, 5, 10, 0, 0, time.UTC))
	for _, l := range []string{"mr-IN", "ne-IN", "hi-IN"} {
		cmd := InterpretLocale("बच्चे की धड़कन 130, बेड 2", l, now, Options{})
		if cmd.Intent != "record" || len(cmd.Entries) != 1 || cmd.Entries[0].Bed != 2 || cmd.Entries[0].Observations[0].Value != 130.0 {
			t.Errorf("%s: %s %s %+v", l, cmd.Intent, cmd.Code, cmd.Entries)
		}
	}
}
