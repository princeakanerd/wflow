package speech

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"pehli-saans/backend/internal/nlu"
	"pehli-saans/backend/internal/ward"
)

var englishSmall = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen")
var englishTens = strings.Fields("twenty thirty forty fifty sixty seventy eighty ninety")
var speechTokens = regexp.MustCompile(`[\p{L}\p{M}]+|\d+(?:\.\d+)?|[:/,°]|[^\s]`)
var numericToken = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
var wordHyphen = regexp.MustCompile(`(\p{L})-(\p{L})`)
var numbers = buildNumbers()

func buildNumbers() map[string]int {
	m := map[string]int{}
	for n, aliases := range hindiNumberAliases {
		for _, alias := range strings.Fields(aliases) {
			m[alias] = n
		}
	}
	for n, word := range strings.Fields(devanagariNumbers) {
		m[norm.NFKC.String(word)] = n
	}
	for n, word := range englishSmall {
		m[word] = n
	}
	for i, word := range englishTens {
		m[word] = 20 + 10*i
	}
	return m
}

func wordNumber(word string) (float64, bool) {
	if numericToken.MatchString(word) {
		v, err := strconv.ParseFloat(word, 64)
		return v, err == nil
	}
	n, ok := numbers[word]
	return float64(n), ok
}

func englishTen(word string) bool {
	for _, tens := range englishTens {
		if word == tens {
			return true
		}
	}
	return false
}

func normalizeSpeech(text string) string {
	normalized, _ := normalizeDetailed(text)
	return normalized
}

// sentencePunctuation tokens carry no meaning for the grammar. Commas are
// kept: they separate numbers that must not be joined (one forty, three …).
var sentencePunctuation = map[string]bool{"।": true, "॥": true, ".": true, "!": true, "?": true, ";": true}

func normalizeDetailed(text string) (string, []Repair) {
	text = joinPhrases(norm.NFKC.String(expandContractions(strings.ToLower(text))))
	for {
		next := wordHyphen.ReplaceAllString(text, "$1 $2")
		if next == text {
			break
		}
		text = next
	}
	text = strings.Map(func(r rune) rune {
		if r >= '०' && r <= '९' {
			return '0' + r - '०'
		}
		return r
	}, text)
	raw := speechTokens.FindAllString(text, -1)
	tokens := raw[:0]
	for _, word := range raw {
		if !sentencePunctuation[word] {
			tokens = append(tokens, word)
		}
	}
	tokens, repairs := repairTokens(tokens)
	for i, word := range tokens {
		if replacement, ok := speechWords[word]; ok {
			tokens[i] = replacement
		} else if replacement, ok := extraWords[word]; ok {
			tokens[i] = replacement
		} else if bedWords[word] {
			tokens[i] = "bed"
		}
	}
	token := func(i int) string {
		if i < len(tokens) {
			return tokens[i]
		}
		return ""
	}
	out := []string{}
	for i := 0; i < len(tokens); i++ {
		word := tokens[i]
		value, ok := wordNumber(word)
		if !ok {
			if word == "sau" || word == "hundred" {
				out = append(out, "100")
			} else {
				out = append(out, word)
			}
			continue
		}
		next := token(i + 1)
		switch {
		case (next == "sau" || next == "hundred") && value < 10:
			value *= 100
			i++
			start := i + 1
			if token(start) == "and" {
				start++
			}
			if remainder, ok := wordNumber(token(start)); ok && remainder < 100 {
				i = start
				value += remainder
				last, ok := wordNumber(token(i + 1))
				if englishTen(token(i)) && ok && last > 0 && last < 10 {
					value += last
					i++
				}
			}
		case englishTen(word):
			if last, ok := wordNumber(next); ok && last > 0 && last < 10 {
				value += last
				i++
			}
		case value >= 1 && value <= 9 && word == englishSmall[int(value)] && englishTen(next):
			value = 100*value + float64(numbers[next])
			i++
			if last, ok := wordNumber(token(i + 1)); ok && last > 0 && last < 10 {
				value += last
				i++
			}
		}
		formatted := strconv.FormatFloat(value, 'f', -1, 64)
		if next := token(i + 1); next == "point" || next == "decimal" || next == "dashamlav" {
			var decimals strings.Builder
			for {
				digit, ok := wordNumber(token(i + 2))
				if !ok || digit < 0 || digit >= 10 || float64(int(digit)) != digit {
					break
				}
				decimals.WriteByte(byte('0' + int(digit)))
				i++
			}
			if decimals.Len() != 0 {
				formatted += "." + decimals.String()
				i++
			}
		}
		out = append(out, formatted)
	}
	return strings.TrimSpace(strings.Join(out, " ")), repairs
}

