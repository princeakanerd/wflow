package speech

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// This file makes normalisation robust to how real recognisers spell
// labour-room speech. Every rule was derived from whisper large-v3-turbo
// output on Hindi commands (see robust_test.go for the observed transcripts).
//
// Safety policy:
//   - Keywords (bed, field names) may be fuzzily matched: a wrong keyword is
//     caught by the mandatory read-back and cannot invent a value.
//   - Numbers are never fuzzily matched. Only documented orthographic
//     variants and exact compound splits are accepted; anything else stays
//     unknown and leads to a clarification [ASR-010].

func init() {
	// Source literals may be precomposed or decomposed; compare in NFKC.
	for _, m := range []map[string]string{numberVariants, keywordTargets, extraWords} {
		for k, v := range m {
			delete(m, k)
			m[norm.NFKC.String(k)] = norm.NFKC.String(v)
		}
	}
	for k := range bedWords {
		delete(bedWords, k)
		bedWords[norm.NFKC.String(k)] = true
	}
	for k, v := range speechWords {
		if n := norm.NFKC.String(k); n != k {
			speechWords[n] = v
		}
	}
}

// Repair records a normalisation change so it can be surfaced for review.
type Repair struct {
	Heard  string `json:"heard"`
	Became string `json:"became"`
	Kind   string `json:"kind"` // keyword, compound, variant
}

// bedWords are the spellings of "bed" observed from recognisers. They are an
// explicit list rather than a fuzzy rule because बेटा (son) is one edit away.
var bedWords = map[string]bool{"बेड": true, "बेड़": true, "बेट": true, "बेर": true, "बीड": true, "बेद": true, "बीट": true, "bed": true}

// numberVariants are alternative spellings of number words, not guesses.
var numberVariants = map[string]string{
	"नब्वे": "नब्बे", "नबे": "नब्बे", "पांच": "पाँच", "छः": "छह", "छे": "छह", "बत्तिस": "बत्तीस",
	"चालिस": "चालीस", "पचपन्न": "पचपन", "अठासी": "अट्ठासी", "अठाईस": "अट्ठाईस", "अठावन": "अट्ठावन", "अठानवे": "अट्ठानवे",
	// Aspiration spelling variants of छियानवे (96); no other number is close.
	"चियानवे": "छियानवे", "च्यानवे": "छियानवे",
}

// keywordTargets is the closed vocabulary that fuzzy matching may map to.
// Values are the canonical token produced by speechWords for that keyword.
var keywordTargets = map[string]string{
	"धड़कन": "dhadkan", "नाड़ी": "pulse", "तापमान": "temperature", "कॉन्ट्रैक्शन": "contraction",
	"सेकंड": "second", "मिनट": "minute", "सेंटीमीटर": "cm", "dhadkan": "dhadkan", "contraction": "contraction",
	"temperature": "temperature", "heartbeat": "heartbeat", "pulse": "pulse", "cervix": "cervix",
	"दशमलव": "dashamlav", "डॉक्टर": "doctor", "हैंडओवर": "handover",
}

// extraWords are spellings seen in recogniser output that map directly.
var extraWords = map[string]string{
	"सिकंड": "second", "मिनिट": "minute", "नाडी": "pulse", "नारी": "pulse", "बटा": "bata", "दशमलव": "dashamlav",
	"डेसीमल": "dashamlav", "ओवर": "over", "हैंडओवर": "handover", "हेंडओवर": "handover",
	"सर्विक्स": "cervix", "मुँह": "munh", "मुंह": "munh", "पिछला": "pichhla", "हटाओ": "hatao",
	"जी": "ji", "गलत": "galat", "घलत": "galat", "हैंड": "hand",
}

// skeleton removes nukta dots and normalises the script so that spelling
// differences such as धड़कन / धरकन / धडकन compare by base letters.
func skeleton(word string) string {
	return strings.ReplaceAll(norm.NFKD.String(word), "़", "")
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// fuzzyKeyword maps a token to a keyword when exactly one target lies within
// one edit of it (on skeletons) and the token is long enough to be safe.
func fuzzyKeyword(token string) (string, bool) {
	if utf8.RuneCountInString(skeleton(token)) < 4 {
		return "", false
	}
	match, found := "", 0
	seen := map[string]bool{}
	for target, canonical := range keywordTargets {
		if editDistance(skeleton(token), skeleton(target)) <= 1 && !seen[canonical] {
			seen[canonical] = true
			match = canonical
			found++
		}
	}
	return match, found == 1
}

// knownToken reports whether a token already has a meaning.
func knownToken(t string) bool {
	if _, ok := speechWords[t]; ok {
		return true
	}
	if _, ok := extraWords[t]; ok {
		return true
	}
	if _, ok := numbers[t]; ok {
		return true
	}
	if _, ok := keywordTargets[t]; ok {
		return true // already the keyword: nothing was repaired
	}
	return bedWords[t] || t == "सौ" || t == "सो" || t == "sau" || t == "contractions"
}

// splitCompound splits a token that recognisers fused from two known words,
// e.g. सौचालीस → सौ चालीस, एकसो → एक सो, बेरदो → बेर दो, बटानब्बे → बटा नब्बे.
// Both halves must be known exactly; no part is guessed.
func splitCompound(t string) ([]string, bool) {
	runes := []rune(t)
	for i := 1; i < len(runes); i++ {
		left, right := string(runes[:i]), string(runes[i:])
		if !isWordStart(runes[i]) {
			continue
		}
		if knownToken(left) && knownToken(right) {
			return []string{left, right}, true
		}
	}
	return nil, false
}

// isWordStart rejects splits that would start a word with a dependent vowel
// sign or virama, which cannot begin a Devanagari word.
func isWordStart(r rune) bool {
	return !(r >= 0x093E && r <= 0x094D) && r != 0x0902 && r != 0x0901 && r != 0x093C
}

// phraseJoins rejoin words recognisers split: "ताप मान", "hand over".
var phraseJoins = [][2]string{{"ताप मान", "तापमान"}}

// joinPhrases runs before tokenisation on NFKC text.
func joinPhrases(text string) string {
	for _, j := range phraseJoins {
		text = strings.ReplaceAll(text, norm.NFKC.String(j[0]), norm.NFKC.String(j[1]))
	}
	return text
}

// repairTokens applies variants, compound splits and keyword fuzzing.
func repairTokens(tokens []string) ([]string, []Repair) {
	var out []string
	var repairs []Repair
	for _, t := range tokens {
		switch {
		case knownToken(t):
			out = append(out, t)
		case numberVariants[t] != "":
			repairs = append(repairs, Repair{t, numberVariants[t], "variant"})
			out = append(out, numberVariants[t])
		default:
			if parts, ok := splitCompound(t); ok {
				repairs = append(repairs, Repair{t, strings.Join(parts, " "), "compound"})
				out = append(out, parts...)
			} else if k, ok := fuzzyKeyword(t); ok {
				repairs = append(repairs, Repair{t, k, "keyword"})
				out = append(out, k)
			} else {
				out = append(out, t)
			}
		}
	}
	// सो is "hundred" only directly after a number word; elsewhere it means
	// "sleep" (सो रहा था) and must stay unchanged.
	for i := 1; i < len(out); i++ {
		if out[i] == "सो" {
			if _, isNumber := wordNumber(out[i-1]); isNumber {
				out[i] = "सौ"
			}
		}
	}
	return out, repairs
}
