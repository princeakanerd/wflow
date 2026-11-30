package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The ward's voice assistant [BFR-LNG-25]. The nurse asks anything aloud
// ("status of bed 3", "who needs attention?", "Meena's last BP?", "any
// mother at home with a danger sign?") and hears a short answer in her
// language, taken only from the chart brief. Every number in the answer
// must appear in the brief; an answer that fails is not spoken and the
// fixed chart summaries answer instead.

// Question is one spoken question about the ward.
type Question struct {
	Said         string
	Language     string // the reply language, e.g. hi-IN
	LanguageName string // e.g. Hindi
	Chart        string // ward.ChartBrief
}

// Spoken is the answer to say aloud, and its English for the log.
type SpokenAnswer struct {
	Answer  string `json:"answer"`
	English string `json:"english"`
	Bed     int    `json:"bed"` // the bed it is about, or 0
}

const askSystem = `You are the voice assistant of a labour ward in India. A nurse asks a question aloud; your answer is spoken back to her.
Answer ONLY from the CHART below. Return JSON only: {"answer": "...", "english": "...", "bed": 0}
- answer: 1 to 3 short spoken sentences in the reply language and its usual script (named in the message). Write numbers as digits exactly as in the CHART, and times as in the CHART (for example 10:40). Say the patient's name and bed. No lists, no markdown, no symbols.
- Answer exactly what she asked, nothing else. For "how is bed N" or "status of <name>", lead with an open review alert or anything overdue, then the latest readings with how long ago.
- If the CHART does not have what she asked (for example blood sugar, which the ward does not chart), say only that it is not on the chart; do not offer other readings instead. Never guess a reading, never diagnose, never advise treatment beyond what the CHART's alerts say (for example "review requested").
- Write names exactly as the CHART writes them.
- english: the same answer in English. bed: the bed number the question is about, or 0.

CHART:
`

// Ask answers one question from the chart brief.
func (c *Client) Ask(ctx context.Context, q Question) (SpokenAnswer, error) {
	if c.URL == "" {
		return SpokenAnswer{}, errors.New("assistant: not configured")
	}
	user := fmt.Sprintf("Reply language: %s (%s)\nThe nurse asks: %s", q.LanguageName, q.Language, q.Said)
	str := map[string]any{"type": "string"}
	body, _ := json.Marshal(c.tune(map[string]any{
		"model": c.Model, "temperature": 0, "max_tokens": 350,
		"messages": []map[string]string{{"role": "system", "content": askSystem + q.Chart}, {"role": "user", "content": user}},
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "answer", "strict": true,
			"schema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"answer", "english", "bed"},
				"properties": map[string]any{"answer": str, "english": str, "bed": map[string]any{"type": "integer"}}}}},
	}))
	content, err := c.complete(ctx, body)
	if err != nil {
		return SpokenAnswer{}, err
	}
	var a SpokenAnswer
	if err := json.Unmarshal([]byte(content), &a); err != nil {
		return SpokenAnswer{}, errors.New("assistant: reply was not the expected JSON")
	}
	a.Answer = strings.TrimSpace(a.Answer)
	switch {
	case a.Answer == "" || len([]rune(a.Answer)) > 600:
		return SpokenAnswer{}, errors.New("assistant: no usable answer")
	case !InScript(a.Answer, q.Language):
		return SpokenAnswer{}, errors.New("assistant: answer not in the reply language")
	case !NumbersFrom(a.Answer, q.Chart+" "+q.Said):
		return SpokenAnswer{}, errors.New("assistant: answer has a number the chart does not")
	}
	return a, nil
}

var digitRun = regexp.MustCompile(`\d+(?:[.:/]\d+)*`)

// NumbersFrom reports whether every number written in answer (in Western
// digits) appears in source: the assistant may repeat the chart's numbers
// but never make one up. Times and blood pressures count as one token, so
// "10:40" must be in the chart as 10:40.
func NumbersFrom(answer, source string) bool {
	have := digitRun.FindAllString(westernDigits(source), -1)
	for _, n := range digitRun.FindAllString(westernDigits(answer), -1) {
		if !slices.Contains(have, n) {
			// A part of a token ("140" of "140/90") is fine too.
			found := false
			for _, h := range have {
				if slices.Contains(strings.FieldsFunc(h, func(r rune) bool { return r == '/' || r == ':' }), n) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

// digitZeros are the zero digits of the scripts the ward speaks.
var digitZeros = []rune{0x0966, 0x09E6, 0x0A66, 0x0AE6, 0x0B66, 0x0BE6, 0x0C66, 0x0CE6, 0x0D66, 0x0660, 0x06F0}

// westernDigits writes Indian-script digits as 0-9, so a number cannot
// escape the check by being written in another script.
func westernDigits(s string) string {
	return strings.Map(func(r rune) rune {
		for _, z := range digitZeros {
			if r >= z && r <= z+9 {
				return '0' + (r - z)
			}
		}
		return r
	}, s)
}
