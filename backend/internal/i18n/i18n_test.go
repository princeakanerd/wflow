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
	want := []string{"as-IN", "bn-IN", "en-IN", "gu-IN", "hi-IN", "kn-IN", "ml-IN", "mr-IN", "ne-IN", "or-IN", "pa-IN", "sd-IN", "ta-IN", "te-IN", "ur-IN"}
	if got := Locales(); !reflect.DeepEqual(got, want) {
		t.Fatalf("locales %v", got)
	}
	for _, l := range Locales() {
		c := Get(l)
		for name, pair := range map[string][2]map[string]string{
			"labels": {en.Labels, c.Labels}, "stages": {en.Stages, c.Stages}, "stageShort": {en.StageShort, c.StageShort},
			"fields": {en.Fields, c.Fields}, "alerts": {en.Alerts, c.Alerts}, "messages": {en.Messages, c.Messages},
			"values": {en.Values, c.Values}, "counselling": {en.Counselling, c.Counselling}, "phrases": {en.Phrases, c.Phrases},
			"followup": {en.FollowUp, c.FollowUp},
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
		for k, tmpl := range en.FollowUp {
			if got, want := verbs(c.FollowUp[k]), verbs(tmpl); !reflect.DeepEqual(got, want) {
				t.Errorf("%s followup %s: verbs %v, English has %v", l, k, got, want)
			}
		}
		// A pending-review entry must name a key that exists.
		for _, ref := range c.PendingReview {
			section, key, _ := strings.Cut(ref, ".")
			m := map[string]map[string]string{"alerts": c.Alerts, "messages": c.Messages, "followup": c.FollowUp}[section]
			if _, ok := m[key]; !ok {
				t.Errorf("%s pendingReview names unknown key %q", l, ref)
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
	if !Get("ur-IN").RTL || !Get("sd-IN").RTL || Get("hi-IN").RTL || Get("ne-IN").RTL {
		t.Fatal("Urdu and Sindhi are right-to-left; Hindi and Nepali are not")
	}
	if Get("xx-YY") != en {
		t.Fatal("unknown locales fall back to English")
	}
	if Get("te-IN").Digit(4) != "నాలుగు" || Get("as-IN").Digit(4) != "চাৰি" || Get("ne-IN").Digit(3) != "तिन" || Get("sd-IN").Digit(2) != "ٻه" {
		t.Fatalf("digits: %q %q %q %q", Get("te-IN").Digit(4), Get("as-IN").Digit(4), Get("ne-IN").Digit(3), Get("sd-IN").Digit(2))
	}
}

func TestListSeparator(t *testing.T) {
	if Get("ur-IN").ListSep() != "، " || Get("sd-IN").ListSep() != "، " || Get("hi-IN").ListSep() != ", " {
		t.Fatalf("list separators: %q %q %q", Get("ur-IN").ListSep(), Get("sd-IN").ListSep(), Get("hi-IN").ListSep())
	}
}
