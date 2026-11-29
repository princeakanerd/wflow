package lang

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	reClockTime = regexp.MustCompile(`\b(\d{1,2}):(\d{2})\b`)
	reRatio     = regexp.MustCompile(`\b(\d{1,3})\s*/\s*(\d{1,3})\b`)
	reDecimal   = regexp.MustCompile(`\b(\d{1,3})\.(\d{1,2})\b`)
	reInteger   = regexp.MustCompile(`\b(\d+)\b`)
	reLatinWord = regexp.MustCompile(`[A-Za-z]+`)
	reStrayPunc = regexp.MustCompile(`,\s*([।.])`)
	reSpaces    = regexp.MustCompile(`\s{2,}`)
)

// PrepareSpeech turns mixed-script clinical text (Latin patient names,
// ASCII digits, clock times, BP ratios, decimals, abbreviations) into pure
// target-script words so non-English TTS voices (Piper, macOS, eSpeak)
// pronounce them cleanly instead of spelling letters or dropping words.
// English ("en-IN") is returned unchanged.
func PrepareSpeech(text, locale string) string {
	code, _, _ := strings.Cut(strings.ToLower(locale), "-")
	if code == "" || code == "en" {
		return text
	}
	s := text

	// Clean visual separators and unit symbols before expanding numbers.
	s = strings.ReplaceAll(s, "·", ", ")
	s = strings.ReplaceAll(s, "°C", " "+unitWord(code, "°C"))
	s = strings.ReplaceAll(s, "°F", " "+unitWord(code, "°F"))
	s = strings.ReplaceAll(s, "%", " "+unitWord(code, "%"))

	// 1. Clock times (08:00 -> "आठ", 10:40 -> "दस चालीस").
	s = reClockTime.ReplaceAllStringFunc(s, func(m string) string {
		parts := reClockTime.FindStringSubmatch(m)
		h, _ := strconv.Atoi(parts[1])
		min, _ := strconv.Atoi(parts[2])
		hw := spellTTS(locale, code, h)
		if min == 0 {
			return hw
		}
		return hw + " " + spellTTS(locale, code, min)
	})

	// 2. Blood pressure / slash ratios (120/80 -> "एक सौ बीस और अस्सी").
	s = reRatio.ReplaceAllStringFunc(s, func(m string) string {
		parts := reRatio.FindStringSubmatch(m)
		a, _ := strconv.Atoi(parts[1])
		b, _ := strconv.Atoi(parts[2])
		return spellTTS(locale, code, a) + bpJoinWord(code) + spellTTS(locale, code, b)
	})

	// 3. Decimals (37.5 -> "सैंतीस दशमलव पाँच").
	s = reDecimal.ReplaceAllStringFunc(s, func(m string) string {
		parts := reDecimal.FindStringSubmatch(m)
		whole, _ := strconv.Atoi(parts[1])
		frac := spellDigits(locale, code, parts[2])
		return spellTTS(locale, code, whole) + " " + decimalWord(code) + " " + frac
	})

	// 4. Remaining ASCII integers (0–999 as CLDR words, 4+ digits digit-by-digit).
	s = reInteger.ReplaceAllStringFunc(s, func(m string) string {
		if len(m) >= 4 {
			return spellDigits(locale, code, m)
		}
		n, err := strconv.Atoi(m)
		if err != nil {
			return m
		}
		return spellTTS(locale, code, n)
	})

	// 5. Latin words (patient names, abbreviations, units) -> target script.
	s = reLatinWord.ReplaceAllStringFunc(s, func(word string) string {
		return transliterateWord(word, code)
	})

	// Clean any stray ", ." or extra spaces produced by empty template slots.
	s = reStrayPunc.ReplaceAllString(s, "$1")
	s = reSpaces.ReplaceAllString(strings.TrimSpace(s), " ")
	return s
}

// spellTTS returns a spoken native number word for 0–999, with clean
// fallbacks for locales without their own CLDR XML file (Assamese -> Bengali
// with Assamese r/w, Sindhi -> Urdu).
func spellTTS(locale, code string, n int) string {
	if words, ok := Spell(locale, n); ok && words != "" {
		return words
	}
	switch code {
	case "as":
		if words, ok := Spell("bn-IN", n); ok && words != "" {
			return strings.ReplaceAll(words, "র", "ৰ")
		}
	case "sd":
		if words, ok := Spell("ur-IN", n); ok && words != "" {
			return words
		}
	}
	return strconv.Itoa(n)
}

