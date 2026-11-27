// Package corpus generates the labelled training and evaluation data for the
// utterance classifier. All text is synthetic. Templates are grouped into
// families so evaluation can hold out whole templates the model never saw.
package corpus

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"pehli-saans/backend/internal/nlu"
	"pehli-saans/backend/internal/speech"
)

// Classifier labels. They correspond one-to-one to the responses the
// service can give for an utterance the grammar could not parse.
const (
	Command = "command"   // ask the nurse to repeat (never executes)
	Due     = "query_due" // read-only due list
	Handoff = "handover"  // read-only handover
	Chatter = "ambient"   // stay silent
)

// Coarse maps a generation label to its classifier label.
func Coarse(label string) string {
	switch label {
	case Record, Reply, Action, QueryBed:
		return Command
	case QueryDue:
		return Due
	case Handover:
		return Handoff
	default:
		return Chatter
	}
}

// Generation labels describe templates in finer detail.
const (
	Record       = "record"
	QueryDue     = "query_due"
	QueryBed     = "query_bed"
	Handover     = "handover"
	Reply        = "reply"
	Action       = "action"
	Ambient      = "ambient"
	Hypothetical = "hypothetical"
)

type gen struct{ rng *rand.Rand }

func (g gen) pick(list ...string) string { return list[g.rng.Intn(len(list))] }

// style is one of: hi (Devanagari), hinglish (romanised) or en.
func (g gen) style() string { return g.pick("hi", "hi", "hinglish", "en") }

var englishSmall = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen")
var englishTens = strings.Fields("twenty thirty forty fifty sixty seventy eighty ninety")

func englishUnder100(n int) string {
	if n < 20 {
		return englishSmall[n]
	}
	if n%10 == 0 {
		return englishTens[n/10-2]
	}
	return englishTens[n/10-2] + " " + englishSmall[n%10]
}

// number renders n (0–299) as digits or words in the given style.
func (g gen) number(n int, style string) string {
	if g.rng.Intn(3) == 0 {
		return fmt.Sprint(n)
	}
	hundreds, rest := n/100, n%100
	switch style {
	case "en":
		if hundreds == 0 {
			return englishUnder100(rest)
		}
		if rest == 0 {
			return englishSmall[hundreds] + " hundred"
		}
		return englishSmall[hundreds] + " " + englishUnder100(rest)
	case "hi", "hinglish":
		dev, rom := speech.NumberWords(rest)
		word, hundred := dev, "सौ"
		if style == "hinglish" {
			word, hundred = rom, "sau"
		}
		if hundreds == 0 {
			return word
		}
		hDev, hRom := speech.NumberWords(hundreds)
		h := hDev
		if style == "hinglish" {
			h = hRom
		}
		if rest == 0 {
			return h + " " + hundred
		}
		return h + " " + hundred + " " + word
	}
	return fmt.Sprint(n)
}

func (g gen) bed(style string) string {
	n := 1 + g.rng.Intn(6)
	switch style {
	case "hi":
		return g.pick("बेड", "बेड", "बेड़", "बेर") + " " + g.number(n, "hi")
	case "hinglish":
		return g.pick("bed", "Bed") + " " + g.number(n, "hinglish")
	}
	return g.pick("bed", "Bed") + " " + g.number(n, "en")
}

func (g gen) measurement(style string) string {
	switch g.rng.Intn(7) {
	case 0, 1:
		v := 100 + g.rng.Intn(80)
		return map[string]string{"hi": g.pick("धड़कन", "बच्चे की धड़कन", "एफएचआर"), "hinglish": g.pick("dhadkan", "FHR"),
			"en": g.pick("FHR", "heartbeat", "fetal heart rate")}[style] + " " + g.number(v, style)
	case 2:
		s, d := 100+g.rng.Intn(60), 60+g.rng.Intn(40)
		over := map[string]string{"hi": "बटा", "hinglish": g.pick("bata", "over"), "en": g.pick("over", "by")}[style]
		return map[string]string{"hi": "बीपी", "hinglish": "BP", "en": g.pick("BP", "blood pressure")}[style] + " " +
			g.number(s, style) + " " + over + " " + g.number(d, style)
	case 3:
		return map[string]string{"hi": "नाड़ी", "hinglish": "pulse", "en": g.pick("pulse", "maternal pulse")}[style] + " " +
			g.number(60+g.rng.Intn(70), style)
	case 4:
		label := map[string]string{"hi": "तापमान", "hinglish": "temperature", "en": g.pick("temperature", "temp")}[style]
		point := map[string]string{"hi": "दशमलव", "hinglish": "point", "en": "point"}[style]
		return label + " " + g.number(36+g.rng.Intn(3), style) + " " + point + " " + g.number(g.rng.Intn(10), style)
	case 5:
		cm := g.number(3+g.rng.Intn(7), style)
		return map[string]string{"hi": g.pick("सर्विक्स ", "मुँह ") + cm + " सेंटीमीटर", "hinglish": g.pick("os ", "cervix ") + cm + " cm",
			"en": g.pick("os ", "cervix ") + cm + " centimetres"}[style]
	default:
		c, s := g.number(1+g.rng.Intn(5), style), g.number(20+g.rng.Intn(45), style)
		return map[string]string{"hi": c + " कॉन्ट्रैक्शन दस मिनट में, " + s + " सेकंड",
			"hinglish": c + " contraction das minute mein, " + s + " second",
			"en":       c + " contractions in ten minutes, " + s + " seconds"}[style]
	}
}

