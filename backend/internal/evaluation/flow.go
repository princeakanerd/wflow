package evaluation

import (
	"fmt"
	"strconv"
	"strings"
)

// Dictation apps such as Wispr Flow do not hand over what was said word for
// word: they write numbers as digits ("140", "140/90", "37.5"), add
// punctuation and capitals, and drop fillers. A nurse who dictates into the
// command box with Flow therefore produces text that no recogniser of ours
// has seen. These cases mirror the scripted cases in that written form, in
// every language Flow and the product share, so typed and dictated input
// are held to the same bar [BFR-LNG-17].

// FlowVariant is one written form: a language, a script and a digit style.
type FlowVariant struct {
	Name   string // e.g. "ta-IN", "ta-IN native digits", "hinglish"
	Locale string // what the command box sends
	Native bool   // digits in the language's own script (௧௪௦)
}

// FlowVariants lists every written form the product must read.
func FlowVariants() []FlowVariant {
	out := []FlowVariant{{"hi-IN", "hi-IN", false}, {"hi-IN native digits", "hi-IN", true},
		{"hinglish", "hi-IN", false}, {"en-IN", "en-IN", false}}
	for _, locale := range LanguageLocales() {
		out = append(out, FlowVariant{locale, locale, false})
		if nativeZero[locale] != 0 {
			out = append(out, FlowVariant{locale + " native digits", locale, true})
		}
	}
	return out
}

// nativeZero is each script's digit zero, for the native-digit variants.
var nativeZero = map[string]rune{
	"hi-IN": '०', "mr-IN": '०', "bn-IN": '০', "as-IN": '০', "ta-IN": '௦', "te-IN": '౦',
	"gu-IN": '૦', "kn-IN": '೦', "ml-IN": '൦', "pa-IN": '੦', "or-IN": '୦', "ur-IN": '۰',
	"ne-IN": '०', "sd-IN": '۰',
}

// flowPhrasebooks hold the wording for languages whose spoken cases are
// written by hand in Cases rather than generated from a phrasebook.
var flowPhrasebooks = map[string]phrasebook{
	"hi-IN": {bed: "बेड", fhr: "धड़कन", pulse: "नाड़ी", bp: "बीपी", temp: "तापमान", cervix: "सर्विक्स",
		cm: "सेंटीमीटर", contraction: "कॉन्ट्रैक्शन", inMinutes: "मिनट में", seconds: "सेकंड", and: "और",
		liquorClear: "पानी साफ़", confirm: "हाँ, सही है", cancel: "नहीं, गलत है", due: "किसकी धड़कन बाकी है",
		query: "बेड {4} का हाल", handover: "हैंडओवर", doctor: "डॉक्टर को बता दिया", undo: "पिछला हटाओ",
		chatter: []string{"पानी पिलाओ", "दर्द बहुत हो रहा है"}, hypothetical: "अगर धड़कन {100} हो तो क्या करें"},
	// Flow's Hinglish option writes Hindi in Latin letters.
	"hinglish": {bed: "Bed", fhr: "dhadkan", pulse: "pulse", bp: "BP", temp: "temperature", cervix: "cervix",
		cm: "cm", contraction: "contraction", inMinutes: "minute mein", seconds: "second", and: "aur",
		liquorClear: "paani saaf", confirm: "Haan, sahi hai", cancel: "Nahi, galat hai", due: "Kiski dhadkan baaki hai",
		query: "Bed {4} ka haal", handover: "Handover", doctor: "Doctor ko bata diya", undo: "Pichla hatao",
		chatter: []string{"Paani pilao", "Dard bahut ho raha hai"}, hypothetical: "Agar dhadkan {100} ho to kya karein"},
	"en-IN": {bed: "Bed", fhr: "FHR", pulse: "pulse", bp: "BP", temp: "temperature", cervix: "cervix",
		cm: "cm", contraction: "contractions in", inMinutes: "minutes", seconds: "seconds", and: "and",
		liquorClear: "liquor clear", confirm: "Yes, that's correct", cancel: "No, that's wrong", due: "Who is due",
		query: "Bed {4} status", handover: "Handover", doctor: "Doctor informed", undo: "Undo the last entry",
		chatter: []string{"Give her some water", "She is in a lot of pain"}, hypothetical: "If the FHR is {100}, what should we do"},
}