func spellDigits(locale, code, digits string) string {
	out := make([]string, 0, len(digits))
	for _, r := range digits {
		if r >= '0' && r <= '9' {
			out = append(out, spellTTS(locale, code, int(r-'0')))
		}
	}
	return strings.Join(out, " ")
}

func bpJoinWord(code string) string {
	switch code {
	case "hi", "ne":
		return " और "
	case "gu":
		return " બાય "
	case "mr":
		return " बाय "
	case "bn":
		return " বাই "
	case "as":
		return " বাই "
	case "ta":
		return " பை "
	case "te":
		return " బై "
	case "kn":
		return " ಬೈ "
	case "ml":
		return " ബൈ "
	case "pa":
		return " ਬਟਾ "
	case "or":
		return " ବାଏ "
	case "ur", "sd":
		return " بٹا "
	default:
		return " "
	}
}

func decimalWord(code string) string {
	switch code {
	case "hi", "ne":
		return "दशमलव"
	case "gu":
		return "પોઇન્ટ"
	case "mr":
		return "पॉइंट"
	case "bn":
		return "পয়েন্ট"
	case "as":
		return "পইণ্ট"
	case "ta":
		return "புள்ளி"
	case "te":
		return "పాయింట్"
	case "kn":
		return "ಪಾಯಿಂಟ್"
	case "ml":
		return "പോയിന്റ്"
	case "pa":
		return "ਪੁਆਇੰਟ"
	case "or":
		return "ପଏଣ୍ଟ"
	case "ur", "sd":
		return "پوائنٹ"
	default:
		return "point"
	}
}

func unitWord(code, sym string) string {
	switch sym {
	case "°C":
		if m, ok := map[string]string{
			"hi": "डिग्री सेल्सियस", "mr": "अंश सेल्सिअस", "ne": "डिग्री सेल्सियस",
			"gu": "ડિગ્રી સેલ્સિયસ", "bn": "ডিগ্রি সেলসিয়াস", "as": "ডিগ্ৰী চেলছিয়াছ",
			"ta": "டிகிரி செல்சியஸ்", "te": "డిగ్రీ సెల్సియస్", "kn": "ಡಿಗ್ರಿ ಸೆಲ್ಸಿಯಸ್",
			"ml": "ഡിഗ്രി സെൽഷ്യസ്", "pa": "ਡਿਗਰੀ ਸੈਲਸੀਅਸ", "or": "ଡିଗ୍ରୀ ସେଲସିୟସ୍",
			"ur": "ڈگری سیلسیس", "sd": "ڊگري سيلسيس",
		}[code]; ok {
			return m
		}
	case "°F":
		if m, ok := map[string]string{
			"hi": "डिग्री फ़ारेनहाइट", "mr": "अंश फॅरेनहाइट", "ne": "डिग्री फारेनहाइट",
			"gu": "ડિગ્રી ફેરનહીટ", "bn": "ডিগ্রি ফারেনহাইট", "as": "ডিগ্ৰী ফাৰেনহাইট",
			"ta": "டிகிரி பாரன்ஹீட்", "te": "డిగ్రీ ఫారెన్హీట్", "kn": "ಡಿಗ್ರಿ ಫ್ಯಾರನ್ಹೀಟ್",
			"ml": "ഡിഗ്രി ഫാരൻഹീറ്റ്", "pa": "ਡਿਗਰੀ ਫਾਰਨਹੀਟ", "or": "ଡିଗ୍ରୀ ଫାରେନହାଇଟ୍",
			"ur": "ڈگری فارن ہائیٹ", "sd": "ڊگري فارن هائيٽ",
		}[code]; ok {
			return m
		}
	case "%":
		if m, ok := map[string]string{
			"hi": "प्रतिशत", "mr": "टक्के", "ne": "प्रतिशत",
			"gu": "ટકા", "bn": "শতাংশ", "as": "শতাংশ",
			"ta": "சதவீதம்", "te": "శాతం", "kn": "ಶೇಕಡಾ",
			"ml": "ശതമാനം", "pa": "ਫ਼ੀਸਦੀ", "or": "ପ୍ରତିଶତ",
			"ur": "فیصد", "sd": "سيڪڙو",
		}[code]; ok {
			return m
		}
	}
	return sym
}

