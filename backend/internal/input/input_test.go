package input

import "testing"

func TestIndianMobile(t *testing.T) {
	for in, want := range map[string]string{
		"9876543210":      "+919876543210",
		"98765 43210":     "+919876543210",
		"+91 98765-43210": "+919876543210",
		"919876543210":    "+919876543210",
		"09876543210":     "+919876543210",
		" 6000000000 ":    "+916000000000",
	} {
		if got, ok := IndianMobile(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "5876543210", "987654321", "98765432101", "+1 650 555 1234", "98765+43210", "९८७६५४३२१०"} {
		if got, ok := IndianMobile(in); ok {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}
