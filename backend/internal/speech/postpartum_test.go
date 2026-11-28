package speech

import (
	"testing"
	"time"

	"pehli-saans/backend/internal/ward"
)

func TestPostpartumGrammar(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	for text, want := range map[string]map[string]any{
		"Bed 2 blood loss 350 ml":            {"blood_loss": 350.0},
		"बेड 2, खून 600 एमएल":                {"blood_loss": 600.0},
		"Bed 2 uterus firm":                  {"uterine_tone": "firm"},
		"बेड 2, बच्चेदानी नरम":               {"uterine_tone": "soft"},
		"Bed 2 APGAR 8 and 9":                {"apgar1": 8.0, "apgar5": 9.0},
		"Bed 2 birth weight 2.8 kg":          {"birth_weight": 2800.0},
		"Bed 2 weight 3100 grams":            {"birth_weight": 3100.0},
		"बेड 2, स्तनपान शुरू":                {"breastfeeding": "started"},
		"Bed 2 skin to skin started":         {"skin_to_skin": "started"},
		"Bed 2 oxytocin 10 units given":      {"oxytocin": 10.0},
		"Bed 2 blood loss 300 and pulse 104": {"blood_loss": 300.0, "pulse": 104.0},
	} {
		c := Interpret(text, now)
		if c.Intent != "record" || len(c.Entries) != 1 || c.Entries[0].Bed != 2 {
			t.Errorf("%q: %s %s %+v", text, c.Intent, c.Code, c.Entries)
			continue
		}
		got := map[string]any{}
		for _, o := range c.Entries[0].Observations {
			got[o.Field] = o.Value
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%q: %s = %v, want %v (got %v)", text, k, got[k], v, got)
			}
		}
	}
	// A dose is never assumed.
	if c := Interpret("Bed 2 oxytocin given", now); c.Intent == "record" {
		t.Fatalf("oxytocin without a dose must not be recorded: %+v", c)
	}
}

func TestPostpartumInOtherLanguages(t *testing.T) {
	now := ward.DemoState().Now(time.Now())
	for locale, text := range map[string]string{
		"te-IN": "బెడ్ రెండు, గర్భాశయం మెత్తగా", "ta-IN": "பெட் இரண்டு, கருப்பை மென்மையாக", "bn-IN": "বেড ২, জরায়ু নরম",
		"pa-IN": "ਬੈੱਡ ਦੋ, ਬੱਚੇਦਾਨੀ ਨਰਮ", "ur-IN": "بیڈ دو، بچہ دانی نرم", "gu-IN": "બેડ બે, ગર્ભાશય નરમ",
	} {
		c := InterpretLocale(text, locale, now, Options{})
		if c.Intent != "record" || c.Entries[0].Observations[0].Field != "uterine_tone" || c.Entries[0].Observations[0].Value != "soft" {
			t.Errorf("%s %q: %s %+v", locale, text, c.Intent, c.Entries)
		}
	}
}