func transliterateWord(word, code string) string {
	lower := strings.ToLower(word)
	if code == "ur" || code == "sd" {
		if u, ok := latinToUrduLex[lower]; ok {
			return u
		}
		return latinToUrdu(lower)
	}
	deva, ok := latinToDevaLex[lower]
	if !ok {
		deva = latinToDeva(lower)
	}
	return devaToScript(deva, code)
}

// Curated Devanagari pronunciations for demo/common Indian names, clinical
// abbreviations, and units. Converted automatically to all Brahmic scripts.
var latinToDevaLex = map[string]string{
	// Demo & common Indian patient / nurse / ASHA names
	"sunita": "सुनीता", "rukhsana": "रुखसाना", "meena": "मीना", "pooja": "पूजा", "puja": "पूजा",
	"kamla": "कमला", "asha": "आशा", "rani": "रानी", "priya": "प्रिया", "kavita": "कविता",
	"anjali": "अंजली", "neha": "नेहा", "fatima": "फातिमा", "radha": "राधा", "sita": "सीता",
	"geeta": "गीता", "gita": "गीता", "rekha": "रेखा", "deepika": "दीपिका", "lakshmi": "लक्ष्मी",
	"laxmi": "लक्ष्मी", "aarti": "आरती", "arti": "आरती", "zoya": "जोया", "kiran": "किरन",
	"anita": "अनीता", "savita": "सविता", "sarita": "सरिता", "mamta": "ममता", "seema": "सीमा",
	"reena": "रीना", "heena": "हीना", "shabnam": "शबनम", "nazia": "नाजिया", "ayesha": "आयशा",
	"salma": "सलमा", "farida": "फरीदा", "kavya": "काव्या", "divya": "दिव्या", "shreya": "श्रेया",
	"nisha": "निशा", "komal": "कोमल", "jyoti": "ज्योति", "manju": "मंजू", "sanju": "संजू",
	"pushpa": "पुष्पा", "lata": "लता", "usha": "उषा", "shanti": "शांति", "devi": "देवी",
	"kumari": "कुमारी", "kaur": "कौर", "begum": "बेगम", "bibi": "बीबी", "bano": "बानो",
	"sharma": "शर्मा", "verma": "वर्मा", "yadav": "यादव", "patel": "पटेल", "singh": "सिंह",
	"khan": "खान", "sitapur": "सीतापुर", "mahmudabad": "महमूदाबाद",

	// Clinical abbreviations, units & common English words in ward text
	"bp": "बी पी", "fhr": "एफ एच आर", "bpm": "बी पी एम", "cm": "सेंटीमीटर",
	"mmhg": "एम एम एच जी", "ml": "मिलीलीटर", "iu": "आई यू", "ist": "आई एस टी",
	"who": "डब्ल्यू एच ओ", "abha": "आभा", "abdm": "ए बी डी एम", "apgar": "एपगार",
	"phc": "पी एच सी", "chc": "सी एच सी", "anm": "ए एन एम", "icu": "आई सी यू",
	"nicu": "एन आई सी यू", "pph": "पी पी एच", "fhir": "फायर", "loinc": "लोइंक",
	"demo": "डेमो", "bed": "बेड", "ward": "वार्ड", "nurse": "नर्स", "doctor": "डॉक्टर",
	"district": "डिस्ट्रिक्ट", "hospital": "हॉस्पिटल", "ok": "ओके", "hr": "घंटे",
	"hrs": "घंटे", "min": "मिनट", "mins": "मिनट", "sec": "सेकंड", "pulse": "पल्स",
	"stage": "स्टेज", "first": "फर्स्ट", "second": "सेकंड", "birth": "बर्थ",
	"baby": "बेबी", "boy": "बॉय", "girl": "गर्ल", "clear": "क्लियर",
	"blood": "ब्लड", "intact": "इंटैक्ट", "meconium": "मेकोनियम", "oxytocin": "ऑक्सीटोसिन",
	"alert": "अलर्ट", "normal": "नॉर्मल", "high": "हाई", "low": "लो",
	"review": "रिव्यू", "referral": "रेफरल", "spontaneous": "स्पॉन्टेनियस", "vaginal": "वैजाइनल",
}

