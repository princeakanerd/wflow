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
	"te-IN": {bed: "బెడ్", fhr: "గుండె చప్పుడు", pulse: "పల్స్", bp: "బీపీ", by: "బై", temp: "ఉష్ణోగ్రత", point: "పాయింట్",
		cervix: "సర్విక్స్", cm: "సెంటీమీటర్లు", contraction: "కాంట్రాక్షన్", inMinutes: "నిమిషాల్లో", seconds: "సెకన్లు",
		and: "మరియు", liquorClear: "ఉమ్మనీరు స్పష్టంగా", confirm: "అవును, సరైనది", cancel: "కాదు, తప్పు",
		due: "ఎవరి గుండె చప్పుడు బాకీ", query: "బెడ్ {4} పరిస్థితి", handover: "హ్యాండోవర్", doctor: "డాక్టర్‌కి చెప్పాను",
		undo: "చివరిది తీసేయండి", chatter: []string{"నీళ్ళు ఇవ్వండి", "చాలా నొప్పిగా ఉంది"},
		hypothetical: "ఒకవేళ గుండె చప్పుడు {100} అయితే ఏం చేయాలి"},
	"gu-IN": {bed: "બેડ", fhr: "ધબકારા", pulse: "પલ્સ", bp: "બીપી", by: "બાય", temp: "તાપમાન", point: "પોઇન્ટ",
		cervix: "સર્વિક્સ", cm: "સેન્ટીમીટર", contraction: "કોન્ટ્રાક્શન", inMinutes: "મિનિટમાં", seconds: "સેકન્ડ",
		and: "અને", liquorClear: "પાણી ચોખ્ખું", confirm: "હા, બરાબર છે", cancel: "ના, ખોટું છે",
		due: "કોના ધબકારા બાકી છે", query: "બેડ {4} સ્થિતિ", handover: "હેન્ડઓવર", doctor: "ડૉક્ટરને કહ્યું",
		undo: "છેલ્લું કાઢી નાખો", chatter: []string{"પાણી આપો", "બહુ દુખે છે"},
		hypothetical: "જો ધબકારા {100} હોય તો શું કરવું"},
	"kn-IN": {bed: "ಬೆಡ್", fhr: "ಹೃದಯ ಬಡಿತ", pulse: "ಪಲ್ಸ್", bp: "ಬಿಪಿ", by: "ಬೈ", temp: "ತಾಪಮಾನ", point: "ಪಾಯಿಂಟ್",
		cervix: "ಸರ್ವಿಕ್ಸ್", cm: "ಸೆಂಟಿಮೀಟರ್", contraction: "ಕಾಂಟ್ರಾಕ್ಷನ್", inMinutes: "ನಿಮಿಷದಲ್ಲಿ", seconds: "ಸೆಕೆಂಡು",
		and: "ಮತ್ತು", liquorClear: "ನೀರು ಸ್ಪಷ್ಟ", confirm: "ಹೌದು, ಸರಿ", cancel: "ಇಲ್ಲ, ತಪ್ಪು",
		due: "ಯಾರ ಹೃದಯ ಬಡಿತ ಬಾಕಿ", query: "ಬೆಡ್ {4} ಸ್ಥಿತಿ", handover: "ಹ್ಯಾಂಡೋವರ್", doctor: "ಡಾಕ್ಟರಿಗೆ ಹೇಳಿದೆ",
		undo: "ಕೊನೆಯದನ್ನು ತೆಗೆದುಹಾಕಿ", chatter: []string{"ನೀರು ಕೊಡಿ", "ತುಂಬಾ ನೋವಾಗುತ್ತಿದೆ"},
		hypothetical: "ಒಂದು ವೇಳೆ ಹೃದಯ ಬಡಿತ {100} ಆದರೆ ಏನು ಮಾಡಬೇಕು"},
	"ml-IN": {bed: "ബെഡ്", fhr: "ഹൃദയമിടിപ്പ്", pulse: "പൾസ്", bp: "ബിപി", by: "ബൈ", temp: "താപനില", point: "പോയിന്റ്",
		cervix: "സെർവിക്സ്", cm: "സെന്റിമീറ്റർ", contraction: "കോൺട്രാക്ഷൻ", inMinutes: "മിനിറ്റിൽ", seconds: "സെക്കൻഡ്",
		and: "പിന്നെ", liquorClear: "വെള്ളം തെളിഞ്ഞത്", confirm: "അതെ, ശരിയാണ്", cancel: "അല്ല, തെറ്റാണ്",
		due: "ആരുടെ ഹൃദയമിടിപ്പ് ബാക്കി", query: "ബെഡ് {4} സ്ഥിതി", handover: "ഹാൻഡ്ഓവർ", doctor: "ഡോക്ടറോട് പറഞ്ഞു",
		undo: "അവസാനത്തേത് മാറ്റുക", chatter: []string{"വെള്ളം തരൂ", "വല്ലാത്ത വേദനയുണ്ട്"},
		hypothetical: "ഹൃദയമിടിപ്പ് {100} ആണെങ്കിൽ എന്ത് ചെയ്യണം"},
	"pa-IN": {bed: "ਬੈੱਡ", fhr: "ਧੜਕਣ", pulse: "ਪਲਸ", bp: "ਬੀਪੀ", by: "ਬਾਏ", temp: "ਤਾਪਮਾਨ", point: "ਪੁਆਇੰਟ",
		cervix: "ਸਰਵਿਕਸ", cm: "ਸੈਂਟੀਮੀਟਰ", contraction: "ਕੰਟਰੈਕਸ਼ਨ", inMinutes: "ਮਿੰਟਾਂ ਵਿੱਚ", seconds: "ਸਕਿੰਟ",
		and: "ਅਤੇ", liquorClear: "ਪਾਣੀ ਸਾਫ਼", confirm: "ਹਾਂ, ਸਹੀ ਹੈ", cancel: "ਨਹੀਂ, ਗ਼ਲਤ ਹੈ",
		due: "ਕਿਸ ਦੀ ਧੜਕਣ ਬਾਕੀ ਹੈ", query: "ਬੈੱਡ {4} ਦਾ ਹਾਲ", handover: "ਹੈਂਡਓਵਰ", doctor: "ਡਾਕਟਰ ਨੂੰ ਦੱਸ ਦਿੱਤਾ",
		undo: "ਪਿਛਲਾ ਹਟਾਓ", chatter: []string{"ਪਾਣੀ ਦਿਓ", "ਬਹੁਤ ਦਰਦ ਹੋ ਰਿਹਾ ਹੈ"},
		hypothetical: "ਜੇ ਧੜਕਣ {100} ਹੋਵੇ ਤਾਂ ਕੀ ਕਰੀਏ"},
	"or-IN": {bed: "ବେଡ୍", fhr: "ହୃଦସ୍ପନ୍ଦନ", pulse: "ପଲ୍ସ", bp: "ବିପି", by: "ବାଇ", temp: "ତାପମାତ୍ରା", point: "ଦଶମିକ",
		cervix: "ସର୍ଭିକ୍ସ", cm: "ସେଣ୍ଟିମିଟର", contraction: "ସଙ୍କୋଚନ", inMinutes: "ମିନିଟରେ", seconds: "ସେକେଣ୍ଡ",
		and: "ଏବଂ", liquorClear: "ପାଣି ସଫା", confirm: "ହଁ, ଠିକ୍ ଅଛି", cancel: "ନା, ଭୁଲ",
		due: "କାହାର ହୃଦସ୍ପନ୍ଦନ ବାକି", query: "ବେଡ୍ {4} ଅବସ୍ଥା", handover: "ହ୍ୟାଣ୍ଡଓଭର", doctor: "ଡାକ୍ତରଙ୍କୁ କହିଲି",
		undo: "ଶେଷଟି ହଟାନ୍ତୁ", chatter: []string{"ପାଣି ଦିଅ", "ବହୁତ ଯନ୍ତ୍ରଣା ହେଉଛି"},
		hypothetical: "ଯଦି ହୃଦସ୍ପନ୍ଦନ {100} ହୁଏ ତେବେ କଣ କରିବା"},
	"ur-IN": {bed: "بیڈ", fhr: "دھڑکن", pulse: "پلس", bp: "بی پی", by: "بائی", temp: "درجہ حرارت", point: "اعشاریہ",
		cervix: "سروکس", cm: "سینٹی میٹر", contraction: "کنٹریکشن", inMinutes: "منٹ میں", seconds: "سیکنڈ",
		and: "اور", liquorClear: "پانی صاف", confirm: "ہاں، صحیح ہے", cancel: "نہیں، غلط ہے",
		due: "کس کی دھڑکن باقی ہے", query: "بیڈ {4} کا حال", handover: "ہینڈ اوور", doctor: "ڈاکٹر کو بتا دیا",
		undo: "پچھلا ہٹاؤ", chatter: []string{"پانی پلاؤ", "بہت درد ہو رہا ہے"},
		hypothetical: "اگر دھڑکن {100} ہو تو کیا کریں"},
	"as-IN": {bed: "বেড", fhr: "হৃদস্পন্দন", pulse: "নাড়ী", bp: "বিপি", by: "বাই", temp: "উষ্ণতা", point: "দশমিক",
		cervix: "চাৰ্ভিক্স", cm: "ছেণ্টিমিটাৰ", contraction: "সংকোচন", inMinutes: "মিনিটত", seconds: "ছেকেণ্ড",
		and: "আৰু", liquorClear: "পানী পৰিষ্কাৰ", confirm: "হয়, শুদ্ধ", cancel: "নহয়, ভুল",
		due: "কাৰ হৃদস্পন্দন বাকী", query: "বেড {4} অৱস্থা", handover: "হেণ্ডঅভাৰ", doctor: "ডাক্তৰক কলোঁ",
		undo: "শেষটো আঁতৰাওক", chatter: []string{"পানী দিয়ক", "বহুত বিষ পাইছে"},
		hypothetical: "যদি হৃদস্পন্দন {100} হয় তেন্তে কি কৰিম"},
	"ne-IN": {bed: "बेड", fhr: "धड्कन", pulse: "नाडी", bp: "बीपी", by: "बाइ", temp: "तापक्रम", point: "दशमलव",
		cervix: "सर्भिक्स", cm: "सेन्टिमिटर", contraction: "व्यथा", inMinutes: "मिनेटमा", seconds: "सेकेन्ड",
		and: "र", liquorClear: "पानी सफा", confirm: "हो, सही हो", cancel: "होइन, गलत हो",
		due: "कसको धड्कन बाँकी छ", query: "बेड {4}को अवस्था", handover: "ह्यान्डओभर", doctor: "डाक्टरलाई भनें",
		undo: "पछिल्लो हटाउनुहोस्", chatter: []string{"पानी दिनुहोस्", "धेरै दुखिरहेको छ"},
		hypothetical: "यदि धड्कन {100} भयो भने के गर्ने"},
	"sd-IN": {bed: "بيڊ", fhr: "ڌڙڪڻ", pulse: "نبض", bp: "بي پي", by: "بائي", temp: "گرمي پد", point: "اعشاريه",
		cervix: "سروڪس", cm: "سينٽي ميٽر", contraction: "ڪنٽريڪشن", inMinutes: "منٽن ۾", seconds: "سيڪنڊ",
		and: "۽", liquorClear: "پاڻي صاف", confirm: "ها، صحيح آهي", cancel: "نه، غلط آهي",
		due: "ڪنهن جي ڌڙڪڻ باقي آهي", query: "بيڊ {4} جي حالت", handover: "هينڊ اوور", doctor: "ڊاڪٽر کي ٻڌايو",
		undo: "پويون هٽايو", chatter: []string{"پاڻي پياريو", "ڏاڍو سور ٿي رهيو آهي"},
		hypothetical: "جيڪڏهن ڌڙڪڻ {100} هجي ته ڇا ڪجي"},
}

// LanguageLocales lists the languages with scripted cases.
func LanguageLocales() []string {
	out := []string{}
	for l := range phrasebooks {
		out = append(out, l)
	}
	sortStrings(out)
	return out
}

func sortStrings(v []string) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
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
