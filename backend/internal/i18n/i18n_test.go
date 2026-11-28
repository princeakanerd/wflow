package i18n

import (
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

var verb = regexp.MustCompile(`%(\[\d+\])?[a-z]`)

// verbs returns a template's fmt verbs by argument position, so a language
// may reorder arguments with %[n]s but never drop or retype one.
func verbs(t string) []string {
	var out []string
	next := 1
	for _, m := range verb.FindAllStringSubmatch(t, -1) {
		pos := next
		if m[1] != "" {
			pos = int(m[1][1] - '0')
		}
		out = append(out, string(rune('0'+pos))+m[0][len(m[0])-1:])
		next = pos + 1
	}
	sort.Strings(out)
	return out
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestEveryCatalogueIsComplete(t *testing.T) {
	en := English()
	want := []string{"as-IN", "bn-IN", "en-IN", "gu-IN", "hi-IN", "kn-IN", "ml-IN", "mr-IN", "or-IN", "pa-IN", "ta-IN", "te-IN", "ur-IN"}
	if got := Locales(); !reflect.DeepEqual(got, want) {
		t.Fatalf("locales %v", got)
	}
	for _, l := range Locales() {
		c := Get(l)
		for name, pair := range map[string][2]map[string]string{
			"labels": {en.Labels, c.Labels}, "stages": {en.Stages, c.Stages}, "stageShort": {en.StageShort, c.StageShort},
			"fields": {en.Fields, c.Fields}, "alerts": {en.Alerts, c.Alerts}, "messages": {en.Messages, c.Messages},
			"values": {en.Values, c.Values}, "counselling": {en.Counselling, c.Counselling}, "phrases": {en.Phrases, c.Phrases},
		} {
			if !reflect.DeepEqual(keys(pair[0]), keys(pair[1])) {
				t.Errorf("%s %s keys differ from English", l, name)
			}
		}
		for k, tmpl := range en.Messages {
			if got, want := verbs(c.Messages[k]), verbs(tmpl); !reflect.DeepEqual(got, want) {
				t.Errorf("%s %s: verbs %v, English has %v", l, k, got, want)
			}
		}
		if len(c.Digits) != 10 || c.Sentence == "" || c.End == "" || c.Native == "" {
			t.Errorf("%s: digits %d, sentence %q, end %q", l, len(c.Digits), c.Sentence, c.End)
		}
		for _, v := range c.Messages {
			if strings.Contains(v, "%!") {
				t.Errorf("%s: malformed template %q", l, v)
			}
		}
	}
	if !Get("ur-IN").RTL || Get("hi-IN").RTL {
		t.Fatal("Urdu is right-to-left; Hindi is not")
	}
	if Get("xx-YY") != en {
		t.Fatal("unknown locales fall back to English")
	}
	if Get("te-IN").Digit(4) != "నాలుగు" || Get("as-IN").Digit(4) != "চাৰি" {
		t.Fatalf("digits: %q %q", Get("te-IN").Digit(4), Get("as-IN").Digit(4))
	}
}