// TransliterateName converts a Latin-script person name (e.g. "Sunita",
// "Rukhsana") into the target Indian language's native script so it displays
// and speaks naturally in that language. English ("en-IN") and names already
// written in a non-Latin script are returned unchanged.
func TransliterateName(name, locale string) string {
	code, _, _ := strings.Cut(strings.ToLower(locale), "-")
	if code == "" || code == "en" || !reLatinWord.MatchString(name) {
		return name
	}
	return reLatinWord.ReplaceAllStringFunc(name, func(word string) string {
		return transliterateWord(word, code)
	})
}

var latinToUrduLex = map[string]string{
	"sunita": "سُنیتا", "rukhsana": "رُخسانہ", "meena": "مینا", "pooja": "پُوجا", "puja": "پُوجا",
	"kamla": "کملا", "asha": "آشا", "rani": "رانی", "priya": "پریا", "kavita": "کویتا",
	"anjali": "انجلی", "neha": "نیہا", "fatima": "فاطمہ", "radha": "رادھا", "sita": "سیتا",
	"geeta": "گیتا", "gita": "گیتا", "rekha": "ریکھا", "deepika": "دیپیکا", "lakshmi": "لکشمی",
	"anita": "انیتا", "savita": "سویتا", "sarita": "سریتا", "mamta": "ممتا", "seema": "سیما",
	"shabnam": "شبنم", "ayesha": "عائشہ", "salma": "سلمیٰ", "farida": "فریدہ", "zoya": "زویا",
	"devi": "دیوی", "begum": "بیگم", "khan": "خان", "sitapur": "سیتاپور", "mahmudabad": "محمودآباد",
	"bp": "بی پی", "fhr": "ایف ایچ آر", "bpm": "بی پی ایم", "cm": "سینٹی میٹر",
	"mmhg": "ایم ایم ایچ جی", "ml": "ملی لیٹر", "iu": "آئی یو", "ist": "آئی ایس ٹی",
	"who": "ڈبلیو ایچ او", "abha": "آبھا", "abdm": "اے بی ڈی ایم", "apgar": "ایپگار",
	"phc": "پی ایچ سی", "chc": "سی ایچ سی", "anm": "اے این ایم", "demo": "ڈیمو",
	"bed": "بیڈ", "ward": "وارڈ", "nurse": "نرس", "doctor": "ڈاکٹر",
	"district": "ڈسٹرکٹ", "hospital": "ہسپتال", "ok": "اوکے",
}

