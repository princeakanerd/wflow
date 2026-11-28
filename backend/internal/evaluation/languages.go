package evaluation

import (
	"fmt"
	"strings"

	"pehli-saans/backend/internal/speech/lang"
)

// phrasebook is one language's scripted wording. Number words are not part
// of it: {n} placeholders are filled from the CLDR spellings the front-end
// itself uses, so the script and the grammar cannot disagree on a number.
type phrasebook struct {
	bed, fhr, pulse, bp, by, temp, point, cervix, cm    string
	contraction, inMinutes, seconds, and, liquorClear   string
	confirm, cancel, due, query, handover, doctor, undo string
	chatter                                             []string
	hypothetical                                        string
}

var phrasebooks = map[string]phrasebook{
	"mr-IN": {bed: "बेड", fhr: "ठोके", pulse: "नाडी", bp: "बीपी", by: "बाय", temp: "तापमान", point: "दशांश",
		cervix: "सर्विक्स", cm: "सेंटीमीटर", contraction: "कॉन्ट्रॅक्शन", inMinutes: "मिनिटांत", seconds: "सेकंद",
		and: "आणि", liquorClear: "पाणी स्वच्छ", confirm: "हो बरोबर आहे", cancel: "नाही, चूक आहे",
		due: "कोणाचे ठोके बाकी आहेत", query: "बेड {4}ची स्थिती", handover: "हँडओव्हर", doctor: "डॉक्टरांना सांगितले",
		undo: "मागचे काढा", chatter: []string{"पाणी द्या", "खूप दुखत आहे"},
		hypothetical: "जर ठोके {100} असतील तर काय करायचे"},
	"bn-IN": {bed: "বেড", fhr: "হৃদস্পন্দন", pulse: "পালস", bp: "বিপি", by: "বাই", temp: "তাপমাত্রা", point: "দশমিক",
		cervix: "সার্ভিক্স", cm: "সেন্টিমিটার", contraction: "কন্ট্রাকশন", inMinutes: "মিনিটে", seconds: "সেকেন্ড",
		and: "আর", liquorClear: "জল পরিষ্কার", confirm: "হ্যাঁ, ঠিক আছে", cancel: "না, ভুল হয়েছে",
		due: "কার হৃদস্পন্দন বাকি", query: "বেড {4}ের অবস্থা", handover: "হ্যান্ডওভার", doctor: "ডাক্তারকে জানিয়েছি",
		undo: "আগেরটা মুছে দাও", chatter: []string{"জল খাওয়াও", "খুব ব্যথা হচ্ছে"},
		hypothetical: "যদি হৃদস্পন্দন {100} হয় তাহলে কী করব"},
	"ta-IN": {bed: "பெட்", fhr: "இதயத்துடிப்பு", pulse: "பல்ஸ்", bp: "பிபி", by: "பை", temp: "வெப்பநிலை", point: "புள்ளி",
		cervix: "செர்விக்ஸ்", cm: "சென்டிமீட்டர்", contraction: "காண்ட்ராக்ஷன்", inMinutes: "நிமிடத்தில்", seconds: "வினாடி",
		and: "மற்றும்", liquorClear: "நீர் தெளிவாக", confirm: "ஆமாம், சரி", cancel: "இல்லை, தவறு",
		due: "யாருக்கு இதயத்துடிப்பு பாக்கி", query: "பெட் {4} நிலை", handover: "ஹேண்ட்ஓவர்", doctor: "டாக்டரிடம் சொன்னேன்",
		undo: "முந்தையதை நீக்கு", chatter: []string{"தண்ணீர் கொடு", "ரொம்ப வலிக்குது"},
		hypothetical: "இதயத்துடிப்பு {100} என்றால் என்ன செய்வது"},
}

// LanguageCases returns the scripted cases for a Marathi, Bengali or Tamil
// front-end, mirroring the Hindi cases in Cases.
func LanguageCases(locale string) []Case {
	p, ok := phrasebooks[locale]
	f := lang.Get(locale)
	if !ok || f == nil {
		return nil
	}
	num := func(n int) string { return f.Number(n) }
	fill := func(s string) string {
		for _, n := range []int{4, 100} {
			s = strings.ReplaceAll(s, fmt.Sprintf("{%d}", n), num(n))
		}
		return s
	}
	bed := func(n int) string { return p.bed + " " + num(n) + ", " }
	r := func(id, text string, entries ...Expect) Case {
		return Case{ID: id, Text: text, Locale: locale, Intent: "record", Entries: entries}
	}
	e := func(b int, field string, v any) Expect { return Expect{b, field, v} }
	cases := []Case{}
	for _, c := range []struct{ bed, value int }{{3, 140}, {4, 104}, {1, 114}, {2, 132}, {3, 156}, {4, 160}, {1, 109}, {2, 138}} {
		cases = append(cases, r(fmt.Sprintf("fhr-%d", c.value), bed(c.bed)+p.fhr+" "+num(c.value), e(c.bed, "fhr", float64(c.value))))
	}
	cases = append(cases,
		r("bp-140-90", bed(1)+p.bp+" "+num(140)+" "+p.by+" "+num(90), e(1, "bp", bp(140, 90))),
		r("bp-120-80", bed(4)+p.bp+" "+num(120)+" "+p.by+" "+num(80), e(4, "bp", bp(120, 80))),
		r("pulse-96", bed(3)+p.pulse+" "+num(96), e(3, "pulse", 96.0)),
		r("pulse-120", bed(2)+p.pulse+" "+num(120), e(2, "pulse", 120.0)),
		r("temp-37-5", bed(1)+p.temp+" "+num(37)+" "+p.point+" "+num(5), e(1, "temperature", 37.5)),
		r("cervix-6", bed(4)+p.cervix+" "+num(6)+" "+p.cm, e(4, "dilation", 6.0)),
		r("contractions", bed(2)+num(3)+" "+p.contraction+" "+num(10)+" "+p.inMinutes+", "+num(40)+" "+p.seconds,
			e(2, "contractions", 3.0), e(2, "duration", 40.0)),
		r("two-fields", bed(3)+p.fhr+" "+num(142)+" "+p.and+" "+p.pulse+" "+num(88), e(3, "fhr", 142.0), e(3, "pulse", 88.0)),
		r("liquor-clear", bed(1)+p.liquorClear, e(1, "liquor", "clear")),
		r("multi-bed", p.bed+" "+num(1)+" "+p.and+" "+num(4)+", "+p.fhr+" "+num(138)+" "+p.and+" "+num(144),
			e(1, "fhr", 138.0), e(4, "fhr", 144.0)),
	)
	for id, c := range map[string]struct{ text, intent string }{
		"confirm": {p.confirm, "confirm"}, "cancel": {p.cancel, "cancel"}, "due": {p.due, "due"},
		"bed-query": {fill(p.query), "query"}, "handover": {p.handover, "handover"},
		"doctor": {p.doctor, "doctor_informed"}, "undo": {p.undo, "undo"},
		"hypothetical": {fill(p.hypothetical), "other"},
	} {
		cases = append(cases, Case{ID: id, Text: c.text, Locale: locale, Intent: c.intent})
	}
	for i, text := range p.chatter {
		cases = append(cases, Case{ID: fmt.Sprintf("chatter-%d", i+1), Text: text, Locale: locale, Intent: "other"})
	}
	sortCases(cases)
	return cases
}

func sortCases(cases []Case) {
	for i := 1; i < len(cases); i++ {
		for j := i; j > 0 && cases[j].ID < cases[j-1].ID; j-- {
			cases[j], cases[j-1] = cases[j-1], cases[j]
		}
	}
}
