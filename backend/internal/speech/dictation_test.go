package speech

import (
	"reflect"
	"testing"

	"pehli-saans/backend/internal/ward"
)

type reading struct {
	bed   int
	field string
	value any
}

func readings(c Command) []reading {
	out := []reading{}
	for _, e := range c.Entries {
		for _, o := range e.Observations {
			out = append(out, reading{e.Bed, o.Field, o.Value})
		}
	}
	return out
}

// TestDictatedSentences: what a dictation app or a typing nurse writes
// reads the same as the short command [BFR-LNG-17].
func TestDictatedSentences(t *testing.T) {
	fhr140 := []reading{{3, "fhr", 140.0}}
	bp := []reading{{1, "bp", map[string]any{"systolic": 140.0, "diastolic": 90.0}}}
	cases := []struct {
		locale, text string
		want         []reading
	}{
		{"en-IN", "Bed 3: FHR 140.", fhr140},
		{"en-IN", "Bed number 3, FHR 140.", fhr140},
		{"en-IN", "Bed No. 3, FHR 140.", fhr140},
		{"en-IN", "Bed #3, FHR 140.", fhr140},
		{"en-IN", "Bed 3, the FHR is 140 beats per minute.", fhr140},
		{"en-IN", "Bed 3, FHR 140 bpm.", fhr140},
		{"en-IN", "Bed 3, FHR of 140/min.", fhr140},
		{"en-IN", "Bed 1, BP is 140/90 mmHg.", bp},
		{"en-IN", "Bed 1, temperature 37.5 degrees.", []reading{{1, "temperature", 37.5}}},
		{"en-IN", "Bed 1, temperature 37.5°C.", []reading{{1, "temperature", 37.5}}},
		{"en-IN", "Bed 4, cervix 6 cm dilated.", []reading{{4, "dilation", 6.0}}},
		{"en-IN", "Bed 4, cervix is 6 cm.", []reading{{4, "dilation", 6.0}}},
		{"en-IN", "Bed 2, 3 contractions in 10 minutes, each lasting 40 seconds.",
			[]reading{{2, "contractions", 3.0}, {2, "duration", 40.0}}},
		{"en-IN", "Beds 1 and 4, FHR 138 and 144.", []reading{{1, "fhr", 138.0}, {4, "fhr", 144.0}}},
		{"hi-IN", "Bed 3 ki dhadkan 140 hai.", fhr140},
		{"hi-IN", "Bed 3 ka FHR 140.", fhr140},
		{"hi-IN", "Bed 1 ka BP 140/90 hai.", bp},
		{"hi-IN", "बेड 3 की धड़कन 140 है।", fhr140},
		{"hi-IN", "बेड नंबर 3, धड़कन 140।", fhr140},
		{"hi-IN", "बेड 1 का बीपी 140/90 है।", bp},
		{"hi-IN", "Bed 2, temperature 37.5 degree.", []reading{{2, "temperature", 37.5}}},
		{"hi-IN", "Bed 3, dhadkan 140 hai aur pulse 88 hai.", []reading{{3, "fhr", 140.0}, {3, "pulse", 88.0}}},
		{"ur-IN", "بیڈ 3، دھڑکن 140۔", fhr140},
		{"ur-IN", "بیڈ ۱، درجہ حرارت ۳۷٫۵۔", []reading{{1, "temperature", 37.5}}},
		{"bn-IN", "বেড 3, হৃদস্পন্দন 140 bpm।", fhr140},
		{"mr-IN", "बेड 1 आणि 4, ठोके 138 आणि 144।", []reading{{1, "fhr", 138.0}, {4, "fhr", 144.0}}},
	}
	for _, c := range cases {
		got := InterpretLocale(c.text, c.locale, ward.Instant{}, Options{})
		if got.Intent != "record" || !reflect.DeepEqual(readings(got), c.want) {
			t.Errorf("%s %q -> %s %s %v, want %v", c.locale, c.text, got.Intent, got.Code, readings(got), c.want)
		}
	}
	for text, intent := range map[string]string{
		"Yes, that's correct.": "confirm", "Yes, that’s correct.": "confirm", "Correct.": "confirm",
		"No, that's wrong.": "cancel", "That is incorrect.": "cancel", "Undo the last entry.": "undo",
		"Haan ji, sahi hai.": "confirm", "Pichla hatao.": "undo", "Who's due?": "due",
	} {
		if got := Interpret(text, ward.Instant{}); got.Intent != intent {
			t.Errorf("%q -> %s %s, want %s", text, got.Intent, got.Code, intent)
		}
	}
}