type family struct {
	label, id string
	make      func(g gen) string
}

func phrases(label, id string, list ...string) []family {
	out := make([]family, len(list))
	for i, p := range list {
		p := p
		out[i] = family{label, fmt.Sprintf("%s-%d", id, i), func(gen) string { return p }}
	}
	return out
}

func families() []family {
	f := []family{
		{Record, "rec-bed-field", func(g gen) string { s := g.style(); return g.bed(s) + ", " + g.measurement(s) }},
		{Record, "rec-two-fields", func(g gen) string {
			s := g.style()
			return g.bed(s) + " " + g.measurement(s) + ", " + g.measurement(s)
		}},
		{Record, "rec-ka", func(g gen) string {
			s := g.pick("hi", "hinglish")
			return g.bed(s) + " " + g.pick("ka", "का") + " " + g.measurement(s)
		}},
		{Record, "rec-multi-bed", func(g gen) string {
			s := g.style()
			and := map[string]string{"hi": "और", "hinglish": "aur", "en": "and"}[s]
			return g.bed(s) + " " + and + " " + g.number(1+g.rng.Intn(6), s) + ", " +
				map[string]string{"hi": "धड़कन", "hinglish": "dhadkan", "en": "FHR"}[s] + " " +
				g.number(120+g.rng.Intn(40), s) + " " + and + " " + g.number(120+g.rng.Intn(40), s)
		}},
		{Record, "rec-value-first", func(g gen) string { s := g.style(); return g.measurement(s) + ", " + g.bed(s) }},
		{Record, "rec-ago", func(g gen) string {
			s := g.style()
			ago := map[string]string{"hi": "मिनट पहले", "hinglish": "minute pehle", "en": "minutes ago"}[s]
			return g.bed(s) + " " + g.measurement(s) + ", " + g.number(5+g.rng.Intn(40), s) + " " + ago
		}},
		{Record, "rec-birth", func(g gen) string {
			s := g.pick("hi", "hinglish")
			if s == "hi" {
				return g.bed(s) + ", बच्चा हुआ, " + fmt.Sprintf("%d:%02d", 1+g.rng.Intn(12), g.rng.Intn(60)) + ", " + g.pick("लड़का", "लड़की") + ", रोया"
			}
			return g.bed(s) + ", baby hua, " + fmt.Sprintf("%d:%02d", 1+g.rng.Intn(12), g.rng.Intn(60)) + ", " + g.pick("ladka", "ladki") + ", roya"
		}},
		{Record, "rec-stage", func(g gen) string {
			s := g.style()
			return g.bed(s) + " " + map[string]string{"hi": g.pick("सेकंड स्टेज", "पुशिंग शुरू"), "hinglish": g.pick("second stage", "pushing shuru"),
				"en": g.pick("second stage", "pushing started")}[s]
		}},
		{Record, "rec-liquor", func(g gen) string {
			s := g.style()
			return g.bed(s) + " " + map[string]string{"hi": g.pick("पानी साफ़", "हरा पानी", "पानी खून वाला"),
				"hinglish": g.pick("paani saaf", "paani hara"), "en": g.pick("liquor clear", "liquor meconium")}[s]
		}},
		{QueryBed, "qb-haal", func(g gen) string {
			s := g.pick("hi", "hinglish")
			return g.bed(s) + " " + g.pick("का हाल", "ka haal", "का हाल बताओ")
		}},
		{QueryBed, "qb-status", func(g gen) string {
			s := g.pick("en", "hinglish")
			return g.pick("status of ", "summary for ") + g.bed(s)
		}},
		{QueryBed, "qb-since", func(g gen) string {
			s := g.pick("hi", "hinglish")
			cm := g.number(4+g.rng.Intn(6), s)
			if s == "hi" {
				return g.bed(s) + " कब से " + cm + " सेंटीमीटर पर है"
			}
			return g.bed(s) + " kab se " + cm + " cm par hai"
		}},
		{QueryBed, "qb-last", func(g gen) string {
			s := g.style()
			return g.bed(s) + " " + map[string]string{"hi": "का आखिरी बीपी क्या था", "hinglish": "ka last BP kya tha", "en": "what was the last FHR"}[s]
		}},
		{QueryBed, "qb-batao", func(g gen) string {
			s := g.pick("hi", "hinglish")
			if s == "hi" {
				return g.bed(s) + " " + g.pick("की रिपोर्ट बताओ", "की स्थिति क्या है", "का अपडेट दो")
			}
			return g.bed(s) + " " + g.pick("ki report batao", "ki sthiti kya hai", "ka update do")
		}},
		{QueryBed, "qb-en-how", func(g gen) string {
			return g.pick("how is ", "how's ", "update on ") + g.bed("en") + g.pick("", " doing", " progressing")
		}},
		{QueryBed, "qb-progress", func(g gen) string {
			s := g.pick("hi", "hinglish")
			if s == "hi" {
				return g.bed(s) + " " + g.pick("की प्रगति कैसी है", "में कितना खुला है", "की आखिरी धड़कन कितनी थी")
			}
			return g.bed(s) + " " + g.pick("ki progress kaisi hai", "mein kitna khula hai", "ki last dhadkan kitni thi")
		}},
		{QueryBed, "qb-kya", func(g gen) string {
			s := g.pick("hi", "hinglish", "en")
			return map[string]string{"hi": "बेड " + g.number(1+g.rng.Intn(6), "hi") + " में क्या चल रहा है",
				"hinglish": "bed " + g.number(1+g.rng.Intn(6), "hinglish") + " mein kya chal raha hai",
				"en":       "what is happening in bed " + g.number(1+g.rng.Intn(6), "en")}[s]
		}},
		{Hypothetical, "hyp-kitni", func(g gen) string {
			s := g.style()
			return map[string]string{"hi": g.pick("धड़कन कितनी होनी चाहिए", "नॉर्मल बीपी कितना होता है", "बुखार कितने पर मानते हैं"),
				"hinglish": g.pick("dhadkan kitni honi chahiye", "normal BP kitna hota hai", "pulse kitni honi chahiye"),
				"en":       g.pick("what is a normal FHR", "what is the normal pulse", "when is temperature high")}[s]
		}},
		{Hypothetical, "hyp-what-if", func(g gen) string {
			s := g.style()
			v := g.number(90+g.rng.Intn(90), s)
			return map[string]string{"hi": "मान लो धड़कन " + v + " हो जाए", "hinglish": "maan lo dhadkan " + v + " ho jaye",
				"en": "suppose the heart rate drops to " + v}[s]
		}},
		{Hypothetical, "hyp-agar", func(g gen) string {
			s := g.pick("hi", "hinglish")
			if s == "hi" {
				return "अगर " + g.pick("धड़कन", "बीपी", "नाड़ी") + " " + g.number(90+g.rng.Intn(90), s) + " हो तो क्या करें"
			}
			return "agar " + g.pick("dhadkan", "BP", "pulse") + " " + g.number(90+g.rng.Intn(90), s) + " ho toh kya karna hai"
		}},
		{Hypothetical, "hyp-normal", func(g gen) string {
			s := g.style()
			v := g.number(90+g.rng.Intn(90), s)
			return map[string]string{"hi": "क्या " + v + " नॉर्मल है", "hinglish": "kya " + v + " normal hai",
				"en": "is " + v + " normal"}[s]
		}},
		{Hypothetical, "hyp-dangerous", func(g gen) string {
			s := g.style()
			return map[string]string{"hi": "बीपी " + g.number(140+g.rng.Intn(30), s) + " खतरनाक है क्या",
				"hinglish": "BP " + g.number(140+g.rng.Intn(30), s) + " dangerous hai kya",
				"en":       "if FHR is " + g.number(150+g.rng.Intn(30), s) + " what should we do"}[s]
		}},
		{Reply, "reply-correct-value", func(g gen) string {
			s := g.style()
			return map[string]string{"hi": "नहीं, ", "hinglish": "nahi, ", "en": "no, "}[s] + g.number(100+g.rng.Intn(80), s)
		}},
		{Ambient, "amb-number-chatter", func(g gen) string {
			s := g.pick("hi", "hinglish")
			n := g.number(2+g.rng.Intn(20), s)
			if s == "hi" {
				return g.pick(n+" मिनट में आती हूँ", "कमरा नंबर "+n+" में जाओ", n+" गिलास पानी लाओ", n+" बजे डॉक्टर आएंगे")
			}
			return g.pick(n+" minute mein aati hoon", "room number "+n+" mein jao", n+" glass paani lao", n+" baje doctor aayenge")
		}},
	}
	f = append(f, phrases(QueryDue, "qd",
		"किसकी धड़कन बाकी है", "kiski dhadkan baaki hai", "who is due", "kiska check baaki hai", "किसका चेक बाकी है",
		"कौन सा बेड बाकी है", "which beds are overdue", "due list batao", "किसकी जाँच बाकी है", "kaun kaun baaki hai",
		"kiski dhadkan check karni hai", "overdue beds batao")...)
	f = append(f, phrases(Handover, "ho",
		"handover", "हैंडओवर", "handover sunao", "हैंडओवर दो", "shift handover start", "sab beds ka handover",
		"give me the handover", "handover summary", "हैंडओवर सुनाओ", "pura handover batao")...)
	f = append(f, phrases(Reply, "reply2",
		"haan ji bilkul", "हाँ ठीक है", "sahi hai save kar do", "nahi galat suna", "नहीं, फिर से", "no that is wrong",
		"yes that is right", "हाँ, सेव करो", "nahi nahi cancel", "ji haan")...)
	f = append(f, phrases(Reply, "reply",
		"haan", "हाँ", "हाँ जी", "हाँ सही है", "sahi hai", "yes", "yes correct", "theek hai", "नहीं", "nahi", "no",
		"galat hai", "गलत है", "cancel", "cancel karo", "रहने दो", "haan save karo", "sahi", "नहीं नहीं", "confirm")...)
	f = append(f, []family{
		{Action, "act-inform", func(g gen) string {
			prefix := g.pick("", g.bed("hi")+" ", g.bed("hinglish")+" ")
			return prefix + g.pick("doctor", "डॉक्टर", "senior", "सीनियर", "MO sahab", "डॉक्टर साहब", "sister incharge") + " " +
				g.pick("ko bata diya", "को बता दिया", "ko inform kar diya", "को इन्फॉर्म कर दिया", "ko bol diya", "को बोल दिया")
		}},
		{Action, "act-undo", func(g gen) string {
			return g.pick("pichhla", "पिछला", "aakhri", "आखिरी", "last") + " " + g.pick("", "entry ", "एंट्री ", "reading ") +
				g.pick("hatao", "हटाओ", "delete karo", "डिलीट करो", "mitao", "मिटाओ", "cancel karo")
		}},
		{Action, "act-session", func(g gen) string {
			return g.pick("labour room", "लेबर रूम", "listening", "सुनना") + " " +
				g.pick("shuru", "शुरू", "start karo", "band karo", "बंद करो", "pause karo", "रोको")
		}},
		{Reply, "reply-yes", func(g gen) string {
			return g.pick("haan", "हाँ", "ji haan", "जी हाँ", "yes", "sahi", "सही") + g.pick("", " ji", " सही है", " save karo", " theek hai", " correct")
		}},
		{Reply, "reply-no", func(g gen) string {
			return g.pick("nahi", "नहीं", "no", "galat", "गलत") + g.pick("", " hai", " है", " cancel", " फिर से", " dobara")
		}},
	}...)
	f = append(f, phrases(Action, "act",
		"doctor ko bata diya", "डॉक्टर को बता दिया", "doctor informed", "senior ko inform kar diya", "डॉक्टर साहब को बता दिया",
		"pichhla hatao", "पिछला हटाओ", "undo last entry", "last entry delete karo", "आखिरी एंट्री हटाओ",
		"labour room shuru", "लेबर रूम शुरू", "pause listening", "stop listening", "repeat")...)
	f = append(f, phrases(Ambient, "amb2",
		"behen ji thoda paani do", "ए सिस्टर इधर आओ", "बाहर बहुत भीड़ है", "unka number kya hai", "kitne baje aaye the",
		"bachche ka naam kya rakhenge", "मुझे घर जाना है", "kya main andar aa sakti hoon", "ambulance aa gayi",
		"is she okay", "can I see my wife", "the bed is wet, please change it", "please lie down on the bed",
		"ek do teen chaar, saans lo", "teen din se dard tha", "बेड नंबर याद रखना")...)
	f = append(f, phrases(Ambient, "amb",
		"dard bahut ho raha hai", "दर्द बहुत हो रहा है", "पानी पिलाओ", "जोर लगाओ", "chinta mat karo", "sister jaldi aao",
		"बच्चा कब आएगा", "doctor sahab kab aayenge", "mummy ko bulao", "kitna time lagega", "thoda chalo", "aaram se saans lo",
		"relax, take a deep breath", "bill counter kahan hai", "phone charge karna hai", "मेरी बहू को देखो", "नाश्ता किया",
		"light chali gayi", "bed sheet badal do", "बेड के पास बैठिए", "bed ke paas kursi rakho", "chai pi lo",
		"मेरा बीपी हमेशा हाई रहता है", "uski dhadkan kal raat tez thi", "baby ka wazan kitna hoga", "दवाई कब देनी है",
		"wheelchair le aao", "मुझे डर लग रहा है", "aap bahut achha kar rahi ho", "khaana kab milega", "aunty bahar baith jaiye",
		"गाड़ी बाहर खड़ी है", "kal subah discharge hoga", "मैं ठीक हूँ", "how are you feeling", "she is in pain",
		"please wait outside", "the doctor will come soon", "push when you feel the contraction", "breathe slowly")...)
	return f
}