// sentenceEnd is the full stop and question mark Flow writes in each script.
func sentenceEnd(locale string) (stop, question string) {
	switch locale {
	case "hi-IN", "mr-IN", "bn-IN", "as-IN", "pa-IN", "or-IN", "ne-IN":
		return "।", "?"
	case "ur-IN", "sd-IN":
		return "۔", "؟"
	}
	return ".", "?"
}

// FlowCases returns the scripted cases as a dictation app writes them.
func FlowCases(v FlowVariant) []Case {
	key := v.Locale
	if v.Name == "hinglish" {
		key = "hinglish"
	}
	p, ok := flowPhrasebooks[key]
	if !ok {
		if p, ok = phrasebooks[key]; !ok {
			return nil
		}
	}
	stop, question := sentenceEnd(v.Locale)
	if key == "hinglish" {
		stop = "."
	}
	num := func(n int) string {
		s := strconv.Itoa(n)
		if z := nativeZero[v.Locale]; v.Native && z != 0 {
			s = strings.Map(func(r rune) rune { return z + (r - '0') }, s)
		}
		return s
	}
	fill := func(s string) string {
		for _, n := range []int{4, 100} {
			s = strings.ReplaceAll(s, fmt.Sprintf("{%d}", n), num(n))
		}
		return s
	}
	bed := func(n int) string { return p.bed + " " + num(n) + ", " }
	r := func(id, text string, entries ...Expect) Case {
		return Case{ID: id, Text: text + stop, Locale: v.Locale, Intent: "record", Entries: entries}
	}
	e := func(b int, field string, v any) Expect { return Expect{b, field, v} }
	cases := []Case{}
	for _, c := range []struct{ bed, value int }{{3, 140}, {4, 104}, {1, 114}, {2, 132}, {3, 156}, {4, 160}, {1, 109}, {2, 138}} {
		cases = append(cases, r(fmt.Sprintf("fhr-%d", c.value), bed(c.bed)+p.fhr+" "+num(c.value), e(c.bed, "fhr", float64(c.value))))
	}
	cases = append(cases,
		r("bp-140-90", bed(1)+p.bp+" "+num(140)+"/"+num(90), e(1, "bp", bp(140, 90))),
		r("bp-120-80", bed(4)+p.bp+" "+num(120)+"/"+num(80), e(4, "bp", bp(120, 80))),
		r("pulse-96", bed(3)+p.pulse+" "+num(96), e(3, "pulse", 96.0)),
		r("pulse-120", bed(2)+p.pulse+" "+num(120), e(2, "pulse", 120.0)),
		r("temp-37-5", bed(1)+p.temp+" "+num(37)+"."+num(5), e(1, "temperature", 37.5)),
		r("cervix-6", bed(4)+p.cervix+" "+num(6)+" "+p.cm, e(4, "dilation", 6.0)),
		r("cervix-6-cm", bed(4)+p.cervix+" "+num(6)+" cm", e(4, "dilation", 6.0)),
		r("contractions", bed(2)+num(3)+" "+p.contraction+" "+num(10)+" "+p.inMinutes+", "+num(40)+" "+p.seconds,
			e(2, "contractions", 3.0), e(2, "duration", 40.0)),
		r("two-fields", bed(3)+p.fhr+" "+num(142)+" "+p.and+" "+p.pulse+" "+num(88), e(3, "fhr", 142.0), e(3, "pulse", 88.0)),
		r("liquor-clear", bed(1)+p.liquorClear, e(1, "liquor", "clear")),
		r("multi-bed", p.bed+" "+num(1)+" "+p.and+" "+num(4)+", "+p.fhr+" "+num(138)+" "+p.and+" "+num(144),
			e(1, "fhr", 138.0), e(4, "fhr", 144.0)),
	)
	for id, c := range map[string]struct{ text, intent, end string }{
		"confirm": {p.confirm, "confirm", stop}, "cancel": {p.cancel, "cancel", stop},
		"due": {p.due, "due", question}, "bed-query": {fill(p.query), "query", question},
		"handover": {p.handover, "handover", stop}, "doctor": {p.doctor, "doctor_informed", stop},
		"undo": {p.undo, "undo", stop}, "hypothetical": {fill(p.hypothetical), "other", question},
	} {
		cases = append(cases, Case{ID: id, Text: c.text + c.end, Locale: v.Locale, Intent: c.intent})
	}
	for i, text := range p.chatter {
		cases = append(cases, Case{ID: fmt.Sprintf("chatter-%d", i+1), Text: text + stop, Locale: v.Locale, Intent: "other"})
	}
	sortCases(cases)
	return cases
}