// handoverWord asks for the (read-only) ward handover in any phrasing.
var handoverWord = regexp.MustCompile(`(?:^|\s)handover(?:\s|$)`)

var commandIntents = map[string]string{
	"haan": "confirm", "sahi": "confirm", "yes": "confirm", "confirm": "confirm", "nahi": "cancel",
	"no": "cancel", "cancel": "cancel", "labour room shuru": "start", "pause listening": "pause",
	"resume listening": "resume", "stop listening": "stop", "repeat": "repeat", "help": "help",
	"haan sahi hai": "confirm", "ji haan sahi hai": "confirm", "ji haan": "confirm", "haan ji": "confirm",
	"sahi hai": "confirm", "yes correct": "confirm", "nahi galat hai": "cancel", "galat hai": "cancel",
	"nahi galat": "cancel", "no wrong": "cancel",
	// As a dictation app or a typing nurse writes them [BFR-LNG-17].
	"correct": "confirm", "yes it is correct": "confirm", "yes that is correct": "confirm", "that is correct": "confirm",
	"yes that is right": "confirm", "that is right": "confirm", "yes right": "confirm", "haan ji sahi hai": "confirm",
	"haan sahi": "confirm", "wrong": "cancel", "incorrect": "cancel", "that is wrong": "cancel", "no that is wrong": "cancel",
	"no it is wrong": "cancel", "that is incorrect": "cancel", "no that is incorrect": "cancel", "no that is not right": "cancel",
	"nahi ji galat hai": "cancel", "pichla hatao": "undo", "pichli entry hatao": "undo", "pichhli entry hatao": "undo",
	"undo": "undo", "undo that": "undo", "undo the last entry": "undo", "undo the last one": "undo",
	"remove the last entry": "undo", "delete the last entry": "undo",
	"handover": "handover", "kiski dhadkan baaki hai": "due", "who is due": "due", "doctor ko bata diya": "doctor_informed",
	"doctor informed": "doctor_informed", "pichhla hatao": "undo", "undo last entry": "undo",
	// Narration navigation for blind and hands-free users [BFR-ACC-03].
	"next": "narrate:next", "next one": "narrate:next", "previous": "narrate:previous", "go back": "narrate:previous",
	"slower": "narrate:slower", "speak slower": "narrate:slower", "faster": "narrate:faster", "speak faster": "narrate:faster",
	"read alerts": "narrate:alerts", "read ward": "narrate:ward", "agla": "narrate:next", "aage": "narrate:next",
	"pichhe": "narrate:previous", "dobara": "repeat", "phir se": "repeat", "dheere": "narrate:slower",
	"dheere bolo": "narrate:slower", "tez": "narrate:faster", "tez bolo": "narrate:faster",
}

const nToken = `(\d+(?:\.\d+)?)`

// perMinute is the optional rate unit after a heart rate or pulse.
const perMinute = `(?: bpm| beats per minute| beats / min| per minute| / min)?\b`

