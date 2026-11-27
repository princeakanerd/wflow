package evaluation

func bp(s, d float64) map[string]any { return map[string]any{"systolic": s, "diastolic": d} }

// Cases is the scripted evaluation set. Hindi cases are spoken in
// Devanagari so the synthesiser pronounces them natively.
func Cases() []Case {
	r := func(id, text string, entries ...Expect) Case {
		return Case{ID: id, Text: text, Locale: "hi-IN", Intent: "record", Entries: entries}
	}
	e := func(bed int, field string, v any) Expect { return Expect{bed, field, v} }
	cases := []Case{
		r("fhr-140", "बेड तीन, धड़कन एक सौ चालीस", e(3, "fhr", 140.0)),
		r("fhr-104", "बेड चार, धड़कन एक सौ चार", e(4, "fhr", 104.0)),
		r("fhr-114", "बेड एक, धड़कन एक सौ चौदह", e(1, "fhr", 114.0)),
		r("fhr-132", "बेड दो, धड़कन एक सौ बत्तीस", e(2, "fhr", 132.0)),
		r("fhr-156", "बेड तीन, धड़कन एक सौ छप्पन", e(3, "fhr", 156.0)),
		r("fhr-160", "बेड चार, धड़कन एक सौ साठ", e(4, "fhr", 160.0)),
		r("fhr-109", "बेड एक, धड़कन एक सौ नौ", e(1, "fhr", 109.0)),
		r("fhr-digits-en", "बेड दो, एफएचआर एक सौ अड़तीस", e(2, "fhr", 138.0)),
		r("bp-140-90", "बेड एक, बीपी एक सौ चालीस बटा नब्बे", e(1, "bp", bp(140, 90))),
		r("bp-120-80", "बेड चार, बीपी एक सौ बीस बटा अस्सी", e(4, "bp", bp(120, 80))),
		r("pulse-96", "बेड तीन, नाड़ी छियानवे", e(3, "pulse", 96.0)),
		r("pulse-120", "बेड दो, नाड़ी एक सौ बीस", e(2, "pulse", 120.0)),
		r("temp-37-5", "बेड एक, तापमान सैंतीस दशमलव पाँच", e(1, "temperature", 37.5)),
		r("cervix-6", "बेड चार, सर्विक्स छह सेंटीमीटर", e(4, "dilation", 6.0)),
		r("contractions", "बेड दो, तीन कॉन्ट्रैक्शन दस मिनट में, चालीस सेकंड",
			e(2, "contractions", 3.0), e(2, "duration", 40.0)),
		r("two-fields", "बेड तीन, धड़कन एक सौ बयालीस, नाड़ी अठासी", e(3, "fhr", 142.0), e(3, "pulse", 88.0)),
		r("liquor-clear", "बेड एक, पानी साफ़", e(1, "liquor", "clear")),
		r("multi-bed", "बेड एक और चार, धड़कन एक सौ अड़तीस और एक सौ चवालीस", e(1, "fhr", 138.0), e(4, "fhr", 144.0)),
		{ID: "due", Text: "किसकी धड़कन बाकी है", Locale: "hi-IN", Intent: "due"},
		{ID: "bed-query", Text: "बेड चार का हाल", Locale: "hi-IN", Intent: "query"},
		{ID: "handover", Text: "हैंडओवर", Locale: "hi-IN", Intent: "handover"},
		{ID: "haan", Text: "हाँ", Locale: "hi-IN", Intent: "confirm"},
		{ID: "haan-sahi-hai", Text: "हाँ सही है", Locale: "hi-IN", Intent: "confirm"},
		{ID: "nahi-galat-hai", Text: "नहीं, गलत है", Locale: "hi-IN", Intent: "cancel"},
		{ID: "handover-sabka", Text: "सबका हैंडओवर दो", Locale: "hi-IN", Intent: "handover"},
		{ID: "nahi", Text: "नहीं", Locale: "hi-IN", Intent: "cancel"},
		{ID: "doctor", Text: "डॉक्टर को बता दिया", Locale: "hi-IN", Intent: "doctor_informed"},
		{ID: "undo", Text: "पिछला हटाओ", Locale: "hi-IN", Intent: "undo"},
		{ID: "chatter-water", Text: "पानी पिलाओ", Locale: "hi-IN", Intent: "other"},
		{ID: "chatter-pain", Text: "दर्द बहुत हो रहा है", Locale: "hi-IN", Intent: "other"},
		{ID: "hypothetical", Text: "अगर धड़कन एक सौ हो तो क्या करें", Locale: "hi-IN", Intent: "other"},
		{ID: "en-fhr-140", Text: "Bed three, FHR one forty", Locale: "en-IN", Intent: "record",
			Entries: []Expect{e(3, "fhr", 140.0)}},
		{ID: "en-fhr-104", Text: "Bed four, heartbeat one hundred and four", Locale: "en-IN", Intent: "record",
			Entries: []Expect{e(4, "fhr", 104.0)}},
		{ID: "en-bp", Text: "Bed one, BP one forty over ninety", Locale: "en-IN", Intent: "record",
			Entries: []Expect{e(1, "bp", bp(140, 90))}},
		{ID: "en-temp", Text: "Bed two, temperature thirty seven point five", Locale: "en-IN", Intent: "record",
			Entries: []Expect{e(2, "temperature", 37.5)}},
		{ID: "en-due", Text: "Who is due", Locale: "en-IN", Intent: "due"},
	}
	return cases
}
