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
	// copulas are words that also mean "is" and end a clause ("१४० छ": Nepali
	// छ is both six and "is"). See Language.copula.
	copulas  []string
	variants func(words string) []string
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
			// Postpartum and newborn [BFR-PPC-04].
			"गर्भाशय":   "uterus",
			"घट्ट":      "firm",
			"मऊ":        "soft",
			"स्तनपान":   "breastfeeding",
			"सुरू":      "started",
			"वजन":       "weight",
			"ग्रॅम":     "grams",
			"रक्तस्राव": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"पुढे":   "next",
			"मागे":   "previous",
			"पुन्हा": "repeat",
			"हळू":    "slower",
			"जलद":    "faster",
			"बेड":    "bed", "बेड़": "bed", "बेट": "bed", "पलंग": "bed", "बेड नंबर": "bed", "बेड क्रमांक": "bed",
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
			// Postpartum and newborn [BFR-PPC-04].
			"জরায়ু":    "uterus",
			"শক্ত":      "firm",
			"নরম":       "soft",
			"স্তন্যপান": "breastfeeding",
			"শুরু":      "started",
			"ওজন":       "weight",
			"গ্রাম":     "grams",
			"রক্তক্ষরণ": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"পরেরটা":     "next",
			"আগেরটা":     "previous",
			"আবার":       "repeat",
			"আস্তে":      "slower",
			"তাড়াতাড়ি": "faster",
			"বেড":        "bed", "বেডে": "bed", "শয্যা": "bed",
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
			// Postpartum and newborn [BFR-PPC-04].
			"கருப்பை":       "uterus",
			"இறுக்கமாக":     "firm",
			"மென்மையாக":     "soft",
			"தாய்ப்பால்":    "breastfeeding",
			"தொடங்கியது":    "started",
			"எடை":           "weight",
			"கிராம்":        "grams",
			"இரத்தப்போக்கு": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"அடுத்தது":  "next",
			"முந்தையது": "previous",
			"மீண்டும்":  "repeat",
			"மெதுவாக":   "slower",
			"வேகமாக":    "faster",
			"பெட்":      "bed", "பெட்டு": "bed", "படுக்கை": "bed", "பெட்டில்": "bed",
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
	{
		locale: "te-IN", name: "Telugu", cldr: "te", zero: '౦',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"గర్భాశయం":   "uterus",
			"గట్టిగా":    "firm",
			"మెత్తగా":    "soft",
			"తల్లిపాలు":  "breastfeeding",
			"మొదలైంది":   "started",
			"బరువు":      "weight",
			"గ్రాములు":   "grams",
			"రక్తస్రావం": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"తర్వాత":    "next",
			"ముందుది":   "previous",
			"మళ్ళీ":     "repeat",
			"నెమ్మదిగా": "slower",
			"వేగంగా":    "faster",
			"బెడ్":      "bed", "బెడ్డు": "bed", "మంచం": "bed",
			"ఎఫ్‌హెచ్‌ఆర్": "fhr", "గుండె చప్పుడు": "fhr", "బిడ్డ గుండె చప్పుడు": "fhr", "హార్ట్ బీట్": "fhr", "హార్ట్‌బీట్": "fhr",
			"పల్స్": "pulse", "నాడి": "pulse",
			"బీపీ": "bp", "బి పి": "bp", "రక్తపోటు": "bp", "బై": "by",
			"ఉష్ణోగ్రత": "temperature", "టెంపరేచర్": "temperature",
			"పాయింట్": "point", "దశాంశం": "point",
			"సర్విక్స్": "cervix", "ముఖద్వారం": "cervix", "సెంటీమీటర్లు": "cm", "సెంటీమీటర్": "cm",
			"కాంట్రాక్షన్": "contraction", "కాంట్రాక్షన్స్": "contraction", "నొప్పులు": "contraction",
			"నిమిషాల్లో": "minute mein", "నిమిషాలలో": "minute mein", "నిమిషాలు": "minute", "నిమిషం": "minute",
			"సెకన్లు": "second", "సెకండ్లు": "second",
			"మరియు":    "and",
			"ఉమ్మనీరు": "liquor", "నీరు": "liquor", "స్పష్టంగా": "clear", "శుభ్రంగా": "clear", "ఆకుపచ్చ": "green", "రక్తం": "blood",
			"అవును": "yes", "అవును సరైనది": "yes correct", "అవును సరిగ్గా ఉంది": "yes correct", "సరైనది": "yes correct",
			"కాదు": "no", "లేదు": "no", "కాదు తప్పు": "no wrong", "తప్పు": "no wrong",
			"ఎవరి గుండె చప్పుడు బాకీ": "who is due", "ఎవరిది బాకీ": "who is due",
			"పరిస్థితి":  "status",
			"హ్యాండోవర్": "handover", "హ్యాండ్ ఓవర్": "handover",
			"డాక్టర్‌కి చెప్పాను": "doctor informed", "డాక్టర్ గారికి చెప్పాను": "doctor informed",
			"చివరిది తీసేయండి": "undo last entry", "చివరి నమోదు తొలగించు": "undo last entry",
			"ఒకవేళ": "if", "బహుశా": "maybe",
		},
		fillers:  []string{"ఉంది", "ఇప్పుడు", "నంబర్"},
		suffixes: []string{"కి", "లో", "ది"},
	},
	{
		locale: "gu-IN", name: "Gujarati", cldr: "gu", zero: '૦',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"ગર્ભાશય":   "uterus",
			"કડક":       "firm",
			"નરમ":       "soft",
			"સ્તનપાન":   "breastfeeding",
			"શરૂ":       "started",
			"વજન":       "weight",
			"ગ્રામ":     "grams",
			"રક્તસ્રાવ": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"આગળ":   "next",
			"પાછળ":  "previous",
			"ફરીથી": "repeat",
			"ધીમે":  "slower",
			"ઝડપથી": "faster",
			"બેડ":   "bed", "પલંગ": "bed",
			"ધબકારા": "fhr", "બાળકના ધબકારા": "fhr", "એફએચઆર": "fhr", "હાર્ટબીટ": "fhr",
			"પલ્સ": "pulse", "નાડી": "pulse",
			"બીપી": "bp", "બી પી": "bp", "બ્લડ પ્રેશર": "bp", "બાય": "by",
			"તાપમાન": "temperature", "ટેમ્પરેચર": "temperature",
			"પોઇન્ટ": "point", "દશાંશ": "point",
			"સર્વિક્સ": "cervix", "સેન્ટીમીટર": "cm",
			"કોન્ટ્રાક્શન": "contraction", "સંકોચન": "contraction",
			"મિનિટમાં": "minute mein", "મિનિટ": "minute", "સેકન્ડ": "second",
			"અને":  "and",
			"પાણી": "liquor", "ચોખ્ખું": "clear", "સાફ": "clear", "લીલું": "green", "લોહી": "blood",
			"હા": "yes", "હા બરાબર છે": "yes correct", "બરાબર છે": "yes correct",
			"ના": "no", "ના ખોટું છે": "no wrong", "ખોટું છે": "no wrong",
			"કોના ધબકારા બાકી છે": "who is due", "કોનું બાકી છે": "who is due",
			"સ્થિતિ":          "status",
			"હેન્ડઓવર":        "handover",
			"ડૉક્ટરને કહ્યું": "doctor informed", "ડૉક્ટરને જાણ કરી": "doctor informed",
			"છેલ્લું કાઢી નાખો": "undo last entry",
			"જો": "if", "કદાચ": "maybe",
		},
		fillers:  []string{"છે", "હવે", "નંબર"},
		suffixes: []string{"નો", "ની", "નું", "ના", "માં"},
	},
	{
		locale: "kn-IN", name: "Kannada", cldr: "kn", zero: '೦',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"ಗರ್ಭಾಶಯ":   "uterus",
			"ಗಟ್ಟಿ":     "firm",
			"ಮೃದು":      "soft",
			"ಸ್ತನ್ಯಪಾನ": "breastfeeding",
			"ಪ್ರಾರಂಭ":   "started",
			"ತೂಕ":       "weight",
			"ಗ್ರಾಂ":     "grams",
			"ರಕ್ತಸ್ರಾವ": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"ಮುಂದಿನದು":  "next",
			"ಹಿಂದಿನದು":  "previous",
			"ಮತ್ತೆ":     "repeat",
			"ನಿಧಾನವಾಗಿ": "slower",
			"ವೇಗವಾಗಿ":   "faster",
			"ಬೆಡ್":      "bed", "ಹಾಸಿಗೆ": "bed",
			"ಹೃದಯ ಬಡಿತ": "fhr", "ಮಗುವಿನ ಹೃದಯ ಬಡಿತ": "fhr", "ಎಫ್‌ಎಚ್‌ಆರ್": "fhr", "ಹಾರ್ಟ್ ಬೀಟ್": "fhr",
			"ಪಲ್ಸ್": "pulse", "ನಾಡಿ": "pulse",
			"ಬಿಪಿ": "bp", "ಬಿ ಪಿ": "bp", "ರಕ್ತದೊತ್ತಡ": "bp", "ಬೈ": "by",
			"ತಾಪಮಾನ": "temperature", "ಟೆಂಪರೇಚರ್": "temperature",
			"ಪಾಯಿಂಟ್": "point", "ದಶಮಾಂಶ": "point",
			"ಸರ್ವಿಕ್ಸ್": "cervix", "ಗರ್ಭಕಂಠ": "cervix", "ಸೆಂಟಿಮೀಟರ್": "cm",
			"ಕಾಂಟ್ರಾಕ್ಷನ್": "contraction", "ಸಂಕೋಚನ": "contraction",
			"ನಿಮಿಷದಲ್ಲಿ": "minute mein", "ನಿಮಿಷ": "minute", "ಸೆಕೆಂಡು": "second", "ಸೆಕೆಂಡ್": "second",
			"ಮತ್ತು": "and",
			"ನೀರು":  "liquor", "ಗರ್ಭಜಲ": "liquor", "ಸ್ಪಷ್ಟ": "clear", "ಸ್ವಚ್ಛ": "clear", "ಹಸಿರು": "green", "ರಕ್ತ": "blood",
			"ಹೌದು": "yes", "ಹೌದು ಸರಿ": "yes correct", "ಸರಿಯಾಗಿದೆ": "yes correct",
			"ಇಲ್ಲ": "no", "ಇಲ್ಲ ತಪ್ಪು": "no wrong", "ತಪ್ಪು": "no wrong",
			"ಯಾರದು ಬಾಕಿ ಇದೆ": "who is due", "ಯಾರ ಹೃದಯ ಬಡಿತ ಬಾಕಿ": "who is due",
			"ಸ್ಥಿತಿ":           "status",
			"ಹ್ಯಾಂಡೋವರ್":       "handover",
			"ಡಾಕ್ಟರಿಗೆ ಹೇಳಿದೆ": "doctor informed", "ವೈದ್ಯರಿಗೆ ತಿಳಿಸಿದೆ": "doctor informed",
			"ಕೊನೆಯದನ್ನು ತೆಗೆದುಹಾಕಿ": "undo last entry",
			"ಒಂದು ವೇಳೆ":             "if", "ಬಹುಶಃ": "maybe",
		},
		fillers:  []string{"ಇದೆ", "ಈಗ", "ನಂಬರ್"},
		suffixes: []string{"ರ", "ದ", "ಕ್ಕೆ", "ಅಲ್ಲಿ"},
	},
	{
		locale: "ml-IN", name: "Malayalam", cldr: "ml", zero: '൦',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"ഗർഭപാത്രം":  "uterus",
			"ഉറച്ച":      "firm",
			"മൃദുവായ":    "soft",
			"മുലയൂട്ടൽ":  "breastfeeding",
			"തുടങ്ങി":    "started",
			"ഭാരം":       "weight",
			"ഗ്രാം":      "grams",
			"രക്തസ്രാവം": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"അടുത്തത്":    "next",
			"മുമ്പത്തേത്": "previous",
			"വീണ്ടും":     "repeat",
			"പതുക്കെ":     "slower",
			"വേഗം":        "faster",
			"ബെഡ്":        "bed", "കട്ടിൽ": "bed",
			"ഹൃദയമിടിപ്പ്": "fhr", "കുഞ്ഞിന്റെ ഹൃദയമിടിപ്പ്": "fhr", "എഫ്എച്ച്ആർ": "fhr", "ഹാർട്ട് ബീറ്റ്": "fhr",
			"പൾസ്": "pulse", "നാഡി": "pulse",
			"ബിപി": "bp", "ബി പി": "bp", "രക്തസമ്മർദ്ദം": "bp", "ബൈ": "by",
			"താപനില": "temperature", "ടെമ്പറേച്ചർ": "temperature",
			"പോയിന്റ്": "point", "ദശാംശം": "point",
			"സെർവിക്സ്": "cervix", "സെന്റിമീറ്റർ": "cm",
			"കോൺട്രാക്ഷൻ": "contraction", "സങ്കോചം": "contraction",
			"മിനിറ്റിൽ": "minute mein", "മിനിറ്റ്": "minute", "സെക്കൻഡ്": "second",
			"പിന്നെ": "and",
			"വെള്ളം": "liquor", "ഗർഭജലം": "liquor", "തെളിഞ്ഞ": "clear", "തെളിഞ്ഞത്": "clear", "പച്ച": "green", "രക്തം": "blood",
			"അതെ": "yes", "അതെ ശരിയാണ്": "yes correct", "ശരിയാണ്": "yes correct",
			"ഇല്ല": "no", "അല്ല": "no", "അല്ല തെറ്റാണ്": "no wrong", "തെറ്റാണ്": "no wrong",
			"ആരുടെ ഹൃദയമിടിപ്പ് ബാക്കി": "who is due", "ആരുടേത് ബാക്കി": "who is due",
			"സ്ഥിതി": "status", "അവസ്ഥ": "status",
			"ഹാൻഡ്ഓവർ":         "handover",
			"ഡോക്ടറോട് പറഞ്ഞു": "doctor informed", "ഡോക്ടറെ അറിയിച്ചു": "doctor informed",
			"അവസാനത്തേത് മാറ്റുക": "undo last entry",
			"എങ്കിൽ": "if", "ആണെങ്കിൽ": "if", "ഒരുപക്ഷേ": "maybe",
		},
		fillers:  []string{"ആണ്", "ഇപ്പോൾ", "നമ്പർ"},
		suffixes: []string{"ന്റെ", "ിൽ", "ൽ"},
		variants: func(words string) []string {
			// Hundreds joints are also written apart: നൂറ്റി നാൽപ്പത്.
			if i := strings.Index(words, "റ്റി"); i >= 0 && i+len("റ്റി") < len(words) {
				return []string{words[:i+len("റ്റി")] + " " + strings.TrimSpace(words[i+len("റ്റി"):])}
			}
			return nil
		},
	},
	{
		locale: "pa-IN", name: "Punjabi", cldr: "pa", zero: '੦',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"ਬੱਚੇਦਾਨੀ":      "uterus",
			"ਸਖ਼ਤ":          "firm",
			"ਨਰਮ":           "soft",
			"ਦੁੱਧ ਚੁੰਘਾਉਣਾ": "breastfeeding",
			"ਸ਼ੁਰੂ":         "started",
			"ਵਜ਼ਨ":          "weight",
			"ਗ੍ਰਾਮ":         "grams",
			"ਖ਼ੂਨ ਵਗਣਾ":     "blood loss",
			// Narration navigation [BFR-ACC-03].
			"ਅਗਲਾ":   "next",
			"ਪਿਛਲਾ":  "previous",
			"ਦੁਬਾਰਾ": "repeat",
			"ਹੌਲੀ":   "slower",
			"ਤੇਜ਼":   "faster",
			"ਬੈੱਡ":   "bed", "ਬੈਡ": "bed", "ਮੰਜਾ": "bed",
			"ਧੜਕਣ": "fhr", "ਬੱਚੇ ਦੀ ਧੜਕਣ": "fhr", "ਐਫਐਚਆਰ": "fhr", "ਹਾਰਟ ਬੀਟ": "fhr",
			"ਪਲਸ": "pulse", "ਨਬਜ਼": "pulse", "ਨਬਜ": "pulse",
			"ਬੀਪੀ": "bp", "ਬੀ ਪੀ": "bp", "ਬਲੱਡ ਪ੍ਰੈਸ਼ਰ": "bp", "ਬਾਏ": "by", // not ਬਾਈ, which is the number 22
			"ਤਾਪਮਾਨ": "temperature", "ਟੈਂਪਰੇਚਰ": "temperature",
			"ਪੁਆਇੰਟ": "point", "ਦਸ਼ਮਲਵ": "point",
			"ਸਰਵਿਕਸ": "cervix", "ਸੈਂਟੀਮੀਟਰ": "cm",
			"ਕੰਟਰੈਕਸ਼ਨ": "contraction", "ਸੁੰਗੜਨ": "contraction",
			"ਮਿੰਟਾਂ ਵਿੱਚ": "minute mein", "ਮਿੰਟ ਵਿੱਚ": "minute mein", "ਮਿੰਟ": "minute", "ਸਕਿੰਟ": "second",
			"ਅਤੇ": "and", "ਤੇ": "and",
			"ਪਾਣੀ": "liquor", "ਸਾਫ਼": "clear", "ਸਾਫ": "clear", "ਹਰਾ": "green", "ਖ਼ੂਨ": "blood", "ਖੂਨ": "blood",
			"ਹਾਂ": "yes", "ਹਾਂਜੀ": "yes", "ਹਾਂ ਠੀਕ ਹੈ": "yes correct", "ਹਾਂ ਸਹੀ ਹੈ": "yes correct", "ਸਹੀ ਹੈ": "yes correct",
			"ਨਹੀਂ": "no", "ਨਹੀਂ ਗ਼ਲਤ ਹੈ": "no wrong", "ਗ਼ਲਤ ਹੈ": "no wrong", "ਗਲਤ ਹੈ": "no wrong",
			"ਕਿਸ ਦੀ ਧੜਕਣ ਬਾਕੀ ਹੈ": "who is due", "ਕਿਸਦੀ ਬਾਕੀ ਹੈ": "who is due",
			"ਹਾਲ": "status", "ਹਾਲਤ": "status",
			"ਹੈਂਡਓਵਰ":             "handover",
			"ਡਾਕਟਰ ਨੂੰ ਦੱਸ ਦਿੱਤਾ": "doctor informed",
			"ਪਿਛਲਾ ਹਟਾਓ":          "undo last entry",
			"ਜੇ":                  "if", "ਜੇਕਰ": "if", "ਸ਼ਾਇਦ": "maybe",
		},
		fillers:  []string{"ਹੈ", "ਹੁਣ", "ਨੰਬਰ", "ਦਾ"},
		suffixes: []string{"ਦਾ", "ਦੀ", "ਦੇ"},
	},
	{
		locale: "or-IN", name: "Odia", cldr: "or", zero: '୦',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"ଜରାୟୁ":     "uterus",
			"ଟାଣ":       "firm",
			"ନରମ":       "soft",
			"ସ୍ତନ୍ୟପାନ": "breastfeeding",
			"ଆରମ୍ଭ":     "started",
			"ଓଜନ":       "weight",
			"ଗ୍ରାମ":     "grams",
			"ରକ୍ତସ୍ରାବ": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"ପରବର୍ତ୍ତୀ":    "next",
			"ପୂର୍ବବର୍ତ୍ତୀ": "previous",
			"ପୁଣି":         "repeat",
			"ଧୀରେ":         "slower",
			"ଶୀଘ୍ର":        "faster",
			"ବେଡ୍":         "bed", "ବେଡ": "bed", "ଶଯ୍ୟା": "bed",
			"ହୃଦସ୍ପନ୍ଦନ": "fhr", "ଶିଶୁର ହୃଦସ୍ପନ୍ଦନ": "fhr", "ଏଫଏଚଆର": "fhr", "ହାର୍ଟ ବିଟ୍": "fhr",
			"ପଲ୍ସ": "pulse", "ନାଡ଼ି": "pulse", "ନାଡି": "pulse",
			"ବିପି": "bp", "ବି ପି": "bp", "ରକ୍ତଚାପ": "bp", "ବାଇ": "by",
			"ତାପମାତ୍ରା": "temperature",
			"ପଏଣ୍ଟ":     "point", "ଦଶମିକ": "point",
			"ସର୍ଭିକ୍ସ": "cervix", "ସେଣ୍ଟିମିଟର": "cm",
			"କଣ୍ଟ୍ରାକସନ": "contraction", "ସଙ୍କୋଚନ": "contraction",
			"ମିନିଟରେ": "minute mein", "ମିନିଟ": "minute", "ସେକେଣ୍ଡ": "second",
			"ଏବଂ": "and", "ଆଉ": "and",
			"ପାଣି": "liquor", "ସଫା": "clear", "ସବୁଜ": "green", "ରକ୍ତ": "blood",
			"ହଁ": "yes", "ହଁ ଠିକ୍ ଅଛି": "yes correct", "ହଁ ଠିକ୍": "yes correct",
			"ନା": "no", "ନା ଭୁଲ": "no wrong", "ଭୁଲ ଅଛି": "no wrong",
			"କାହାର ହୃଦସ୍ପନ୍ଦନ ବାକି": "who is due", "କାହାର ବାକି": "who is due",
			"ଅବସ୍ଥା":           "status",
			"ହ୍ୟାଣ୍ଡଓଭର":       "handover",
			"ଡାକ୍ତରଙ୍କୁ କହିଲି": "doctor informed", "ଡାକ୍ତରଙ୍କୁ ଜଣାଇଲି": "doctor informed",
			"ଶେଷଟି ହଟାନ୍ତୁ": "undo last entry",
			"ଯଦି":           "if", "ବୋଧହୁଏ": "maybe",
		},
		fillers:  []string{"ଅଛି", "ଏବେ", "ନମ୍ବର"},
		suffixes: []string{"ର", "ରେ", "କୁ"},
	},
	{
		locale: "ur-IN", name: "Urdu", cldr: "ur", zero: '۰',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"بچہ دانی":   "uterus",
			"سخت":        "firm",
			"نرم":        "soft",
			"دودھ پلانا": "breastfeeding",
			"شروع":       "started",
			"وزن":        "weight",
			"گرام":       "grams",
			"خون بہنا":   "blood loss",
			// Narration navigation [BFR-ACC-03].
			"اگلا":   "next",
			"پچھلا":  "previous",
			"دوبارہ": "repeat",
			"آہستہ":  "slower",
			"تیز":    "faster",
			"بیڈ":    "bed", "بستر": "bed",
			"دھڑکن": "fhr", "بچے کی دھڑکن": "fhr", "ایف ایچ آر": "fhr", "ہارٹ بیٹ": "fhr",
			"پلس": "pulse", "نبض": "pulse",
			"بی پی": "bp", "بلڈ پریشر": "bp", "بائی": "by",
			"درجۂ حرارت": "temperature", "درجہ حرارت": "temperature", "ٹمپریچر": "temperature",
			"پوائنٹ": "point", "اعشاریہ": "point",
			"سروکس": "cervix", "سینٹی میٹر": "cm",
			"کنٹریکشن": "contraction", "سکڑاؤ": "contraction",
			"منٹ میں": "minute mein", "منٹ": "minute", "سیکنڈ": "second",
			"اور":  "and",
			"پانی": "liquor", "صاف": "clear", "ہرا": "green", "سبز": "green", "خون": "blood",
			"ہاں": "yes", "جی ہاں": "yes", "ہاں صحیح ہے": "yes correct", "جی ہاں صحیح ہے": "yes correct", "صحیح ہے": "yes correct",
			"نہیں": "no", "نہیں غلط ہے": "no wrong", "غلط ہے": "no wrong",
			"کس کی دھڑکن باقی ہے": "who is due",
			"حال":                 "status", "حالت": "status",
			"ہینڈ اوور":        "handover",
			"ڈاکٹر کو بتا دیا": "doctor informed",
			"پچھلا ہٹاؤ":       "undo last entry",
			"اگر":              "if", "شاید": "maybe",
		},
		fillers: []string{"ہے", "اب", "نمبر", "کا"},
	},
	{
		// Assamese has no CLDR spell-out rules, so numbers are read from
		// digits only (০–৯ or 0–9) until a vetted word list exists.
		locale: "as-IN", name: "Assamese", cldr: "", zero: '০',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"জৰায়ু":    "uterus",
			"টান":       "firm",
			"কোমল":      "soft",
			"স্তনপান":   "breastfeeding",
			"আৰম্ভ":     "started",
			"ওজন":       "weight",
			"গ্ৰাম":     "grams",
			"ৰক্তক্ষৰণ": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"পিছৰটো": "next",
			"আগৰটো":  "previous",
			"আকৌ":    "repeat",
			"লাহে":   "slower",
			"খৰকৈ":   "faster",
			"বেড":    "bed", "বিচনা": "bed",
			"হৃদস্পন্দন": "fhr", "কেঁচুৱাৰ হৃদস্পন্দন": "fhr",
			"পালছ": "pulse", "নাড়ী": "pulse",
			"বিপি": "bp", "ৰক্তচাপ": "bp", "বাই": "by",
			"উষ্ণতা": "temperature",
			"দশমিক":  "point", "পইণ্ট": "point",
			"চাৰ্ভিক্স": "cervix", "ছেণ্টিমিটাৰ": "cm",
			"সংকোচন": "contraction",
			"মিনিটত": "minute mein", "মিনিট": "minute", "ছেকেণ্ড": "second",
			"আৰু":  "and",
			"পানী": "liquor", "পৰিষ্কাৰ": "clear", "সেউজীয়া": "green", "তেজ": "blood",
			"হয়": "yes", "হয় শুদ্ধ": "yes correct", "শুদ্ধ": "yes correct",
			"নহয়": "no", "নহয় ভুল": "no wrong", "ভুল": "no wrong",
			"কাৰ হৃদস্পন্দন বাকী": "who is due",
			"অৱস্থা":        "status",
			"হেণ্ডঅভাৰ":     "handover",
			"ডাক্তৰক কলোঁ":  "doctor informed",
			"শেষটো আঁতৰাওক": "undo last entry",
			"যদি":           "if", "হয়তো": "maybe",
		},
		fillers: []string{"আছে", "এতিয়া", "নম্বৰ"},
	},
	{
		// Nepali: a scheduled language (Census 2011: 29,26,168 speakers),
		// official in Sikkim and Darjeeling, and in Wispr Flow's language
		// list. "छ" is both six and "is": see copulas.
		locale: "ne-IN", name: "Nepali", cldr: "ne", zero: '०',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"पाठेघर":    "uterus",
			"कडा":       "firm",
			"नरम":       "soft",
			"स्तनपान":   "breastfeeding",
			"सुरु":      "started",
			"तौल":       "weight",
			"ग्राम":     "grams",
			"रक्तस्राव": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"अर्को":    "next",
			"अघिल्लो":  "previous",
			"फेरि":     "repeat",
			"बिस्तारै": "slower",
			"छिटो":     "faster",
			"बेड":      "bed", "बेड़": "bed", "ओछ्यान": "bed", "बेड नम्बर": "bed", "बेड नं": "bed",
			"एफएचआर": "fhr", "धड्कन": "fhr", "धडकन": "fhr", "धड़कन": "fhr", "मुटुको धड्कन": "fhr", "बच्चाको धड्कन": "fhr",
			"बच्चाको मुटुको धड्कन": "fhr",
			"नाडी": "pulse", "नाड़ी": "pulse", "पल्स": "pulse",
			"बीपी": "bp", "बी पी": "bp", "रक्तचाप": "bp", "बाइ": "by",
			"तापक्रम": "temperature", "टेम्परेचर": "temperature",
			"दशमलव": "point", "पोइन्ट": "point",
			"सर्भिक्स": "cervix", "सर्विक्स": "cervix", "पाठेघरको मुख": "cervix", "सेन्टिमिटर": "cm", "सेमी": "cm",
			"व्यथा": "contraction", "संकुचन": "contraction", "सङ्कुचन": "contraction", "कन्ट्र्याक्सन": "contraction",
			"मिनेटमा": "minute mein", "मिनेट": "minute", "सेकेन्ड": "second", "सेकेण्ड": "second",
			"र": "and", "अनि": "and",
			"पानी": "liquor", "सफा": "clear", "हरियो": "green", "रगत": "blood",
			"हो": "yes", "हो सही हो": "yes correct", "सही हो": "yes correct", "हो ठीक छ": "yes correct",
			"होइन": "no", "होइन गलत हो": "no wrong", "गलत हो": "no wrong", "होइन गलत": "no wrong",
			"कसको धड्कन बाँकी छ": "who is due", "कसको बाँकी छ": "who is due",
			"अवस्था":     "status",
			"ह्यान्डओभर": "handover", "ह्यान्ड ओभर": "handover", "हैंडओवर": "handover",
			"डाक्टरलाई भनें": "doctor informed", "डाक्टरलाई भनियो": "doctor informed", "डाक्टरलाई खबर गरें": "doctor informed",
			"पछिल्लो हटाउनुहोस्": "undo last entry", "अन्तिम हटाउनुहोस्": "undo last entry",
			"यदि": "if", "सायद": "maybe",
		},
		fillers:  []string{"छन्", "हुन्", "अब", "नम्बर", "को", "का", "की"},
		suffixes: []string{"को", "मा", "लाई", "ले"},
		copulas:  []string{"छ", "हो"},
	},
	{
		// Sindhi: a scheduled language (Census 2011: 27,72,264 speakers),
		// written in India in Perso-Arabic and Devanagari, and in Wispr
		// Flow's language list. CLDR has no Sindhi spell-out rules, so
		// numbers are read from digits only, as for Assamese.
		locale: "sd-IN", name: "Sindhi", cldr: "", zero: '۰',
		keywords: map[string]string{
			// Postpartum and newborn [BFR-PPC-04].
			"ٻچيداني": "uterus",
			"سخت":     "firm",
			"نرم":     "soft",
			"ٿڃ":      "breastfeeding", "ٿڃ پيارڻ": "breastfeeding",
			"شروع":   "started",
			"وزن":    "weight",
			"گرام":   "grams",
			"رت وهڻ": "blood loss",
			// Narration navigation [BFR-ACC-03].
			"ايندڙ": "next",
			"پويون": "previous",
			"ٻيهر":  "repeat",
			"آهستي": "slower",
			"تيز":   "faster",
			"بيڊ":   "bed", "بیڈ": "bed", "بيڊ نمبر": "bed",
			"ايف ايڇ آر": "fhr", "ڌڙڪڻ": "fhr", "دل جي ڌڙڪڻ": "fhr", "ٻار جي ڌڙڪڻ": "fhr", "ٻار جي دل جي ڌڙڪڻ": "fhr",
			"نبض": "pulse", "پلس": "pulse",
			"بي پي": "bp", "بلڊ پريشر": "bp", "بائي": "by",
			"گرمي پد": "temperature", "ٽمپريچر": "temperature", "درجه حرارت": "temperature",
			"اعشاريه": "point", "پوائنٽ": "point",
			"سروڪس": "cervix", "رحم جو منهن": "cervix", "سينٽي ميٽر": "cm",
			"ڪنٽريڪشن": "contraction", "سنڪوچن": "contraction",
			"منٽن ۾": "minute mein", "منٽ ۾": "minute mein", "منٽ": "minute", "سيڪنڊ": "second",
			"۽":    "and",
			"پاڻي": "liquor", "صاف": "clear", "سائو": "green", "رت": "blood",
			"ها": "yes", "ها صحيح آهي": "yes correct", "صحيح آهي": "yes correct", "ها صحيح": "yes correct",
			"نه": "no", "نه غلط آهي": "no wrong", "غلط آهي": "no wrong", "نه غلط": "no wrong",
			"ڪنهن جي ڌڙڪڻ باقي آهي": "who is due", "ڪنهن جي باقي آهي": "who is due",
			"حالت":      "status",
			"هينڊ اوور": "handover", "هينڊاوور": "handover",
			"ڊاڪٽر کي ٻڌايو": "doctor informed", "ڊاڪٽر کي ٻڌايو ويو": "doctor informed",
			"پويون هٽايو": "undo last entry", "آخري هٽايو": "undo last entry",
			"جيڪڏهن": "if", "شايد": "maybe",
		},
		fillers: []string{"آهي", "آهن", "هاڻي", "نمبر", "جي", "جو", "جا"},
	},
}
