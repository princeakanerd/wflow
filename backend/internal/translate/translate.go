// Package translate turns free text between Indian languages with an
// IndicTrans2 server (tools/indic-mt) [BFR-DIC-04]. Translation is only ever
// used for free-text notes shown to another reader. It never feeds a
// clinical value: numbers in a translation are checked against the
// original, and every translation is labelled machine-made.
package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
)

// Translator translates text from one locale to another.
type Translator interface {
	Translate(ctx context.Context, text, from, to string) (string, error)
	Name() string
}

// Result is a labelled translation.
type Result struct {
	Text   string `json:"text"`
	From   string `json:"from"`
	To     string `json:"to"`
	Engine string `json:"engine"`
	// MachineTranslated is always true: a person has not checked it.
	MachineTranslated bool `json:"machineTranslated"`
	// NumbersPreserved is false when the digits in the translation differ
	// from the original's, so a reader is warned not to trust its numbers.
	NumbersPreserved bool `json:"numbersPreserved"`
}

var digits = regexp.MustCompile(`\d+(?:\.\d+)?`)

// numbers returns the original's digit groups, sorted.
func numbers(s string) []string {
	out := digits.FindAllString(s, -1)
	slices.Sort(out)
	return out
}

// Do translates and labels the result.
func Do(ctx context.Context, t Translator, text, from, to string) (Result, error) {
	if t == nil {
		return Result{}, fault.New(503, "TRANSLATION_UNCONFIGURED", "Translation is not configured.")
	}
	if from == to {
		return Result{Text: text, From: from, To: to, Engine: "identity", NumbersPreserved: true}, nil
	}
	out, err := t.Translate(ctx, text, from, to)
	if err != nil {
		return Result{}, err
	}
	return Result{Text: out, From: from, To: to, Engine: t.Name(), MachineTranslated: true,
		NumbersPreserved: slices.Equal(numbers(text), numbers(out))}, nil
}

// HTTP is a client for tools/indic-mt: POST {base}/translate.
type HTTP struct {
	base string
	http *http.Client
}

func NewHTTP(base string, timeout time.Duration) *HTTP {
	return &HTTP{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: timeout}}
}

func (h *HTTP) Name() string { return "indictrans2" }

func (h *HTTP) Translate(ctx context.Context, text, from, to string) (string, error) {
	if strings.TrimSpace(text) == "" || len([]rune(text)) > 4000 {
		return "", fault.Invalid("INVALID_TEXT", "Text to translate is empty or too long.")
	}
	body, _ := json.Marshal(map[string]string{"text": text, "source": from, "target": to})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base+"/translate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := h.http.Do(req)
	if err != nil {
		return "", fault.New(503, "TRANSLATION_UNAVAILABLE", "The translation engine is unreachable.")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusOK {
		return "", fault.New(502, "TRANSLATION_FAILED", "The translation engine refused the request.")
	}
	var out struct {
		Translation string `json:"translation"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Translation == "" {
		return "", errors.Join(fault.New(502, "TRANSLATION_FAILED", "The translation engine returned no text."), err)
	}
	return out.Translation, nil
}
