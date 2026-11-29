package lang

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestCLDRNumbers(t *testing.T) {
	cases := map[string]map[int]string{
		"mr-IN": {4: "चार", 40: "चाळीस", 96: "शहाण्णव", 100: "शंभर", 104: "एकशे चार", 140: "एकशे चाळीस", 37: "सदतीस"},
		"bn-IN": {4: "চার", 40: "চল্লিশ", 96: "ছিয়ানব্বই", 104: "একশো চার", 140: "একশো চল্লিশ", 200: "দুইশো"},
		"ta-IN": {4: "நான்கு", 40: "நாற்பது", 100: "நூறு", 104: "நூற்று நான்கு", 140: "நூற்று நாற்பது", 37: "முப்பத்து ஏழு"},
	}
	for locale, want := range cases {
		l := Get(locale)
		for n, words := range want {
			if got := l.Number(n); got != clean(words) {
				t.Errorf("%s %d: %q, want %q", locale, n, got, words)
			}
		}
	}
}

// TestEvaluatorMatchesHindiLexicon checks the RBNF evaluator against the
// hand-written Hindi number list the grammar has used since v0.4.
func TestEvaluatorMatchesHindiLexicon(t *testing.T) {
	raw, err := os.ReadFile("cldr/hi.xml")
	if err != nil {
		t.Fatal(err)
	}
	sets, err := parseRBNF(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range map[int]string{14: "चौदह", 38: "अड़तीस", 44: "चौवालीस", 96: "छियानबे", 104: "एक सौ चार", 140: "एक सौ चालीस"} {
		got, err := sets.format("%spellout-numbering", n)
		if err != nil || clean(got) != clean(want) {
			t.Errorf("hi %d: %q (%v), want %q", n, got, err, want)
		}
	}
}

func TestCanonical(t *testing.T) {
	for _, c := range []struct{ locale, in, want string }{
		{"mr-IN", "बेड तीन, बाळाचे ठोके एकशे चाळीस", "bed 3 , fhr 140"},
		{"mr-IN", "बेड ३, ठोके १४०.", "bed 3 , fhr 140"},
		{"mr-IN", "बेड एक, तापमान सदतीस दशांश पाच", "bed 1 , temperature 37 point 5"},
		{"mr-IN", "बेड चार, एकशे 40", "bed 4 , 140"},
		{"mr-IN", "बेड चारची स्थिती", "bed 4 status"},
		{"mr-IN", "हो बरोबर आहे", "yes correct"},
		{"mr-IN", "बेड तीन, थोके एक शे चाळीस", "bed 3 , fhr 140"}, // fuzzy keyword, split hundreds
		{"mr-IN", "बेड तीन, ठोके एकशे चारिस", "bed 3 , fhr x x"},  // a misheard number is never fuzzed
		{"bn-IN", "বেড ৩, হৃদস্পন্দন এক শ চল্লিশ", "bed 3 , fhr 140"},
		{"mr-IN", "सौ सुनीता आल्या", "x x x"}, // never "hundred"
		{"bn-IN", "চার নম্বর বেড, হৃদস্পন্দন একশো চল্লিশ", "bed 4 , fhr 140"},
		{"bn-IN", "বেড চারের অবস্থা", "bed 4 status"},
		{"bn-IN", "বেড ২, বিপি একশ চল্লিশ বাই নব্বই", "bed 2 , bp 140 by 90"},
		{"bn-IN", "ঠিক আছে", "x"},
		{"ta-IN", "பெட் மூன்று, இதயத்துடிப்பு நூற்று நாற்பது", "bed 3 , fhr 140"},
		{"ta-IN", "ஆமாம் சரி", "yes correct"},
		{"ta-IN", "இல்லை, தவறு", "no wrong"},
		{"ta-IN", "இல்லை கவறு", "no wrong"},                                      // corrected inside a phrase
		{"ta-IN", "பெட் மூன்று இதையத் துடிப்பு நூற்று நாற்பது", "bed 3 fhr 140"}, // split compound, corrected
		{"ta-IN", "பெட் மூன்று இதயத் துடிப்பு நூற்று நாங்கு", "bed 3 fhr x x"},   // a misspelt number stays unknown
		{"mr-IN", "नहीं, गलत है", "no wrong"},
		{"mr-IN", "बेड एक, शंभर, चार", "bed 1 , 100 , 4"}, // never 104
		{"ta-IN", "பெட் ஒன்று, வெப்பநிலை முப்பத்தி ஏழு புள்ளி ஐந்து", "bed 1 , temperature 37 point 5"},
		{"ta-IN", "சரி", "x"},
		{"ta-IN", "பெட் இரண்டு, ரத்த அழுத்தம் நூற்று இருபது பை எண்பது", "bed 2 , bp 120 by 80"},
		// Nepali छ is six and "is": "is" only where no number can stand.
		{"ne-IN", "बेड तिन, धड्कन एक सय चालिस छ", "bed 3 , fhr 140"},
		{"ne-IN", "बेड ३, धड्कन १४० छ र नाडी ८८ छ।", "bed 3 , fhr 140 and pulse 88"},
		{"ne-IN", "बेड छ, धड्कन १४०", "bed 6 , fhr 140"},
		{"ne-IN", "बेड ३ को धड्कन एक सय छ", "bed 3 fhr 106"},
		{"ne-IN", "बेड १ र छ, धड्कन १३८ र १४४", "bed 1 and 6 , fhr 138 and 144"},
		{"ne-IN", "धड्कन छ", "fhr 6"},
		{"ne-IN", "बच्चा ठीक छ", "x x"},
		{"ne-IN", "बेड ४को अवस्था", "bed 4 status"},
		{"ne-IN", "हो, सही हो", "yes correct"},
		{"ne-IN", "होइन, गलत हो", "no wrong"},
		{"sd-IN", "بيڊ ۳، ڌڙڪڻ ۱۴۰ آهي۔", "bed 3 , fhr 140"},
		{"sd-IN", "بيڊ ٣، ڌڙڪڻ ١٤٠", "bed 3 , fhr 140"}, // the other Arabic-Indic digit block
		{"sd-IN", "بيڊ 1 ۽ 4، ڌڙڪڻ 138 ۽ 144", "bed 1 and 4 , fhr 138 and 144"},
		{"sd-IN", "بيڊ 1، گرمي پد ۳۷٫۵", "bed 1 , temperature 37.5"},
		{"sd-IN", "ها، صحيح آهي", "yes correct"},
	} {
		got, _ := Get(c.locale).Canonical(c.in)
		if got != c.want {
			t.Errorf("%s %q: %q, want %q", c.locale, c.in, got, c.want)
		}
	}
}

func TestEveryNumberRoundTrips(t *testing.T) {
	for _, locale := range Locales() {
		l := Get(locale)
		for n := 0; n <= 999; n++ {
			// Native digits must round-trip too, for every language.
			if got, _ := l.Canonical(l.Number(n)); !l.HasNumberWords() && got != strconv.Itoa(n) {
				t.Fatalf("%s digits %d -> %q", locale, n, got)
			}
			got, unknown := l.Canonical(l.Number(n))
			if unknown != 0 || strings.TrimSpace(got) != strconv.Itoa(n) {
				t.Fatalf("%s %d %q -> %q", locale, n, l.Number(n), got)
			}
		}
	}
}

// TestEveryFrontEndBuilds keeps the embedded-data check that start-up used
// to make: front-ends are now built on first use.
func TestEveryFrontEndBuilds(t *testing.T) {
	for _, l := range Locales() {
		if Get(l) == nil || Get(l).Locale != l {
			t.Errorf("%s did not build", l)
		}
	}
	if Get("xx-YY") != nil {
		t.Error("unknown locale")
	}
}