// TestDictationRulesNeverInventValues: the rules only drop words around a
// number. Wording that still does not say a value plainly is asked again,
// a correction still wins, and a question is never recorded.
func TestDictationRulesNeverInventValues(t *testing.T) {
	for text, want := range map[string]string{
		"Bed 3 ka haal?":                    "query", // "ka" is kept where it means something
		"Bed 3 ki dhadkan kitni hai?":       "other", // a question, not a reading
		"Bed 3 ki dhadkan kitni hai":        "clarify",
		"Bed 3, FHR is high.":               "clarify",
		"Bed no, FHR 140.":                  "clarify", // "no" is not a bed number
		"Bed 2, no, 3, FHR 140.":            "clarify", // a spoken correction of the bed is not guessed
		"Bed 3, FHR is 140 or 150.":         "clarify",
		"Bed 3: if the FHR is 100, call me": "other",
	} {
		if got := Interpret(text, ward.Instant{}); got.Intent != want {
			t.Errorf("%q -> %s %s %v, want %s", text, got.Intent, got.Code, readings(got), want)
		}
	}
	got := Interpret("Bed 3, FHR is 104 nahi, 140.", ward.Instant{})
	if !reflect.DeepEqual(readings(got), []reading{{3, "fhr", 140.0}}) {
		t.Errorf("a correction after the copula: %v", readings(got))
	}
	f := Interpret("Bed 1, temperature 99.1 degrees Fahrenheit.", ward.Instant{})
	if len(f.Entries) != 1 || f.Entries[0].Observations[0].Unit == nil || *f.Entries[0].Observations[0].Unit != "°F" {
		t.Errorf("Fahrenheit after 'degrees' must keep its unit: %+v", f)
	}
}

// TestDictationIsVerifiedLikeSpeech: dictated text carries no recogniser
// confidence, so the read-back marks it and offers the confusable values.
func TestDictationIsVerifiedLikeSpeech(t *testing.T) {
	got := InterpretLocale("Bed 3, FHR 140.", "en-IN", ward.Instant{}, Options{Speech: true})
	codes := map[string]bool{}
	for _, a := range got.Ambiguities {
		codes[a.Code] = true
	}
	if !codes["CONFIDENCE_UNKNOWN"] || !codes["CONFUSABLE_NUMBER"] {
		t.Fatalf("dictated digits must be verified: %+v", got.Ambiguities)
	}
}

// TestExactKeywordsAreNotRepairs: a keyword written correctly is not a
// "repair", so the read-back does not ask the nurse to check the field.
func TestExactKeywordsAreNotRepairs(t *testing.T) {
	for _, text := range []string{"Bed 3 temperature 37.5", "Bed 3 cervix 6", "Bed 3 pulse 88", "Bed 3 heartbeat 140",
		"Bed 2, 3 contractions in 10 minutes", "Bed 3 dhadkan 140"} {
		for _, a := range Interpret(text, ward.Instant{}).Ambiguities {
			if a.Code == "KEYWORD_REPAIRED" {
				t.Errorf("%q: %+v", text, a)
			}
		}
	}
	got := InterpretWith("बेर दो, धरकन 132", ward.Instant{}, Options{Speech: true})
	found := false
	for _, a := range got.Ambiguities {
		found = found || a.Code == "KEYWORD_REPAIRED"
	}
	if !found {
		t.Fatal("a real misspelling (धरकन) must still be flagged")
	}
}
