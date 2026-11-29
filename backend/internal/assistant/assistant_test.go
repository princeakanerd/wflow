package assistant

import "testing"

func TestRepliesMustBeInHerScript(t *testing.T) {
	for _, c := range []struct {
		text, locale string
		ok           bool
	}{
		{"कृपया अस्पताल आएँ, 108 पर कॉल करें।", "hi-IN", true},
		{"कृपया अस्पताल आएँ।", "en-IN", false},
		{"Please come to the hospital or call 108.", "en-IN", true},
		{"உடனே மருத்துவமனைக்கு வாங்க. 108", "ta-IN", true},
		{"Please come", "ta-IN", false},
	} {
		if InScript(c.text, c.locale) != c.ok {
			t.Errorf("%q in %s: want %v", c.text, c.locale, c.ok)
		}
	}
}
