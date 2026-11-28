package abdm

import "testing"

func TestNormalizeNumber(t *testing.T) {
	for in, want := range map[string]string{
		"12-3456-7890-1234":   "12-3456-7890-1234",
		"12345678901234":      "12-3456-7890-1234",
		" 12 3456 7890 1234 ": "12-3456-7890-1234",
	} {
		if got, err := NormalizeNumber(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "1234567890123", "123456789012345", "12-3456-7890-123a", "١٢٣٤٥٦٧٨٩٠١٢٣٤"} {
		if _, err := NormalizeNumber(in); err != ErrNumber {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestNormalizeAddress(t *testing.T) {
	for in, want := range map[string]string{
		"Sunita.Devi@abdm":        "sunita.devi@abdm",
		"sunita_1995@sbx":         "sunita_1995@sbx",
		"meena.k_2001@abdm":       "meena.k_2001@abdm",
		"abcdefgh@abdm":           "abcdefgh@abdm",
		"abcdefghijklmnopqr@abdm": "abcdefghijklmnopqr@abdm",
	} {
		if got, err := NormalizeAddress(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{
		"short@abdm", "abcdefghijklmnopqrs@abdm", "sunita.devi@gmail.com", "sunitadevi", ".sunitadevi@abdm",
		"sunitadevi.@abdm", "sun.ita.devi@abdm", "sun_ita_devi@abdm", "sunita devi@abdm", "सुनीतादेवीजी@abdm",
	} {
		if _, err := NormalizeAddress(in); err != ErrAddress {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestMaskNumberKeepsOnlyLastFour(t *testing.T) {
	if got := MaskNumber("12-3456-7890-1234"); got != "••-••••-••••-1234" {
		t.Fatal(got)
	}
}
