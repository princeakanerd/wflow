package lang

import "strings"

// vocabulary is one language's closed word list. Canonical targets are the
// grammar's English tokens (see the speech package tests). Phrases are
// matched longest first, so "রক্ত চাপ"-style compounds win over their parts.
//
// Confirmation follows the v0.11 finding that bare "yes" is the word most
// often misheard: each language accepts its yes-word, and the longer
// "yes, correct" phrase. Words that only mean "okay" (Bengali ঠিক আছে,
// Tamil சரி) are not confirmations on their own, so room chatter cannot
// confirm a pending proposal.
//
// These lists were written from standard usage and the clinical terms
// Indian nurses code-mix from English. They must be reviewed by
// native-speaking nurses before clinical use (BFR-HRE human recordings).
type vocabulary struct {
	locale, name, cldr string
	enabled            bool
	zero               rune
	keywords           map[string]string
	fillers            []string
	extraNumbers       map[int][]string
	// suffixes are case endings stripped from an otherwise unknown word
	// ("চারের" → "চার") before it is looked up again.
	suffixes []string
	// numberBeforeBed rewrites "<n> bed" to "bed <n>" (Bengali "চার নম্বর বেড").
	numberBeforeBed bool
	variants        func(words string) []string
}

func (v vocabulary) numberVariants(words string) []string {
	out := []string{}
	if joined := strings.ReplaceAll(words, " ", ""); joined != words {
		out = append(out, joined)
	}
	if v.variants != nil {
		out = append(out, v.variants(words)...)
	}
	return out
}