// latinToDeva phonetically transliterates any unseen Latin word (such as a
// newly admitted mother's name) into Devanagari for Indian-language TTS.
func latinToDeva(s string) string {
	var b strings.Builder
	n := len(s)
	i := 0
	prevCons := false

	writeVowel := func(indep, matra string) {
		if prevCons {
			b.WriteString(matra)
		} else {
			b.WriteString(indep)
		}
		prevCons = false
	}

	writeCons := func(c string, isLast bool) {
		if prevCons {
			b.WriteRune('्')
		}
		b.WriteString(c)
		prevCons = !isLast
	}

	for i < n {
		rem := s[i:]
		// Multi-letter vowels
		switch {
		case strings.HasPrefix(rem, "aa"):
			writeVowel("आ", "ा")
			i += 2
			continue
		case strings.HasPrefix(rem, "ee"), strings.HasPrefix(rem, "ii"), strings.HasPrefix(rem, "ea"), strings.HasPrefix(rem, "ie"):
			writeVowel("ई", "ी")
			i += 2
			continue
		case strings.HasPrefix(rem, "oo"), strings.HasPrefix(rem, "uu"):
			writeVowel("ऊ", "ू")
			i += 2
			continue
		case strings.HasPrefix(rem, "ai"), strings.HasPrefix(rem, "ay"):
			writeVowel("ऐ", "ै")
			i += 2
			continue
		case strings.HasPrefix(rem, "au"), strings.HasPrefix(rem, "aw"), strings.HasPrefix(rem, "ou"), strings.HasPrefix(rem, "ow"):
			writeVowel("औ", "ौ")
			i += 2
			continue
		}

		// Single vowels
		ch := s[i]
		if ch == 'a' || ch == 'e' || ch == 'i' || ch == 'o' || ch == 'u' {
			atEnd := i == n-1
			switch ch {
			case 'a':
				if atEnd && prevCons {
					// Indian names ending in -a (Sunita, Priya, Kavita) have long आ.
					writeVowel("आ", "ा")
				} else {
					writeVowel("अ", "")
				}
			case 'e':
				writeVowel("ए", "े")
			case 'i':
				if atEnd {
					writeVowel("ई", "ी")
				} else {
					writeVowel("इ", "ि")
				}
			case 'o':
				writeVowel("ओ", "ो")
			case 'u':
				writeVowel("उ", "ु")
			}
			i++
			continue
		}

		// Word-final 'y' after a consonant sounds like "ee" (Baby -> बेबी).
		if ch == 'y' && i == n-1 && prevCons {
			writeVowel("ई", "ी")
			i++
			continue
		}

		// Consonant digraphs / trigraphs
		var cons string
		step := 1
		switch {
		case strings.HasPrefix(rem, "chh"):
			cons, step = "छ", 3
		case strings.HasPrefix(rem, "ksh"):
			cons, step = "क्ष", 3
		case strings.HasPrefix(rem, "sh"):
			cons, step = "श", 2
		case strings.HasPrefix(rem, "ch"):
			cons, step = "च", 2
		case strings.HasPrefix(rem, "kh"):
			cons, step = "ख", 2
		case strings.HasPrefix(rem, "gh"):
			cons, step = "घ", 2
		case strings.HasPrefix(rem, "jh"):
			cons, step = "झ", 2
		case strings.HasPrefix(rem, "th"):
			cons, step = "थ", 2
		case strings.HasPrefix(rem, "dh"):
			cons, step = "ध", 2
		case strings.HasPrefix(rem, "ph"):
			cons, step = "फ", 2
		case strings.HasPrefix(rem, "bh"):
			cons, step = "भ", 2
		case strings.HasPrefix(rem, "ng"):
			cons, step = "ंग", 2
		case strings.HasPrefix(rem, "gy"):
			cons, step = "ज्ञ", 2
		case strings.HasPrefix(rem, "qu"):
			cons, step = "क्व", 2
		default:
			// Collapse doubled identical consonant (e.g. nn, tt, ll) for cleaner speech.
			if i+1 < n && s[i+1] == ch && ch != 'r' {
				step = 2
			}
			switch ch {
			case 'b':
				cons = "ब"
			case 'c':
				if i+1 < n && (s[i+1] == 'e' || s[i+1] == 'i' || s[i+1] == 'y') {
					cons = "स"
				} else {
					cons = "क"
				}
			case 'd':
				cons = "द"
			case 'f':
				cons = "फ"
			case 'g':
				cons = "ग"
			case 'h':
				cons = "ह"
			case 'j':
				cons = "ज"
			case 'k', 'q':
				cons = "क"
			case 'l':
				cons = "ल"
			case 'm':
				cons = "म"
			case 'n':
				cons = "न"
			case 'p':
				cons = "प"
			case 'r':
				cons = "र"
			case 's':
				cons = "स"
			case 't':
				cons = "त"
			case 'v', 'w':
				cons = "व"
			case 'x':
				cons = "क्स"
			case 'y':
				cons = "य"
			case 'z':
				cons = "ज"
			default:
				i++
				continue
			}
		}
		writeCons(cons, i+step >= n)
		i += step
	}
	return b.String()
}

