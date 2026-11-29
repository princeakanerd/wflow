// Package lang turns Marathi, Bengali and Tamil transcripts into the
// canonical tokens the command grammar already understands, so every safety
// rule (no fuzzy numbers, bed required, ambiguity hints, speculative guard)
// applies unchanged [BFR-LNG-01–05].
//
// The vocabulary is closed: number words come from Unicode CLDR spell-out
// rules, keywords from the tables in vocab.go, and every other native word
// becomes the inert placeholder "x". A native word can therefore never be
// reinterpreted through the Hindi lexicon (Marathi "सौ" is an honorific,
// not "hundred").
package lang

import (
	"embed"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

//go:embed cldr/*.xml
var cldrFiles embed.FS

// Placeholder replaces native words outside the vocabulary.
const Placeholder = "x"

// Language is one front-end.
type Language struct {
	Locale string
	Name   string
	// Enabled is set only after the speech harness reports zero critical
	// outcomes for the language [BFR-LNG-05]; see docs/SPEECH_EVAL_LANGUAGES.md.
	Enabled bool
	// zero is the language's digit zero (০, ०, ௦); 0 when it has none.
	zero rune
	// phrases maps NFC token sequences (space-joined) to canonical text.
	phrases map[string]string
	longest int
	// hundreds maps a hundreds prefix that is followed by a remainder
	// ("एकशे") to its value, for "एकशे 40" written with digits.
	hundreds map[string]int
	numbers  map[int]string // canonical spelling, for tests and scripts
	suffixes []string
	// numberWords and keywordWords are the single words of number and
	// keyword phrases, for spelling correction.
	numberWords, keywordWords map[string]bool
	// numberBeforeBed rewrites "<n> bed" to "bed <n>".
	numberBeforeBed bool
	copulas         map[string]bool
}

// numberContext are the canonical tokens after which a number is expected:
// there a copula word is read as the number it also is ("बेड छ" is bed 6).
var numberContext = map[string]bool{"": true, ",": true, "bed": true, "and": true, "by": true, "point": true,
	"fhr": true, "pulse": true, "bp": true, "temperature": true, "cervix": true, "duration": true, "contraction": true,
	"minute mein": true, "apgar": true, "weight": true, "oxytocin": true, "blood loss": true}

// registry builds each front-end on first use. Building one expands 0–999
// through the CLDR rules, and doing all of them at start-up cost every
// process half a second (six under the race detector) before it served
// anything. Every language is built and checked by the package tests, so
// an error in the embedded data still fails CI rather than a ward.
var registry = func() map[string]*lazyLanguage {
	m := map[string]*lazyLanguage{}
	for _, v := range vocabularies {
		m[v.locale] = &lazyLanguage{v: v}
	}
	return m
}()

type lazyLanguage struct {
	v    vocabulary
	once sync.Once
	l    *Language
}

func (z *lazyLanguage) get() *Language {
	z.once.Do(func() {
		l, err := build(z.v)
		if err != nil {
			panic(fmt.Sprintf("lang %s: %v", z.v.locale, err)) // embedded data: a programming error
		}
		z.l = l
	})
	return z.l
}

// Get returns the front-end for a locale, or nil.
func Get(locale string) *Language {
	if z, ok := registry[locale]; ok {
		return z.get()
	}
	return nil
}

// Warm builds every front-end now, for a server that would rather pay at
// start-up than on a nurse's first command in a language.
func Warm() {
	for _, z := range registry {
		z.get()
	}
}

// Locales lists every front-end, enabled or not, sorted.
func Locales() []string {
	out := []string{}
	for l := range registry {
		out = append(out, l)
	}
	slices.Sort(out)
	return out
}

func clean(s string) string {
	s = norm.NFC.String(s)
	return strings.Map(func(r rune) rune {
		if r == '‌' || r == '‍' {
			return -1 // zero-width joiners vary between writers
		}
		return unicode.ToLower(r)
	}, s)
}

func build(v vocabulary) (*Language, error) {
	var sets ruleSets
	if v.cldr != "" {
		raw, err := cldrFiles.ReadFile("cldr/" + v.cldr + ".xml")
		if err != nil {
			return nil, err
		}
		if sets, err = parseRBNF(string(raw)); err != nil {
			return nil, err
		}
	}
	l := &Language{Locale: v.locale, Name: v.name, Enabled: v.enabled, zero: v.zero,
		phrases: map[string]string{}, hundreds: map[string]int{}, numbers: map[int]string{},
		suffixes: v.suffixes, numberBeforeBed: v.numberBeforeBed, copulas: map[string]bool{},
		numberWords: map[string]bool{}, keywordWords: map[string]bool{}}
	for _, c := range v.copulas {
		l.copulas[clean(c)] = true
	}
	add := func(phrase, canonical string) {
		key := strings.Join(strings.Fields(clean(phrase)), " ")
		if key == "" {
			return
		}
		if prev, ok := l.phrases[key]; ok && prev != canonical {
			panic(fmt.Sprintf("%s: %q maps to both %q and %q", v.locale, key, prev, canonical))
		}
		l.phrases[key] = canonical
		l.longest = max(l.longest, len(strings.Fields(key)))
	}
	for n := 0; n <= 999 && sets != nil; n++ {
		for _, set := range []string{"%spellout-numbering", "%spellout-cardinal"} {
			words, err := sets.format(set, n)
			if err != nil {
				return nil, fmt.Errorf("%s %d: %w", set, n, err)
			}
			add(words, fmt.Sprint(n))
			if set == "%spellout-numbering" {
				l.numbers[n] = clean(words)
			}
			for _, variant := range v.numberVariants(words) {
				add(variant, fmt.Sprint(n))
			}
		}
	}
	for n, words := range v.extraNumbers {
		for _, w := range words {
			add(w, fmt.Sprint(n))
		}
	}
	// A hundreds prefix is what N01's spelling has before N-zero-one's "1".
	for h := 1; h <= 9; h++ {
		full, one := l.numbers[h*100+1], l.numbers[1]
		if prefix, ok := strings.CutSuffix(full, one); ok {
			l.hundreds[strings.TrimSpace(prefix)] = h * 100
		}
	}
	for native, canonical := range v.keywords {
		add(native, canonical)
	}
	for _, filler := range v.fillers {
		add(filler, "")
	}
	for phrase, canonical := range l.phrases {
		for _, w := range strings.Fields(phrase) {
			if isDigits(canonical) {
				l.numberWords[w] = true
			} else if canonical != "" {
				l.keywordWords[w] = true
			}
		}
	}
	for w := range l.numberWords {
		delete(l.keywordWords, w) // a word in both is treated as a number
	}
	return l, nil
}

// KeywordPhrases lists the language's non-number vocabulary phrases.
func (l *Language) KeywordPhrases() []string {
	out := []string{}
	for phrase, canonical := range l.phrases {
		if canonical != "" && !isDigits(canonical) {
			out = append(out, phrase)
		}
	}
	slices.Sort(out)
	return out
}

// Number returns the CLDR spelling of n (0–999), or the number in the
// language's own digits when it has no spell-out rules.
func (l *Language) Number(n int) string {
	if w, ok := l.numbers[n]; ok {
		return w
	}
	if l.zero == 0 {
		return strconv.Itoa(n)
	}
	return strings.Map(func(r rune) rune { return l.zero + (r - '0') }, strconv.Itoa(n))
}

// HasNumberWords reports whether numbers come from CLDR words.
func (l *Language) HasNumberWords() bool { return len(l.numbers) > 0 }

// Canonical converts a transcript into canonical grammar text. unknown counts
// native words replaced by the placeholder.
func (l *Language) Canonical(raw string) (text string, unknown int) {
	tokens := l.correct(tokenize(clean(raw), l.zero))
	var out []string
	for i := 0; i < len(tokens); {
		if l.copula(tokens, i, out) {
			i++
			continue
		}
		matched := false
		for n := min(l.longest+2, len(tokens)-i); n >= 1; n-- {
			if canonical, ok := l.lookup(tokens[i : i+n]); ok {
				if canonical != "" {
					out = append(out, canonical)
				}
				i += n
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		t := tokens[i]
		i++
		if stem, ok := l.stripSuffix(t); ok {
			out = append(out, stem)
			continue
		}
		if digits, ok := l.digitsWithSuffix(t); ok {
			out = append(out, digits) // "4ের", "4ची": a dictation app writes digits, the case ending stays
			continue
		}
		switch {
		case isASCII(t):
			out = append(out, t) // digits, punctuation or English the recogniser wrote in Latin script
		case l.hundreds[t] != 0 && i < len(tokens) && isDigits(tokens[i]):
			// "एकशे 40": a hundreds word followed by digits.
			var rest int
			fmt.Sscan(tokens[i], &rest)
			if rest < 100 {
				out = append(out, fmt.Sprint(l.hundreds[t]+rest))
				i++
			} else {
				out = append(out, Placeholder)
				unknown++
			}
		default:
			out = append(out, Placeholder)
			unknown++
		}
	}
	// A sentence-final danda or full stop became a comma; nothing follows it.
	for len(out) > 0 && out[len(out)-1] == "," {
		out = out[:len(out)-1]
	}
	text = strings.Join(out, " ")
	if l.numberBeforeBed {
		text = numberThenBed.ReplaceAllString(text, "${1}bed $2")
	}
	return text, unknown
}

var numberThenBed = regexp.MustCompile(`(^|, )(\d+) bed\b`)

// lookup matches a token sequence. A keyword phrase may span a recogniser's
// commas ("नाही, चूक आहे"); a number phrase may not, because a comma between
// number words separates two numbers.
func (l *Language) lookup(tokens []string) (string, bool) {
	if tokens[0] == "," || tokens[len(tokens)-1] == "," {
		return "", false
	}
	if canonical, ok := l.phrases[strings.Join(tokens, " ")]; ok {
		return canonical, true
	}
	kept := tokens[:0:0]
	for _, t := range tokens {
		if t != "," {
			kept = append(kept, t)
		}
	}
	if len(kept) == len(tokens) || len(kept) > l.longest {
		return "", false
	}
	canonical, ok := l.phrases[strings.Join(kept, " ")]
	if !ok || canonical == "" || isDigits(canonical) {
		return "", false
	}
	return canonical, true
}

// correct replaces a misspelt keyword word with the vocabulary word one
// edit away ("थोके" → "ठोके", "கவறு" → "தவறு") before phrases are matched, so
// it works inside multi-word phrases too. Numbers are never corrected: a
// word within one edit of any number word, or shorter than three letters,
// or near two different keyword words, is left alone, as in the Hindi
// grammar.
func (l *Language) correct(tokens []string) []string {
	out := make([]string, len(tokens))
	for i, t := range tokens {
		out[i] = t
		r := []rune(t)
		if len(r) < 3 || isASCII(t) || l.numberWords[t] || l.keywordWords[t] {
			continue
		}
		near := ""
		for _, set := range []map[string]bool{l.numberWords, l.keywordWords} {
			for w := range set {
				if len([]rune(w)) < 3 || editDistance(r, []rune(w)) > 1 {
					continue
				}
				if l.numberWords[w] || near != "" && near != w {
					near = "-" // near a number or ambiguous
				} else if near == "" {
					near = w
				}
			}
		}
		if near != "" && near != "-" {
			out[i] = near
		}
	}
	return out
}

func editDistance(a, b []rune) int {
	if d := len(a) - len(b); d > 1 || d < -1 {
		return 2
	}
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// copula reports whether tokens[i] is a word that also means "is", used as
// "is": it ends a clause ("…१४० छ", "…१४० छ र …") after something that
// cannot take a number. Where a number is expected ("बेड छ", "धड्कन छ") or
// a longer number goes on ("छ सय"), it stays the number.
func (l *Language) copula(tokens []string, i int, out []string) bool {
	if !l.copulas[tokens[i]] {
		return false
	}
	if next := i + 1; next < len(tokens) && tokens[next] != "," && tokens[next] != "?" && l.phrases[tokens[next]] != "and" {
		return false
	}
	prev := ""
	if len(out) > 0 {
		prev = out[len(out)-1]
	}
	return !numberContext[prev]
}

// digitsWithSuffix reads digits followed by exactly one case ending of the
// language ("4ের" → 4). Anything else after the digits is not a number.
func (l *Language) digitsWithSuffix(t string) (string, bool) {
	end := strings.IndexFunc(t, func(r rune) bool { return r < '0' || r > '9' })
	if end <= 0 || !slices.Contains(l.suffixes, t[end:]) {
		return "", false
	}
	return t[:end], true
}

// stripSuffix looks a word up again without a case ending ("চারের" → 4).
func (l *Language) stripSuffix(t string) (string, bool) {
	for _, suffix := range l.suffixes {
		if stem, ok := strings.CutSuffix(t, suffix); ok && stem != "" {
			if canonical, ok := l.phrases[stem]; ok && canonical != "" {
				return canonical, true
			}
		}
	}
	return "", false
}

// separators become their own tokens; the danda and the Urdu full stop end
// a sentence like ".".
const separators = ",।॥۔?!/:;\"'()،؛؟"

func tokenize(s string, zero rune) []string {
	var b strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case zero != 0 && r >= zero && r <= zero+9:
			r = '0' + (r - zero)
		case r >= '٠' && r <= '٩': // Arabic-Indic digits, which Sindhi and Urdu writers also use
			r = '0' + (r - '٠')
		case r >= '۰' && r <= '۹': // Extended Arabic-Indic digits
			r = '0' + (r - '۰')
		}
		switch {
		case r == '.' || r == '٫':
			// Keep a decimal point between digits (Urdu writes ٫); otherwise
			// it ends a sentence.
			if i > 0 && i+1 < len(runes) && isDigitRune(runes[i-1], zero) && isDigitRune(runes[i+1], zero) {
				b.WriteRune('.')
			} else {
				b.WriteRune(' ')
			}
		case strings.ContainsRune(separators, r):
			switch r {
			case '।', '॥', '۔', '،': // danda, Urdu full stop and Arabic-script comma
				r = ','
			case '؛':
				r = ';'
			case '؟':
				r = '?'
			}
			b.WriteRune(' ')
			b.WriteRune(r)
			b.WriteRune(' ')
		case r == '-' || r == '–':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Fields(b.String())
}

func isDigitRune(r, zero rune) bool {
	return r >= '0' && r <= '9' || zero != 0 && r >= zero && r <= zero+9 || r >= '٠' && r <= '٩' || r >= '۰' && r <= '۹'
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
