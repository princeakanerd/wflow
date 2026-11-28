package httpapi_test

import (
	"strings"
	"testing"

	"pehli-saans/backend/internal/ward"
)

func TestTalkingWithMothersInTheirLanguage(t *testing.T) {
	var said, saidLocale string
	var rate float64
	a := newTestAPI(t, speaker{&said, &rate, &saidLocale}, nil)
	enc := parsed[struct {
		Encounters []struct {
			ID       string `json:"id"`
			Revision int    `json:"revision"`
		} `json:"encounters"`
	}](t, a.get(t, "/encounters?status=active")).Encounters[0]

	// The mother speaks Tamil.
	set := a.post(t, "/encounters/"+enc.ID+"/language", map[string]any{"language": "ta-IN"})
	set.require(t, 200)
	a.post(t, "/encounters/"+enc.ID+"/language", map[string]any{"language": "xx-YY"}).require(t, 422)

	// Counselling defaults to her language and is audited.
	c := a.post(t, "/encounters/"+enc.ID+"/counselling", map[string]any{"topic": "postpartum_danger"})
	c.require(t, 200)
	if b := c.object(t); b["language"] != "ta-IN" || !strings.Contains(b["text"].(string), "மருத்துவமனை") || b["reviewed"] != false {
		t.Fatalf("counselling: %s", c.body)
	}
	if !strings.Contains(string(a.get(t, "/audit?type=counselling_given").body), "postpartum_danger") {
		t.Fatal("counselling not audited")
	}
	list := parsed[[]map[string]string](t, a.get(t, "/counselling?language=bn-IN"))
	if len(list) != 6 {
		t.Fatalf("topics: %d", len(list))
	}

	// The nurse says a phrase in Hindi; it is matched and spoken in Tamil.
	p := a.post(t, "/voice/interpret", map[string]any{"sessionId": "ph", "transcript": "zor lagao"})
	body := p.object(t)
	texts, _ := body["texts"].(map[string]any)
	if body["intent"] != "phrase" || body["phrase"] != "push_now" || !strings.Contains(texts["ta-IN"].(string), "முக்குங்கள்") {
		t.Fatalf("phrase: %s", p.body)
	}
	a.post(t, "/voice/speak", map[string]any{"phrase": "push_now", "language": "ta-IN"}).require(t, 200)
	if saidLocale != "ta-IN" || !strings.Contains(said, "முக்குங்கள்") {
		t.Fatalf("spoke %q in %s", said, saidLocale)
	}
	book := parsed[[]map[string]string](t, a.get(t, "/phrasebook?from=hi-IN&to=te-IN"))
	if len(book) != 10 || book[0]["nurse"] == "" || book[0]["mother"] == "" {
		t.Fatalf("phrasebook: %v", book)
	}

	// Her reply, in Tamil, is classified without writing anything.
	for text, want := range map[string]string{"ஆமாம்": "yes", "இல்லை": "no", "ரொம்ப வலிக்குது": "unclear"} {
		r := a.post(t, "/answers", map[string]any{"text": text, "language": "ta-IN"})
		if got := r.object(t)["answer"]; got != want {
			t.Errorf("%q: %v, want %s", text, got, want)
		}
	}

	// The referral summary carries the chart and a Tamil explanation.
	ref := parsed[ward.Referral](t, a.get(t, "/encounters/"+enc.ID+"/referral"))
	if ref.FamilyLocale != "ta-IN" || ref.Family["ta-IN"] == "" || ref.Family["en-IN"] == "" || len(ref.Summary) == 0 || len(ref.Latest) == 0 {
		t.Fatalf("referral: %+v", ref)
	}
}