var (
	rxBP           = regexp.MustCompile(`^(?:bp|blood pressure) (\d+) (?:/|over|by|bata) (\d+)(?: mmhg)?\b`)
	rxContractions = regexp.MustCompile(`^(?:(?:contractions? )?(\d+) (?:contractions? )?(?:/|per|in) 10 (?:minutes?|min)|(?:contractions? )?(\d+) (?:contractions? )?10 (?:minutes? )?mein)\b`)
	rxLiquor       = regexp.MustCompile(`^(?:liquor|paani) (grade 3 meconium|meconium grade 3|khoon wala|meconium|clear|saaf|hara|green|blood|intact|unknown)\b`)
	rxBed          = regexp.MustCompile(`^bed (\d+)\b`)
	rxMulti        = regexp.MustCompile(`^bed (\d+(?: (?:aur|and) (?:bed )?\d+)+)(?: ,)? (?:fhr|dhadkan|heartbeat) (\d+(?: (?:aur|and) \d+)*)$`)
	rxDigits       = regexp.MustCompile(`\d+`)
	rxBabyHeart    = regexp.MustCompile(`(?:बच्चे|बच्चा|bachche|bacche|bachhe|bache|bachcha|baby|babys)(?: (?:ki|ka|ke|' s|'s|s))? (?:dhadkan|heartbeat|heart rate)`)
	// rxBedLast is a bed named last: "fhr 140 , bed 4", "pulse 88 for bed 2",
	// "dhadkan 140 bed 4 ki".
	rxBedLast      = regexp.MustCompile(`^(.+?)(?: ,)? (?:(?:for|on|of|in) )?bed (\d+)(?: (?:ka|ki|ke|wali|wale|par))?$`)
	rxRelative     = regexp.MustCompile(`(?:, )?(\d+) (?:minutes?|min) (?:ago|pehle)$`)
	rxCorrect      = regexp.MustCompile(`^(?:nahi|no|correct)(?: ,)? ` + nToken + `$`)
	rxNegation     = regexp.MustCompile(`^(fhr|dhadkan|heartbeat) \d+ (?:nahi|not)(?: ,)? (\d+)$`)
	rxQuery        = regexp.MustCompile(`^(?:ka haal|status|summary|handover|cervix history|kab se .* par hai)$`)
	rxHypothetical = regexp.MustCompile(`\b(?:agar|if|maybe|perhaps|shayad|dangerous|ho toh)\b`)
	rxSeconds      = regexp.MustCompile(`^(?:(?:each|lasting|for|of) )*` + nToken + ` (?:seconds?|secs?)\b(?: each)?`)
	// Postpartum and newborn [BFR-PPC-04].
	rxBloodLoss = regexp.MustCompile(`^(?:blood loss|bleeding|blood|khoon|raktasrav) (\d+)(?: (?:ml|millilit(?:re|er)s?|mililitar))?\b`)
	rxUterus    = regexp.MustCompile(`^(?:uterus|uterine tone|bachchedani|garbhashay) (firm|tight|contracted|hard|sakht|kadi|kada|soft|boggy|naram|dheeli|dheela)\b`)
	rxApgar     = regexp.MustCompile(`^apgar (\d{1,2})(?: (?:and|aur|,|/)? ?(\d{1,2}))?\b`)
	rxWeight    = regexp.MustCompile(`^(?:birth weight|baby weight|weight|vajan|wajan) (\d+(?:\.\d+)?)(?: ?(kg|kilo|kilogram|grams?|g))?\b`)
	rxApgar5    = regexp.MustCompile(`^apgar5 (\d{1,2})\b`)
	rxStarted   = regexp.MustCompile(`^(breastfeeding|stanpan|skin to skin|kangaroo care) (?:started|shuru|done|kiya|initiated)\b`)
	rxOxytocin  = regexp.MustCompile(`^oxytocin (\d+(?:\.\d+)?) (?:units?|iu)\b(?: (?:given|diya|lagaya|im))?`)
	rxBirth     = regexp.MustCompile(`^(?:baby hua|birth recorded)(?: ,)? (\d{1,2}) : (\d{2})(?: ,)?(?: (ladka|ladki|male|female))?(?: ,)?(?: (roya|cried))?$`)
)