var vocabularies = []vocabulary{
	{
		locale: "mr-IN", name: "Marathi", cldr: "mr", zero: '०',
		keywords: map[string]string{
			"बेड": "bed", "बेड़": "bed", "बेट": "bed", "पलंग": "bed", "बेड नंबर": "bed", "बेड क्रमांक": "bed",
			"एफएचआर": "fhr", "ठोके": "fhr", "बाळाचे ठोके": "fhr", "हृदयाचे ठोके": "fhr", "बाळाचे हृदयाचे ठोके": "fhr",
			"धड़कन": "fhr", "हार्टबीट": "fhr",
			"नाडी": "pulse", "नाड़ी": "pulse", "पल्स": "pulse",
			"बीपी": "bp", "बी पी": "bp", "रक्तदाब": "bp", "बाय": "by",
			"तापमान": "temperature", "टेम्परेचर": "temperature",
			"दशांश": "point", "पॉइंट": "point", "पॉईंट": "point",
			"सर्विक्स": "cervix", "सर्व्हिक्स": "cervix", "सेंटीमीटर": "cm", "सेमी": "cm",
			"कॉन्ट्रॅक्शन": "contraction", "कॉन्ट्रॅक्शन्स": "contraction", "कॉन्ट्रैक्शन": "contraction", "आकुंचन": "contraction",
			"मिनिटांत": "minute mein", "मिनिटात": "minute mein", "मिनिटांमध्ये": "minute mein", "मिनिटे": "minute", "मिनिट": "minute",
			"सेकंद": "second", "सेकंड": "second",
			"आणि": "and", "व": "and",
			"पाणी": "liquor", "स्वच्छ": "clear", "साफ": "clear", "हिरवे": "green", "हिरवा": "green", "रक्त": "blood",
			"हो": "yes", "होय": "yes", "हो बरोबर": "yes correct", "हो बरोबर आहे": "yes correct", "होय बरोबर आहे": "yes correct",
			"बरोबर आहे": "yes correct",
			"नाही":      "no", "नाही चूक आहे": "no wrong", "नाही चूक": "no wrong", "चूक आहे": "no wrong", "चुकीचे आहे": "no wrong",
			"कोणाचे ठोके बाकी आहेत": "who is due", "कोणाचे बाकी आहे": "who is due", "कोणाचं बाकी आहे": "who is due",
			"स्थिती":   "status",
			"हँडओव्हर": "handover", "हॅंडओव्हर": "handover", "हँड ओव्हर": "handover", "हैंडओवर": "handover",
			"डॉक्टरांना सांगितले": "doctor informed", "डॉक्टरांना कळवले": "doctor informed", "डॉक्टरला सांगितलं": "doctor informed",
			"मागचे काढा": "undo last entry", "मागील नोंद काढा": "undo last entry",
			"जर": "if", "कदाचित": "maybe",
			// Hindi yes/no, which Marathi speakers often code-mix and Whisper
			// often writes for Marathi speech. Hindi numbers are not added.
			"हाँ": "yes", "हां": "yes", "हाँ सही है": "yes correct", "नहीं": "no", "नहीं गलत है": "no wrong",
			"सही है": "yes correct", "गलत है": "no wrong",
		},
		fillers:  []string{"आहे", "आहेत", "आता", "नंबर", "क्रमांक", "है"},
		suffixes: []string{"ची", "चे", "चा", "ला", "वर"},
		variants: func(words string) []string {
			// Recognisers also write the hundreds apart: एक शे चाळीस.
			if strings.Contains(words, "शे") && !strings.HasPrefix(words, "शे") {
				return []string{strings.Replace(words, "शे", " शे", 1)}
			}
			return nil
		},
	},
	{
		locale: "bn-IN", name: "Bengali", cldr: "bn", zero: '০',
		keywords: map[string]string{
			"বেড": "bed", "বেডে": "bed", "শয্যা": "bed",
			"এফএইচআর": "fhr", "হৃদস্পন্দন": "fhr", "বাচ্চার হৃদস্পন্দন": "fhr", "হার্টবিট": "fhr",
			"পালস": "pulse", "নাড়ি": "pulse", "নাড়ী": "pulse",
			"বিপি": "bp", "বি পি": "bp", "হৃদ স্পন্দন": "fhr", "রক্তচাপ": "bp", "ব্লাড প্রেসার": "bp", "বাই": "by",
			"তাপমাত্রা": "temperature", "টেম্পারেচার": "temperature",
			"দশমিক": "point", "পয়েন্ট": "point",
			"সার্ভিক্স": "cervix", "জরায়ুমুখ": "cervix", "সেন্টিমিটার": "cm", "সেমি": "cm",
			"কন্ট্রাকশন": "contraction", "কনট্রাকশন": "contraction", "সংকোচন": "contraction",
			"মিনিটে": "minute mein", "মিনিট": "minute", "সেকেন্ড": "second",
			"আর": "and", "এবং": "and",
			"জল": "liquor", "পানি": "liquor", "পরিষ্কার": "clear", "সবুজ": "green", "রক্ত": "blood",
			"হ্যাঁ": "yes", "হাঁ": "yes", "হ্যাঁ ঠিক আছে": "yes correct", "হ্যাঁ ঠিক": "yes correct",
			"না": "no", "না ভুল": "no wrong", "না ভুল হয়েছে": "no wrong", "ভুল হয়েছে": "no wrong",
			"কার বাকি আছে": "who is due", "কার হৃদস্পন্দন বাকি": "who is due", "কার বাকি": "who is due",
			"অবস্থা":      "status",
			"হ্যান্ডওভার": "handover", "হ্যান্ড ওভার": "handover",
			"ডাক্তারকে জানানো হয়েছে": "doctor informed", "ডাক্তারকে বলেছি": "doctor informed", "ডাক্তারকে জানিয়েছি": "doctor informed",
			"আগেরটা মুছে দাও": "undo last entry", "শেষটা মুছে দাও": "undo last entry",
			"যদি": "if", "হয়তো": "maybe",
		},
		fillers:         []string{"আছে", "হল", "হলো", "এখন", "নম্বর"},
		suffixes:        []string{"ের", "এর", "র", "কে", "তে"},
		numberBeforeBed: true,
		extraNumbers:    map[int][]string{20: {"বিশ"}, 88: {"আটাশি"}},
		variants: func(words string) []string {
			// একশো and একশ are both written for "one hundred", and
			// recognisers also write the hundreds apart: এক শো চল্লিশ.
			if !strings.Contains(words, "শো") {
				return nil
			}
			out := []string{}
			for _, h := range []string{"শো", "শ"} {
				out = append(out, strings.ReplaceAll(words, "শো", h), strings.Replace(words, "শো", " "+h, 1))
			}
			return out
		},
	},
	{
		locale: "ta-IN", name: "Tamil", cldr: "ta", zero: '௦',
		keywords: map[string]string{
			"பெட்": "bed", "பெட்டு": "bed", "படுக்கை": "bed", "பெட்டில்": "bed",
			"எஃப்ஹெச்ஆர்": "fhr", "இதயத்துடிப்பு": "fhr", "இதயத் துடிப்பு": "fhr", "இதய துடிப்பு": "fhr",
			"குழந்தையின் இதயத்துடிப்பு": "fhr", "ஹார்ட்பீட்": "fhr",
			"பல்ஸ்": "pulse", "நாடித்துடிப்பு": "pulse", "நாடித் துடிப்பு": "pulse", "நாடி": "pulse",
			"பிபி": "bp", "பி பி": "bp", "ரத்த அழுத்தம்": "bp", "இரத்த அழுத்தம்": "bp", "பை": "by",
			"வெப்பநிலை": "temperature", "டெம்பரேச்சர்": "temperature",
			"புள்ளி": "point", "பாயிண்ட்": "point",
			"செர்விக்ஸ்": "cervix", "கருப்பை வாய்": "cervix", "சென்டிமீட்டர்": "cm",
			"காண்ட்ராக்ஷன்": "contraction", "கான்ட்ராக்ஷன்": "contraction", "சுருக்கம்": "contraction", "சுருக்கங்கள்": "contraction",
			"நிமிடத்தில்": "minute mein", "நிமிடங்களில்": "minute mein", "நிமிடம்": "minute", "நிமிடங்கள்": "minute",
			"வினாடி": "second", "வினாடிகள்": "second", "செகண்ட்": "second",
			"மற்றும்": "and",
			"நீர்":    "liquor", "தண்ணீர்": "liquor", "தெளிவாக": "clear", "தெளிவு": "clear", "பச்சை": "green",
			"ரத்தம்": "blood", "இரத்தம்": "blood",
			"ஆமாம்": "yes", "ஆம்": "yes", "ஆமாம் சரி": "yes correct", "ஆம் சரி": "yes correct", "சரியானது": "yes correct",
			"இல்லை": "no", "இல்லை தவறு": "no wrong", "தவறு": "no wrong",
			"யாருக்கு பாக்கி": "who is due", "யாருக்கு இதயத்துடிப்பு பாக்கி": "who is due",
			"நிலை": "status", "நிலைமை": "status",
			"ஹேண்ட்ஓவர்": "handover", "ஹேண்ட் ஓவர்": "handover", "ஹாண்ட்ஓவர்": "handover",
			"டாக்டரிடம் சொன்னேன்": "doctor informed", "டாக்டருக்கு தெரிவித்தேன்": "doctor informed", "மருத்துவரிடம் சொன்னேன்": "doctor informed",
			"கடைசியை நீக்கு": "undo last entry", "முந்தையதை நீக்கு": "undo last entry",
			"என்றால்": "if", "ஒருவேளை": "maybe",
		},
		fillers:  []string{"உள்ளது", "இருக்கு", "இப்போது", "நம்பர்", "எண்"},
		suffixes: []string{"இன்", "ின்", "க்கு", "ில்"},
		variants: func(words string) []string {
			// Compound joints are also written with -இ: முப்பத்தி ஏழு, நூற்றி நாற்பது.
			v := strings.NewReplacer("த்து ", "த்தி ", "ற்று ", "ற்றி ").Replace(words)
			if v != words {
				return []string{v}
			}
			return nil
		},
	},
}