// latinToUrdu produces a simple phonetic Perso-Arabic spelling for unseen
// Latin names in Urdu and Sindhi TTS.
func latinToUrdu(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		rem := s[i:]
		switch {
		case strings.HasPrefix(rem, "sh"):
			b.WriteString("ش")
			i += 2
		case strings.HasPrefix(rem, "ch"):
			b.WriteString("چ")
			i += 2
		case strings.HasPrefix(rem, "kh"):
			b.WriteString("خ")
			i += 2
		case strings.HasPrefix(rem, "gh"):
			b.WriteString("غ")
			i += 2
		case strings.HasPrefix(rem, "ph"):
			b.WriteString("پھ")
			i += 2
		case strings.HasPrefix(rem, "bh"):
			b.WriteString("بھ")
			i += 2
		case strings.HasPrefix(rem, "th"):
			b.WriteString("تھ")
			i += 2
		case strings.HasPrefix(rem, "dh"):
			b.WriteString("دھ")
			i += 2
		case strings.HasPrefix(rem, "aa"):
			if i == 0 {
				b.WriteString("آ")
			} else {
				b.WriteString("ا")
			}
			i += 2
		case strings.HasPrefix(rem, "ee"), strings.HasPrefix(rem, "ii"):
			b.WriteString("ی")
			i += 2
		case strings.HasPrefix(rem, "oo"), strings.HasPrefix(rem, "uu"):
			b.WriteString("و")
			i += 2
		default:
			ch := s[i]
			switch ch {
			case 'a':
				if i == 0 || i == len(s)-1 {
					b.WriteString("ا")
				}
			case 'b':
				b.WriteString("ب")
			case 'c':
				b.WriteString("ک")
			case 'd':
				b.WriteString("د")
			case 'e', 'i', 'y':
				b.WriteString("ی")
			case 'f':
				b.WriteString("ف")
			case 'g':
				b.WriteString("گ")
			case 'h':
				b.WriteString("ہ")
			case 'j':
				b.WriteString("ج")
			case 'k', 'q':
				b.WriteString("ک")
			case 'l':
				b.WriteString("ل")
			case 'm':
				b.WriteString("م")
			case 'n':
				b.WriteString("ن")
			case 'o', 'u', 'v', 'w':
				b.WriteString("و")
			case 'p':
				b.WriteString("پ")
			case 'r':
				b.WriteString("ر")
			case 's':
				b.WriteString("س")
			case 't':
				b.WriteString("ت")
			case 'x':
				b.WriteString("کس")
			case 'z':
				b.WriteString("ز")
			}
			i++
		}
	}
	return b.String()
}

// devaToScript maps Devanagari characters to any Brahmic Indian script using
// Unicode's shared ISCII block offsets, folding characters that a target
// script does not have (notably Tamil's unaspirated stops and Gurmukhi/Bengali
// nuances) so no invalid codepoints are ever produced.
func devaToScript(deva, code string) string {
	var offset rune
	switch code {
	case "hi", "mr", "ne":
		return deva
	case "bn", "as":
		offset = 0x0980 - 0x0900
	case "pa":
		offset = 0x0A00 - 0x0900
	case "gu":
		offset = 0x0A80 - 0x0900
	case "or":
		offset = 0x0B00 - 0x0900
	case "ta":
		offset = 0x0B80 - 0x0900
	case "te":
		offset = 0x0C00 - 0x0900
	case "kn":
		offset = 0x0C80 - 0x0900
	case "ml":
		offset = 0x0D00 - 0x0900
	default:
		return deva
	}

	var b strings.Builder
	for _, r := range deva {
		if r < 0x0900 || r > 0x097F {
			b.WriteRune(r)
			continue
		}
		// Normalize Devanagari-specific vowels/nukta before offsetting.
		switch r {
		case 'ऑ':
			r = 'ओ'
		case 'ॉ':
			r = 'ो'
		case 'ऍ':
			r = 'ए'
		case 'ॅ':
			r = 'े'
		case '़':
			continue // drop nukta for cleaner cross-script compatibility
		}

		// Target-script specific folding for characters absent from that block.
		switch code {
		case "ta":
			switch r {
			case 'ख', 'ग', 'घ':
				r = 'क'
			case 'छ', 'झ':
				r = 'च'
			case 'ठ', 'ड', 'ढ':
				r = 'ट'
			case 'थ', 'द', 'ध':
				r = 'त'
			case 'फ', 'ब', 'भ':
				r = 'प'
			case 'श':
				r = 'स'
			case 'ं':
				b.WriteString("ம்")
				continue
			case 'ँ':
				continue
			}
		case "pa":
			switch r {
			case 'ष':
				r = 'श'
			case 'ऋ':
				b.WriteString("ਰਿ")
				continue
			case 'ृ':
				b.WriteString("੍ਰਿ")
				continue
			case 'ँ':
				r = 'ं'
			}
		case "bn", "as":
			if r == 'व' {
				if code == "as" {
					b.WriteRune('ৱ')
				} else {
					b.WriteRune('ব')
				}
				continue
			}
			if code == "as" && r == 'र' {
				b.WriteRune('ৰ')
				continue
			}
		case "gu":
			if r == 'ँ' {
				r = 'ं'
			}
		case "te", "kn", "ml":
			if r == 'ँ' {
				r = 'ं'
			}
		}

		mapped := r + offset
		if unicode.IsLetter(mapped) || unicode.IsMark(mapped) || unicode.IsNumber(mapped) {
			b.WriteRune(mapped)
		}
	}
	return b.String()
}