var ordinaryPatterns = []struct {
	field string
	rx    *regexp.Regexp
}{
	{"fhr", regexp.MustCompile(`^(?:fhr|fetal heart rate|fetal heartbeat|heartbeat|dhadkan) ` + nToken + perMinute)},
	{"pulse", regexp.MustCompile(`^(?:maternal pulse|pulse) ` + nToken + perMinute)},
	{"dilation", regexp.MustCompile(`^(?:os|cervix|dilation|dilatation|munh) ` + nToken + `(?: cm| centimetres?| centimeters?)?(?: dilated)?\b`)},
	{"temperature", regexp.MustCompile(`^(?:temperature|temp) ` + nToken + `(?: (?:°|degrees?|deg))?(?: (fahrenheit|celsius|f|c))?\b`)},
	{"duration", regexp.MustCompile(`^(?:contraction duration|duration) ` + nToken + `(?: seconds?| sec| s)?\b`)},
}

var liquorAliases = map[string]string{
	"clear": "clear", "saaf": "clear", "hara": "green_ungraded", "green": "green_ungraded",
	"khoon wala": "blood", "blood": "blood", "grade 3 meconium": "meconium_3",
	"meconium grade 3": "meconium_3", "meconium": "green_ungraded", "intact": "intact", "unknown": "unknown",
}

