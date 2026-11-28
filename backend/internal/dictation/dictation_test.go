package dictation

import "testing"

func TestFormat(t *testing.T) {
	for _, c := range []struct{ previous, in, want string }{
		{"", "mother is comfortable full stop baby moving well", "mother is comfortable. baby moving well"},
		{"", "दर्द कम है फुल स्टॉप पानी पिया कॉमा खाना नहीं खाया", "दर्द कम है. पानी पिया, खाना नहीं खाया"},
		{"", "first line new line second line", "first line\nsecond line"},
		{"Pain settled. Plan reviewed.", "scratch that", "Pain settled."},
		{"", "all good question mark", "all good?"},
		{"", "the period of labour was long", "the period of labour was long"}, // a clinical word, not a command
		{"", "Bed 3 FHR 140", "Bed 3 FHR 140"},
	} {
		if got := Format(c.previous, c.in); got != c.want {
			t.Errorf("Format(%q, %q) = %q, want %q", c.previous, c.in, got, c.want)
		}
	}
}
