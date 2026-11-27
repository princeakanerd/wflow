package speech

import (
	"reflect"
	"testing"
	"time"

	"pehli-saans/backend/internal/ward"
)

func TestSpeechGrammar(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	tests := []struct {
		text, intent string
		bed          int
		value        any
	}{
		{"Bed teen, dhadkan ek sau chalis, teen contraction das minute mein, chaalis second", "record", 3, float64(140)},
		{"बेड तीन धड़कन एक सौ चार", "record", 3, float64(104)},
		{"बेड ३ धड़कन १४०", "record", 3, float64(140)},
		{"Bed 3 heartbeat one forty", "record", 3, float64(140)},
		{"Bed ३ FHR one hundred and forty-four", "record", 3, float64(144)},
		{"Bed 3, BP one forty over ninety, temperature thirty-seven point five", "record", 3, map[string]any{"systolic": float64(140), "diastolic": float64(90)}},
		{"Bed 3 FHR 104 nahi, 140", "record", 3, float64(140)},
		{"Bed 3, contractions chaar das mein", "record", 3, float64(4)},
		{"Bed 3, mumbled", "clarify", 0, nil},
		{"Bed 3 FHR agar 104 ho toh", "other", 0, nil},
		{"Bed 3 FHR -140", "clarify", 0, nil},
		{"किसकी धड़कन बाकी है", "due", 0, nil},
		{"बेड चार का हाल", "query", 0, nil},
		{"Bed ek aur chaar, dhadkan 138 aur 144", "record", 1, float64(138)},
		{"Bed 1 and 4 heartbeat 140", "clarify", 0, nil},
		{"Bed 1 and 4 heartbeat 140 and 144?", "other", 0, nil},
	}
	for _, pair := range tests {
		got := Interpret(pair.text, now)
		if got.Intent != pair.intent {
			t.Errorf("%s: %s, want %s, normalized %q", pair.text, got.Intent, pair.intent, normalizeSpeech(pair.text))
		}
		if pair.bed != 0 && got.Intent == "record" {
			e := got.Entries[0]
			if e.Bed != pair.bed || !reflect.DeepEqual(e.Observations[0].Value, pair.value) {
				t.Errorf("%s: %+v", pair.text, e)
			}
		}
	}
	mixed := Interpret(tests[0].text, now).Entries[0].Observations
	if len(mixed) != 3 || mixed[1].Value != float64(3) || mixed[2].Value != float64(40) {
		t.Errorf("mixed observations: %+v", mixed)
	}
}
