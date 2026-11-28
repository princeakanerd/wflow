package lang

import (
	"strings"
	"sync"
)

var (
	spellMu   sync.Mutex
	spellSets = map[string]ruleSets{}
)

// Spell writes n (0–999) in words from the locale's CLDR spell-out rules,
// for any vendored language whether or not it has a grammar front-end.
func Spell(locale string, n int) (string, bool) {
	code, _, _ := strings.Cut(locale, "-")
	spellMu.Lock()
	sets, ok := spellSets[code]
	if !ok {
		raw, err := cldrFiles.ReadFile("cldr/" + code + ".xml")
		if err == nil {
			sets, err = parseRBNF(string(raw))
		}
		if err != nil {
			sets = nil
		}
		spellSets[code] = sets
	}
	spellMu.Unlock()
	if sets == nil {
		return "", false
	}
	words, err := sets.format("%spellout-numbering", n)
	return clean(words), err == nil
}
