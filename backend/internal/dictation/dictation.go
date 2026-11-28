// Package dictation turns a dictated transcript into note text: spoken
// punctuation and line breaks become symbols, and "scratch that" removes the
// previous sentence [BFR-DIC-03]. Nurses in India say these commands in
// English even inside another language, so the English words are accepted
// in every language, in Latin script and as written by recognisers in
// Devanagari, alongside Hindi forms. "Period" is deliberately not a
// command: it is a clinical word ("the period of labour").
package dictation

import (
	"regexp"
	"strings"
)

type command struct {
	phrases []string
	symbol  string // "" for an edit command
}

var commands = []command{
	{[]string{"full stop", "फुल स्टॉप", "फुलस्टॉप", "पूर्ण विराम", "पूर्णविराम"}, "."},
	{[]string{"comma", "कॉमा", "कोमा", "अल्पविराम"}, ","},
	{[]string{"question mark", "क्वेश्चन मार्क", "प्रश्नवाचक चिह्न"}, "?"},
	{[]string{"new line", "next line", "न्यू लाइन", "नई लाइन", "अगली लाइन"}, "\n"},
	{[]string{"new paragraph", "नया पैराग्राफ", "न्यू पैराग्राफ"}, "\n\n"},
	{[]string{"scratch that", "delete that", "स्क्रैच दैट", "पिछला वाक्य हटाओ"}, ""},
}

var pattern *regexp.Regexp

func init() {
	var parts []string
	for _, c := range commands {
		for _, p := range c.phrases {
			parts = append(parts, regexp.QuoteMeta(p))
		}
	}
	// Longest first so "new paragraph" wins over "new".
	sortByLength(parts)
	pattern = regexp.MustCompile(`(?i)(?:^|\s|[,.।])(` + strings.Join(parts, "|") + `)(?:[,.।!?]*)(?:\s|$)`)
}

func sortByLength(v []string) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && len(v[j]) > len(v[j-1]); j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

func symbolFor(phrase string) (string, bool) {
	for _, c := range commands {
		for _, p := range c.phrases {
			if strings.EqualFold(p, phrase) {
				return c.symbol, true
			}
		}
	}
	return "", false
}

// Format applies spoken commands to a transcript. Previous is the note text
// so far, so "scratch that" can remove its last sentence.
func Format(previous, transcript string) string {
	text := previous
	rest := transcript
	for {
		loc := pattern.FindStringSubmatchIndex(rest)
		if loc == nil {
			text = appendWords(text, rest)
			break
		}
		text = appendWords(text, rest[:loc[2]])
		symbol, _ := symbolFor(rest[loc[2]:loc[3]])
		if symbol == "" {
			text = dropLastSentence(text)
		} else {
			text = strings.TrimRight(text, " ") + symbol
		}
		rest = rest[loc[1]:]
	}
	return strings.TrimSpace(text)
}

func appendWords(text, words string) string {
	words = strings.TrimSpace(words)
	if words == "" {
		return text
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += " "
	}
	return text + words
}

func dropLastSentence(text string) string {
	text = strings.TrimRight(text, " .,?")
	if i := strings.LastIndexAny(text, ".?\n।"); i >= 0 {
		return text[:i+1]
	}
	return ""
}
