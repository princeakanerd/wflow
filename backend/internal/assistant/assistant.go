// Package assistant is the follow-up conversation's language model
// [BFR-FUP-10]. It reads a mother's free-text reply in her language and
// says whether it answers the danger-sign question yes or no, and, when she
// asked something, writes a short reply from the hospital's own counselling
// text. It talks to any OpenAI-compatible chat endpoint: a local llama.cpp
// server (offline, free) or a hosted model.
//
// It advises; the rules decide. The service applies its answer only where
// the fixed rules could not (a sentence, not a bare yes or no), and it can
// only ever turn a reply into a danger sign, never clear one (care.go).
package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
)

type Client struct {
	URL   string // e.g. http://127.0.0.1:8081/v1/chat/completions
	Key   string
	Model string
	HTTP  *http.Client
	// Reasoning, when set (low, medium or high), is sent as reasoning_effort
	// for hosted reasoning models such as gpt-oss on Groq, whose thinking
	// counts against max_tokens; the limit is raised to leave room for it.
	Reasoning string
}

// tune adds the options a hosted reasoning model needs to a request body.
func (c *Client) tune(body map[string]any) map[string]any {
	if c.Reasoning == "" {
		return body
	}
	body["reasoning_effort"] = c.Reasoning
	if n, ok := body["max_tokens"].(int); ok {
		body["max_tokens"] = n + 2048
	}
	return body
}

// Turn is one reply to understand.
type Turn struct {
	Language     string // the mother's language, e.g. hi-IN
	LanguageName string // e.g. Hindi
	Question     string // the danger-sign question she was asked, in her language
	Reply        string // what she wrote or said
	Counselling  string // the hospital's advice text she may be asking about
	Emergency    string // e.g. 108
}

// Understanding is the model's reading of a reply.
type Understanding struct {
	Answer string `json:"answer"` // yes, no or unclear
	// Urgent is true when anything she said needs a clinician soon, even
	// if it is not what was asked; the service treats it as a danger sign.
	Urgent bool `json:"urgent"`
	// Asked is true when she asked a question or raised a worry beyond
	// the yes or no.
	Asked bool `json:"asked"`
	// Reply is what to tell her, in her language; empty when nothing
	// beyond the next question is needed.
	Reply string `json:"reply"`
}

const system = `You help a hospital follow up mothers at home after childbirth, by WhatsApp or phone, in India.
The mother was asked one yes/no danger-sign question. Read her reply, in any Indian language or English.
Return JSON only: {"answer": "yes" | "no" | "unclear", "urgent": true | false, "asked": true | false, "reply": "..."}.
- "answer": "yes" if her reply means the danger sign is present, "no" if it clearly means it is absent, otherwise "unclear". If she describes any danger (heavy bleeding, fever, fits, severe headache, blurred vision, breathlessness, a baby not feeding, cold, breathing fast or having fits), the answer is "yes" whatever words she used.
- "urgent": true if anything she says needs a clinician soon (for example dizziness, fainting, severe pain, foul discharge, a baby who is limp or yellow), even if it is not what was asked.
- "asked": true only if she asked a question or raised a worry.
- "reply": if asked is true, one or two short, kind sentences in the mother's own language and its usual script (named on the first line of the message), answering only what she asked, only from the advice text given. Speak to her as "you" (आप), never as "I". Do not start with yes or no. Write only the sentences for her, with no label or prefix. Never diagnose, never name a medicine or dose. If unsure, or if anything sounds dangerous, tell her to come to the hospital or call the emergency number. Otherwise "".`

// Understand asks the model about one reply.
func (c *Client) Understand(ctx context.Context, t Turn) (Understanding, error) {
	if c.URL == "" {
		return Understanding{}, errors.New("assistant: not configured")
	}
	user := fmt.Sprintf("Her language: %s (%s)\nQuestion asked: %s\nHer reply: %s\nEmergency number: %s\nAdvice text you may use: %s",
		t.LanguageName, t.Language, t.Question, t.Reply, t.Emergency, t.Counselling)
	body, _ := json.Marshal(c.tune(map[string]any{
		"model":       c.Model,
		"temperature": 0,
		"max_tokens":  300,
		"messages":    []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}},
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "reading", "strict": true,
			"schema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"answer", "urgent", "asked", "reply"},
				"properties": map[string]any{
					"answer": map[string]any{"type": "string", "enum": []string{"yes", "no", "unclear"}},
					"urgent": map[string]any{"type": "boolean"},
					"asked":  map[string]any{"type": "boolean"},
					"reply":  map[string]any{"type": "string"}}}}},
	}))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return Understanding{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return Understanding{}, fmt.Errorf("assistant: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if res.StatusCode/100 != 2 {
		return Understanding{}, fmt.Errorf("assistant: HTTP %d", res.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return Understanding{}, errors.New("assistant: unreadable reply")
	}
	content := strings.TrimSpace(out.Choices[0].Message.Content)
	content = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(content, "```json"), "```"), "```")
	var u Understanding
	if err := json.Unmarshal([]byte(strings.TrimSpace(content)), &u); err != nil {
		return Understanding{}, errors.New("assistant: reply was not the expected JSON")
	}
	switch u.Answer {
	case "yes", "no", "unclear":
	default:
		u.Answer = "unclear"
	}
	u.Reply = strings.TrimSpace(u.Reply)
	if !u.Asked || len([]rune(u.Reply)) > 600 || !InScript(u.Reply, t.Language) {
		// Nothing to say, too long, or in the wrong language: the question
		// is simply asked again.
		u.Reply = ""
	}
	return u, nil
}

// scripts are the Unicode scripts each language is written in.
var scripts = map[string][]*unicode.RangeTable{
	"en-IN": {unicode.Latin}, "hi-IN": {unicode.Devanagari}, "mr-IN": {unicode.Devanagari}, "ne-IN": {unicode.Devanagari},
	"bn-IN": {unicode.Bengali}, "as-IN": {unicode.Bengali}, "gu-IN": {unicode.Gujarati}, "pa-IN": {unicode.Gurmukhi},
	"ta-IN": {unicode.Tamil}, "te-IN": {unicode.Telugu}, "kn-IN": {unicode.Kannada}, "ml-IN": {unicode.Malayalam},
	"or-IN": {unicode.Oriya}, "ur-IN": {unicode.Arabic}, "sd-IN": {unicode.Arabic},
}

// InScript reports whether most letters of text are in the language's script.
func InScript(text, locale string) bool {
	want, ok := scripts[locale]
	if !ok {
		return true
	}
	in, letters := 0, 0
	for _, r := range text {
		if !unicode.IsLetter(r) {
			continue
		}
		letters++
		if unicode.In(r, want...) {
			in++
		}
	}
	return letters > 0 && in*10 >= letters*7
}
