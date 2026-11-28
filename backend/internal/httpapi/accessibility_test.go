package httpapi_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// speaker records what it was asked to say and at what rate.
type speaker struct {
	text   *string
	rate   *float64
	locale *string
}

func (speaker) Status() speech.Status { return speech.Status{Available: true, Provider: "speaker"} }
func (speaker) Transcribe(context.Context, []byte, string, string) (speech.Transcription, error) {
	return speech.Transcription{}, nil
}
func (s speaker) Synthesize(ctx context.Context, text, locale string) ([]byte, error) {
	*s.text, *s.rate, *s.locale = text, speech.RateFrom(ctx), locale
	return speech.EncodeWAV(make([]int16, 160), 16000), nil
}

func TestNarrationEarconsAndVoiceNavigation(t *testing.T) {
	var said, saidLocale string
	var rate float64
	a := newTestAPI(t, speaker{&said, &rate, &saidLocale}, nil)
	start := a.post(t, "/narration", map[string]any{"view": "ward", "language": "te-IN"})
	start.require(t, 201)
	v := start.object(t)
	id, total := v["sessionId"].(string), int(v["total"].(float64))
	chunk := v["chunk"].(map[string]any)
	if total < 3 || chunk["kind"] != "overview" || !strings.Contains(chunk["text"].(string), "బెడ్లు") {
		t.Fatalf("telugu ward narration: %s", start.body)
	}
	next := a.post(t, "/narration/"+id+"/next", map[string]any{}).object(t)
	if int(next["cursor"].(float64)) != 1 || next["chunk"].(map[string]any)["kind"] != "bed" {
		t.Fatalf("next: %v", next)
	}
	last := a.post(t, "/narration/"+id+"/last", map[string]any{}).object(t)
	if last["atEnd"] != true || a.post(t, "/narration/"+id+"/next", map[string]any{}).object(t)["atEnd"] != true {
		t.Fatal("next past the end stays at the end")
	}
	a.post(t, "/narration/"+id+"/sideways", map[string]any{}).require(t, 422)
	// Another clinician cannot read or move someone else's narration.
	other := a.send(t, "POST", "/narration/"+id+"/repeat", []byte(`{}`),
		map[string]string{"Authorization": "Bearer reviewer-test", "Idempotency-Key": "x1"})
	other.require(t, 404)
	// Speaking a chunk speaks the server's own text, in the session's language, at the asked rate.
	speak := a.post(t, "/voice/speak", map[string]any{"narrationId": id, "chunk": 0, "language": "te-IN", "rate": 0.8})
	speak.require(t, 200)
	if said != chunk["text"] || saidLocale != "te-IN" || rate != 0.8 {
		t.Fatalf("spoke %q in %s at %v", said, saidLocale, rate)
	}
	a.post(t, "/voice/speak", map[string]any{"narrationId": id, "language": "te-IN", "rate": 3.0}).require(t, 422)

	for _, name := range []string{"confirmed", "cancelled", "alert", "error", "listening"} {
		r := a.get(t, "/earcons/"+name)
		if r.status != 200 || string(r.body[:4]) != "RIFF" {
			t.Fatalf("earcon %s: %d", name, r.status)
		}
	}
	a.get(t, "/earcons/fanfare").require(t, 404)

	nav := a.post(t, "/voice/interpret", map[string]any{"sessionId": "nav", "transcript": "अगला", "language": "hi-IN"})
	if b := nav.object(t); b["intent"] != "narrate" || b["code"] != "next" {
		t.Fatalf("hindi navigation: %s", nav.body)
	}
}

func TestNavigationWordsInEveryLanguage(t *testing.T) {
	for locale, word := range map[string]string{"te-IN": "తర్వాత", "ta-IN": "அடுத்தது", "bn-IN": "পরেরটা", "gu-IN": "આગળ",
		"kn-IN": "ಮುಂದಿನದು", "ml-IN": "അടുത്തത്", "pa-IN": "ਅਗਲਾ", "or-IN": "ପରବର୍ତ୍ତୀ", "ur-IN": "اگلا", "as-IN": "পিছৰটো", "mr-IN": "पुढे", "en-IN": "next"} {
		c := speech.InterpretLocale(word, locale, speechNow(), speech.Options{})
		if c.Intent != "narrate" || c.Code != "next" {
			t.Errorf("%s %q: %s %s", locale, word, c.Intent, c.Code)
		}
	}
	_ = fmt.Sprint()
}

func speechNow() ward.Instant { return ward.DemoState().Now(time.Now()) }