func parseInt(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

func parseNumber(s string) float64 {
	n, _ := strconv.ParseFloat(s, 64)
	return n
}

func readingPrefix(text string) (ward.ObservationInput, string, bool) {
	cut := func(prefix string) string { return strings.TrimSpace(strings.TrimPrefix(text, prefix)) }
	if m := rxBP.FindStringSubmatch(text); m != nil {
		return ward.ObservationInput{Field: "bp", Value: map[string]any{
			"systolic": parseNumber(m[1]), "diastolic": parseNumber(m[2])}}, cut(m[0]), true
	}
	if m := rxLiquor.FindStringSubmatch(text); m != nil {
		return ward.ObservationInput{Field: "liquor", Value: liquorAliases[m[1]]}, cut(m[0]), true
	}
	if m := rxBloodLoss.FindStringSubmatch(text); m != nil {
		return ward.ObservationInput{Field: "blood_loss", Value: parseNumber(m[1])}, cut(m[0]), true
	}
	if m := rxUterus.FindStringSubmatch(text); m != nil {
		tone := "soft"
		switch m[1] {
		case "firm", "tight", "contracted", "hard", "sakht", "kadi", "kada":
			tone = "firm"
		}
		return ward.ObservationInput{Field: "uterine_tone", Value: tone}, cut(m[0]), true
	}
	if m := rxApgar.FindStringSubmatch(text); m != nil {
		// "APGAR 8 and 9" records both; the second is the five-minute score.
		row := ward.ObservationInput{Field: "apgar1", Value: parseNumber(m[1])}
		rest := cut(m[0])
		if m[2] != "" {
			rest = "apgar5 " + m[2] + " " + rest
		}
		return row, strings.TrimSpace(rest), true
	}
	if m := rxApgar5.FindStringSubmatch(text); m != nil {
		return ward.ObservationInput{Field: "apgar5", Value: parseNumber(m[1])}, cut(m[0]), true
	}
	if m := rxWeight.FindStringSubmatch(text); m != nil {
		v := parseNumber(m[1])
		switch m[2] {
		case "kg", "kilo", "kilogram":
			v *= 1000
		case "":
			if v < 10 {
				v *= 1000 // "weight 2.8" means kilograms
			}
		}
		return ward.ObservationInput{Field: "birth_weight", Value: math.Round(v)}, cut(m[0]), true
	}
	if m := rxStarted.FindStringSubmatch(text); m != nil {
		field := "breastfeeding"
		if m[1] == "skin to skin" || m[1] == "kangaroo care" {
			field = "skin_to_skin"
		}
		return ward.ObservationInput{Field: field, Value: "started"}, cut(m[0]), true
	}
	if m := rxOxytocin.FindStringSubmatch(text); m != nil {
		return ward.ObservationInput{Field: "oxytocin", Value: parseNumber(m[1])}, cut(m[0]), true
	}
	if m := rxContractions.FindStringSubmatch(text); m != nil {
		return ward.ObservationInput{Field: "contractions", Value: parseNumber(m[1] + m[2])}, cut(m[0]), true
	}
	for _, rule := range ordinaryPatterns {
		if m := rule.rx.FindStringSubmatch(text); m != nil {
			row := ward.ObservationInput{Field: rule.field, Value: parseNumber(m[1])}
			if rule.field == "temperature" && (m[2] == "f" || m[2] == "fahrenheit") {
				unit := "°F"
				row.Unit = &unit
			}
			return row, cut(m[0]), true
		}
	}
	return ward.ObservationInput{}, text, false
}

type Command struct {
	Intent      string            `json:"intent"`
	Ambiguities []ward.Ambiguity  `json:"ambiguities,omitempty"`
	Bed         int               `json:"bed,omitempty"`
	Code        string            `json:"code,omitempty"`
	Entries     []ward.EntryInput `json:"entries,omitempty"`
	Value       *float64          `json:"value,omitempty"`
	StageChange *ward.StageInput  `json:"stageChange,omitempty"`
	// Classifier is set when the trained model decided the response.
	Classifier *nlu.Prediction `json:"classifier,omitempty"`
	// decided marks an explicit grammar decision (a question or hypothetical)
	// that the classifier must not override.
	decided bool
}

// keywordsBeforeNumbers are tokens after which a recogniser's comma is noise:
// "bed, 3", "dhadkan, 140" and "bp, 140" mean "bed 3", "dhadkan 140", "bp 140".
var keywordsBeforeNumbers = map[string]bool{
	"bed": true, "fhr": true, "dhadkan": true, "heartbeat": true, "pulse": true, "bp": true,
	"temperature": true, "temp": true, "os": true, "cervix": true, "munh": true, "dilation": true,
	"dilatation": true, "duration": true, "blood": true, "khoon": true, "bleeding": true, "apgar": true,
	"weight": true, "vajan": true, "oxytocin": true,
}

// dropKeywordCommas removes a comma only between a keyword and a number. A
// comma between two numbers is kept: it stops "one forty, three" from being
// read as 143.
// rxLeadingBid accepts "BID" as bed only at the very start and directly
// before a number: Whisper writes "BID 4 BP …" for "बेड चार, बीपी …". Elsewhere
// BID keeps its clinical meaning (twice daily).
var rxLeadingBid = regexp.MustCompile(`^bid (\d)`)

func dropKeywordCommas(text string) string {
	text = rxLeadingBid.ReplaceAllString(text, "bed $1")
	text = strings.ReplaceAll(text, "hand over", "handover")
	tokens := strings.Fields(text)
	out := tokens[:0:0]
	for i, t := range tokens {
		if t == "," && i > 0 && i+1 < len(tokens) && keywordsBeforeNumbers[tokens[i-1]] && numericToken.MatchString(tokens[i+1]) {
			continue
		}
		out = append(out, t)
	}
	return strings.Join(out, " ")
}

// mentionsMeasurement reports whether any position in text starts a reading.
func mentionsMeasurement(text string) bool {
	tokens := strings.Fields(text)
	for i := range tokens {
		if _, _, ok := readingPrefix(strings.Join(tokens[i:], " ")); ok {
			return true
		}
	}
	return false
}

// Interpret parses typed or dictated text with no recogniser metadata.
func Interpret(raw string, captured ward.Instant) Command {
	return InterpretWith(raw, captured, Options{})
}

// InterpretWith parses a transcript and annotates record commands with the
// ambiguities that make their read-back more specific.
func InterpretWith(raw string, captured ward.Instant, opts Options) Command {
	return interpret(raw, captured, opts, defaultModel())
}

func interpret(raw string, captured ward.Instant, opts Options, model *nlu.Model) Command {
	normalized, repairs := normalizeDetailed(raw)
	text := tidyDictation(dropKeywordCommas(strings.TrimSpace(strings.TrimRight(normalized, ".!?"))))
	// "The baby's heartbeat" is how nurses (and the Hindi read-back) say
	// fetal heart rate: बच्चे की धड़कन, bachche ki dhadkan, baby's heartbeat.
	text = rxBabyHeart.ReplaceAllString(text, "dhadkan")
	cmd := interpretNormalized(raw, text, captured)
	if cmd.Intent == "other" && !cmd.decided {
		cmd = classify(raw, text, model)
	}
	annotate(&cmd, raw, repairs, opts)
	return cmd
}

func interpretNormalized(raw, text string, captured ward.Instant) Command {
	// Whole-phrase commands ignore a recogniser's commas ("नहीं, गलत है").
	if intent, ok := commandIntents[strings.Join(strings.Fields(strings.ReplaceAll(text, ",", " ")), " ")]; ok {
		if action, ok := strings.CutPrefix(intent, "narrate:"); ok {
			return Command{Intent: "narrate", Code: action}
		}
		return Command{Intent: intent}
	}
	if m := rxCorrect.FindStringSubmatch(text); m != nil {
		value := parseNumber(m[1])
		return Command{Intent: "correct", Value: &value}
	}
	if strings.HasSuffix(strings.TrimSpace(raw), "?") && rxMulti.MatchString(text) {
		return Command{Intent: "other", decided: true}
	}
	if m := rxMulti.FindStringSubmatch(text); m != nil {
		beds, values := rxDigits.FindAllString(m[1], -1), rxDigits.FindAllString(m[2], -1)
		if len(beds) != len(values) {
			return Command{Intent: "clarify", Code: "BED_VALUE_COUNT"}
		}
		entries := []ward.EntryInput{}
		for i, bed := range beds {
			entries = append(entries, ward.EntryInput{Bed: parseInt(bed), Observations: []ward.ObservationInput{
				{Field: "fhr", Value: parseNumber(values[i]), Evidence: &raw}}})
		}
		return Command{Intent: "record", Entries: entries}
	}
	if handoverWord.MatchString(text) && !strings.Contains(text, "bed") {
		return Command{Intent: "handover"}
	}
	text = bedLast(text)
	placement := rxBed.FindStringSubmatch(text)
	if placement == nil && (rxSpeculative.MatchString(text) || rxSpeculative.MatchString(raw)) {
		return Command{Intent: "other", decided: true}
	}
	if placement == nil {
		// A measurement without a usable bed is a command the nurse meant:
		// ask for the bed rather than ignore it, and never pick one for her.
		// ("bed" alone is not enough: "bed sheet badal do" is chatter, and
		// its "do" (give) normalises to the number 2.)
		if mentionsMeasurement(text) {
			return Command{Intent: "clarify", Code: "BED_REQUIRED"}
		}
		return Command{Intent: "other"}
	}
	bed := parseInt(placement[1])
	text = strings.TrimLeftFunc(strings.TrimPrefix(text, placement[0]), func(c rune) bool { return unicode.IsSpace(c) || c == ',' })
	if rxQuery.MatchString(text) {
		return Command{Intent: "query", Bed: bed}
	}
	if rxHypothetical.MatchString(text) || strings.HasSuffix(strings.TrimSpace(raw), "?") {
		return Command{Intent: "other", decided: true}
	}
	switch text {
	case "doctor informed", "doctor ko bata diya":
		return Command{Intent: "doctor_informed", Bed: bed}
	case "pichhla hatao", "pichla hatao", "undo last entry", "undo the last entry", "undo":
		return Command{Intent: "undo", Bed: bed}
	case "second stage", "2 stage", "pushing started", "pushing shuru":
		return Command{Intent: "stage", Bed: bed, StageChange: &ward.StageInput{Stage: "second",
			Pushing: strings.HasPrefix(text, "pushing")}}
	}
	if m := rxBirth.FindStringSubmatch(text); m != nil {
		hour, minute := parseInt(m[1]), parseInt(m[2])
		ist := time.FixedZone("IST", 19_800)
		day := captured.In(ist)
		born := ward.At(time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, ist))
		if hour > 23 || minute > 59 || born.After(captured.Time) {
			return Command{Intent: "clarify", Bed: bed, Code: "UNRESOLVED_TIME"}
		}
		birth := &ward.Birth{Cry: "unknown", Sex: "unknown"}
		switch m[3] {
		case "ladka", "male":
			birth.Sex = "male"
		case "ladki", "female":
			birth.Sex = "female"
		}
		if m[4] != "" {
			birth.Cry = "cried"
		}
		return Command{Intent: "stage", Bed: bed, StageChange: &ward.StageInput{Stage: "birth", EffectiveAt: &born, Birth: birth}}
	}
	entry := ward.EntryInput{Bed: bed}
	if location := rxRelative.FindStringSubmatchIndex(text); location != nil {
		minutes := parseInt(text[location[2]:location[3]])
		if minutes < 0 || minutes > 10_080 {
			return Command{Intent: "clarify", Bed: bed, Code: "UNRESOLVED_TIME"}
		}
		when := ward.At(captured.Add(-time.Duration(minutes) * time.Minute))
		entry.ObservedAt, text = &when, strings.TrimSpace(text[:location[0]])
	}
	if m := rxNegation.FindStringSubmatch(text); m != nil {
		text = m[1] + " " + m[2]
	}
	hasContractions := false
	for text != "" {
		text = trimSeparators(text)
		if text == "" {
			break
		}
		row, tail, ok := readingPrefix(text)
		if !ok && hasContractions {
			if m := rxSeconds.FindStringSubmatch(text); m != nil {
				row, tail, ok = ward.ObservationInput{Field: "duration", Value: parseNumber(m[1])},
					strings.TrimSpace(strings.TrimPrefix(text, m[0])), true
			}
		}
		if !ok {
			return Command{Intent: "clarify", Bed: bed, Code: "UNRESOLVED_MEASUREMENT"}
		}
		hasContractions = hasContractions || row.Field == "contractions"
		row.Evidence = &raw
		entry.Observations = append(entry.Observations, row)
		text = tail
	}
	if len(entry.Observations) == 0 {
		return Command{Intent: "clarify", Bed: bed, Code: "OBSERVATION_REQUIRED"}
	}
	return Command{Intent: "record", Entries: []ward.EntryInput{entry}}
}

func trimSeparators(s string) string {
	for {
		next := s
		for _, filler := range readingFillers {
			if next == filler {
				next = ""
			} else if rest, ok := strings.CutPrefix(next, filler+" "); ok {
				next = strings.TrimSpace(rest)
			}
		}
		if next == s {
			return s
		}
		s = next
	}
}

// bedLast moves a bed named at the end of a command to the front ("FHR 140,
// bed 4" is "bed 4, FHR 140"), so it is read exactly as if said first.
// Only a single bed at the very end is moved: a bed elsewhere, or two beds,
// still asks which bed was meant.
func bedLast(text string) string {
	if rxBed.MatchString(text) || strings.Count(text, "bed") != 1 {
		return text
	}
	m := rxBedLast.FindStringSubmatch(text)
	if m == nil || !mentionsMeasurement(m[1]) {
		return text
	}
	return "bed " + m[2] + " , " + strings.TrimSpace(m[1])
}