func hash(id string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(id))
	return h.Sum32()
}

// heldOutFamilies stratifies the split by label: every label with at least
// three families loses one in five (rounded down, at least one) to the
// evaluation set, chosen by a stable hash, so each label is tested on
// templates it never saw.
func heldOutFamilies(fams []family) map[string]bool {
	byLabel := map[string][]string{}
	for _, f := range fams {
		byLabel[f.label] = append(byLabel[f.label], f.id)
	}
	out := map[string]bool{}
	for _, ids := range byLabel {
		if len(ids) < 3 {
			continue
		}
		sort.Slice(ids, func(i, j int) bool { return hash(ids[i]) < hash(ids[j]) })
		for _, id := range ids[:max(1, len(ids)/5)] {
			out[id] = true
		}
	}
	return out
}

// confusions mimic recogniser spelling errors observed in practice.
var confusions = [][2]string{{"ड़", "र"}, {"ड़", "ड"}, {"ी", "ि"}, {"ा", ""}, {"क", "ग"}, {"ब", "प"}, {"ं", ""}, {"ँ", ""},
	{"aa", "a"}, {"h", ""}, {"ee", "i"}}

// noisy applies one or two recogniser-like corruptions.
func (g gen) noisy(text string) string {
	for n := 1 + g.rng.Intn(2); n > 0; n-- {
		switch g.rng.Intn(6) {
		case 0:
			c := confusions[g.rng.Intn(len(confusions))]
			text = strings.Replace(text, c[0], c[1], 1)
		case 1:
			words := strings.Fields(text)
			if len(words) > 2 {
				i := g.rng.Intn(len(words) - 1)
				words[i] = strings.TrimRight(words[i], ",") + strings.TrimLeft(words[i+1], ",")
				words = append(words[:i+1], words[i+2:]...)
			}
			text = strings.Join(words, " ")
		case 2:
			text = strings.ReplaceAll(text, " ", ", ")
		case 3:
			text += g.pick("।", ".", "?")
		case 4:
			text = strings.ReplaceAll(text, ",", "")
		default:
			// Upper-case the first rune, not the first byte: slicing a byte
			// would split a multi-byte Devanagari letter.
			if r, size := utf8.DecodeRuneInString(text); r != utf8.RuneError {
				text = string(unicode.ToUpper(r)) + text[size:]
			}
		}
	}
	return text
}

// Generate produces deterministic training and evaluation sets.
func Generate(seed int64, perFamily int) (train, test []nlu.Example) {
	g := gen{rand.New(rand.NewSource(seed))}
	fams := families()
	sort.SliceStable(fams, func(i, j int) bool { return fams[i].id < fams[j].id })
	held := heldOutFamilies(fams)
	// Keep each label's family count balanced by repeating short phrase
	// families less often than generative templates.
	for _, f := range fams {
		count := perFamily
		if strings.Contains(f.id, "-") && !strings.ContainsAny(f.id[len(f.id)-1:], "abcdefghijklmnopqrstuvwxyz") {
			count = max(4, perFamily/6)
		}
		seen := map[string]bool{}
		for i := 0; i < count*3 && len(seen) < count; i++ {
			text := f.make(g)
			if i%2 == 1 {
				text = g.noisy(text)
			}
			if seen[text] {
				continue
			}
			seen[text] = true
			e := nlu.Example{Text: text, Label: Coarse(f.label), Family: f.id, Kind: f.label}
			if held[f.id] {
				test = append(test, e)
			} else {
				train = append(train, e)
			}
		}
	}
	return train, test
}
