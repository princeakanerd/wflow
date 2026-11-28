package lang

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A minimal evaluator for ICU rule-based number formats (RBNF), covering
// what CLDR's Indian-language spell-out rules use for 0–999: literal rules,
// >> (remainder), << (quotient), =%set= (delegation), named substitutions
// like >%%set>, optional [text] and alternation [a|b].

type rule struct {
	base    int
	divisor int
	body    string
}

type ruleSets map[string][]rule

var (
	cdata      = regexp.MustCompile(`(?s)<!\[CDATA\[(.*?)\]\]>`)
	setHeading = regexp.MustCompile(`^(%%?[a-z-]+):$`)
)

func parseRBNF(xml string) (ruleSets, error) {
	sets := ruleSets{}
	for _, block := range cdata.FindAllStringSubmatch(xml, -1) {
		current := ""
		for _, line := range strings.Split(block[1], "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if m := setHeading.FindStringSubmatch(line); m != nil {
				current = m[1]
				continue
			}
			key, body, ok := strings.Cut(line, ": ")
			if !ok || current == "" {
				continue
			}
			base, err := strconv.Atoi(key)
			if err != nil {
				continue // -x, x.x, Inf: not needed for 0–999
			}
			divisor := 1
			for divisor*10 <= base {
				divisor *= 10
			}
			sets[current] = append(sets[current], rule{base, divisor, strings.TrimSuffix(body, ";")})
		}
	}
	if len(sets) == 0 {
		return nil, fmt.Errorf("no rule sets")
	}
	return sets, nil
}

func (s ruleSets) format(set string, n int) (string, error) {
	rules, ok := s[set]
	if !ok {
		return "", fmt.Errorf("unknown rule set %s", set)
	}
	var r *rule
	for i := range rules {
		if rules[i].base <= n {
			r = &rules[i]
		}
	}
	if r == nil {
		return "", fmt.Errorf("%s has no rule for %d", set, n)
	}
	return s.expand(set, r, n, r.body)
}

var substitution = regexp.MustCompile(`>(%%?[a-z-]+)?>|<(%%?[a-z-]+)?<|=(%%?[a-z-]+)=`)

func (s ruleSets) expand(set string, r *rule, n int, body string) (string, error) {
	quotient, remainder := n/r.divisor, n%r.divisor
	// Optional and alternative sections depend on whether a remainder exists.
	var b strings.Builder
	for {
		open := strings.IndexByte(body, '[')
		if open < 0 {
			b.WriteString(body)
			break
		}
		end := strings.IndexByte(body[open:], ']')
		if end < 0 {
			return "", fmt.Errorf("unbalanced [ in %q", r.body)
		}
		b.WriteString(body[:open])
		inner := body[open+1 : open+end]
		present, absent, _ := strings.Cut(inner, "|")
		if remainder != 0 {
			b.WriteString(present)
		} else {
			b.WriteString(absent)
		}
		body = body[open+end+1:]
	}
	var err error
	out := substitution.ReplaceAllStringFunc(b.String(), func(m string) string {
		parts := substitution.FindStringSubmatch(m)
		var text string
		var e error
		switch {
		case strings.HasPrefix(m, ">"):
			text, e = s.format(or(parts[1], set), remainder)
		case strings.HasPrefix(m, "<"):
			text, e = s.format(or(parts[2], set), quotient)
		default:
			text, e = s.format(parts[3], n)
		}
		if e != nil && err == nil {
			err = e
		}
		return text
	})
	return out, err
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
