package speech_test

import (
	"testing"
	"time"

	"pehli-saans/backend/internal/nlu/corpus"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// The classifier may only ever produce silence, a read-only answer or a
// request to repeat. This holds over the whole synthetic corpus and every
// real transcript.
func TestClassifierNeverProducesAWrite(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	train, test := corpus.Generate(20261127, 40)
	examples := append(append(train, test...), corpus.Real()...)
	allowed := map[string]bool{"other": true, "due": true, "handover": true, "clarify": true}
	used := 0
	for _, e := range examples {
		cmd := speech.Interpret(e.Text, now)
		if cmd.Classifier == nil {
			continue
		}
		used++
		if !allowed[cmd.Intent] || len(cmd.Entries) != 0 || cmd.StageChange != nil || cmd.Value != nil {
			t.Fatalf("classifier produced a write for %q: %+v", e.Text, cmd)
		}
	}
	if used < 100 {
		t.Fatalf("classifier exercised only %d times", used)
	}
}
