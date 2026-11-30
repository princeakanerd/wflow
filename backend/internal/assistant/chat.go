package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The WhatsApp assistant [BFR-FUP-13]. A mother may write to the hospital
// at any time, not only when a check-in asks her something: "can I bathe
// the baby?", "my stitches hurt", "Tamil please". The model answers from
// the postnatal guide in her language and script, says when what she
// describes is a danger sign (the service then tells her to come in and
// alerts her ASHA, as a "yes" in a check-in does), and notices when she
// asks for another language. It only advises: the rules in the service
// decide what is done, and a reply that is not in her script is not sent.

// ChatTurn is one message from a mother outside a check-in.
type ChatTurn struct {
	Language     string   // her language, e.g. hi-IN
	LanguageName string   // e.g. Hindi
	Name         string   // her name
	Message      string   // what she wrote (or said, transcribed)
	Recent       []string // the last few messages, oldest first, "Mother: ..." / "Hospital: ..."
	Emergency    string   // e.g. 108
	Languages    string   // the languages she may switch to, "hi-IN Hindi, ta-IN Tamil, ..."
}

// ChatReply is the model's answer.
type ChatReply struct {
	Reply string `json:"reply"` // to send her, in her language
	// Urgent: what she describes needs a clinician now.
	Urgent bool `json:"urgent"`
	// Signs are the danger-sign groups it matches: bleeding, mother,
	// feeding, baby.
	Signs []string `json:"signs"`
	// Language is the locale she asked to switch to, or "".
	Language string `json:"language"`
	// English is her message in English, and ReplyEnglish the reply, for
	// staff who do not read her language.
	English      string `json:"english"`
	ReplyEnglish string `json:"reply_english"`
}

// DangerGroups are the follow-up's danger-sign questions.
var DangerGroups = []string{"bleeding", "mother", "feeding", "baby"}

const chatSystem = `You are the WhatsApp helpline of a government hospital in India, writing to a mother at home after childbirth.
Answer ONLY from the GUIDE below. Return JSON only:
{"reply": "...", "urgent": false, "signs": [], "language": "", "english": "...", "reply_english": "..."}
- reply: 1 to 3 short, warm sentences in the reply language and its usual script (named in the message), speaking to her as "you" (in Hindi आप). Write every word in that script, including ASHA (आशा in Hindi). Answer only what she asked now, using the GUIDE. Do not start with a greeting and do not list what she can ask, unless she greeted you or asked what you can do. If the GUIDE does not cover it, say you have passed her question to the hospital team and her ASHA will help. Never diagnose or name an illness, never name a medicine or a dose, never say anything not in the GUIDE.
- urgent: true if anything she describes is a DANGER SIGN in the GUIDE, or she may harm herself or the baby. Then the reply tells her to come to the hospital now or call the emergency number, and that her ASHA has been told.
- signs: when urgent, which groups it is: "bleeding" (heavy bleeding), "mother" (any other danger sign in the mother), "feeding" (baby not feeding), "baby" (any other danger sign in the baby). Else [].
- language: if she asks to talk in another language, its code from the list given (for example "ta-IN"); else "". Then write the reply in that language, saying you will talk in it from now on.
- english: her message in English. reply_english: your reply in English.
- The earlier messages are context only. Answer only her new message; never repeat earlier advice, and say "come to the hospital" only if her new message describes a danger sign.

Examples (reply language Hindi):
She writes now: namaste
{"reply": "नमस्ते! आप अपने और बच्चे के स्वास्थ्य, दूध पिलाने, गर्माहट, टीकों या ख़तरे के लक्षणों के बारे में पूछ सकती हैं।", "urgent": false, "signs": [], "language": "", "english": "hello", "reply_english": "Hello! You can ask about your and your baby's health, feeding, warmth, vaccines or danger signs."}
She writes now: kya mere pati kaam par ja sakte hain?
{"reply": "आपका सवाल अस्पताल की टीम को भेज दिया गया है, आपकी आशा आपकी मदद करेगी।", "urgent": false, "signs": [], "language": "", "english": "can my husband go to work?", "reply_english": "Your question has been passed to the hospital team; your ASHA will help you."}
She writes now: baby doodh nahi pee raha
{"reply": "बच्चे का दूध न पीना ख़तरे का लक्षण है। अभी अस्पताल आएँ या 108 पर कॉल करें। आपकी आशा को बता दिया गया है।", "urgent": true, "signs": ["feeding"], "language": "", "english": "the baby is not drinking milk", "reply_english": "A baby not feeding is a danger sign. Come to the hospital now or call 108. Your ASHA has been told."}

GUIDE:
`

// Chat answers one message from a mother.
func (c *Client) Chat(ctx context.Context, t ChatTurn) (ChatReply, error) {
	if c.URL == "" {
		return ChatReply{}, errors.New("assistant: not configured")
	}
	recent := "none"
	if len(t.Recent) > 0 {
		recent = strings.Join(t.Recent, "\n")
	}
	user := fmt.Sprintf("Reply language: %s (%s)\nHer name: %s\nEmergency number: %s\nLanguages she may switch to: %s\nEarlier messages:\n%s\nShe writes now: %s",
		t.LanguageName, t.Language, t.Name, t.Emergency, t.Languages, recent, t.Message)
	str := map[string]any{"type": "string"}
	body, _ := json.Marshal(c.tune(map[string]any{
		"model": c.Model, "temperature": 0.2, "max_tokens": 500,
		"messages": []map[string]string{{"role": "system", "content": chatSystem + PostnatalGuide}, {"role": "user", "content": user}},
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "chat", "strict": true,
			"schema": map[string]any{"type": "object", "additionalProperties": false,
				"required": []string{"reply", "urgent", "signs", "language", "english", "reply_english"},
				"properties": map[string]any{
					"reply": str, "urgent": map[string]any{"type": "boolean"},
					"signs":    map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": DangerGroups}},
					"language": str, "english": str, "reply_english": str}}}},
	}))
	content, err := c.complete(ctx, body)
	if err != nil {
		return ChatReply{}, err
	}
	var r ChatReply
	if err := json.Unmarshal([]byte(content), &r); err != nil {
		return ChatReply{}, errors.New("assistant: reply was not the expected JSON")
	}
	r.Reply = strings.TrimSpace(r.Reply)
	r.Signs = slices.DeleteFunc(r.Signs, func(s string) bool { return !slices.Contains(DangerGroups, s) })
	if r.Urgent && len(r.Signs) == 0 {
		r.Signs = []string{"mother"} // urgent but unnamed: her own danger sign
	}
	if !r.Urgent {
		r.Signs = nil
	}
	if len([]rune(r.Reply)) > 700 {
		r.Reply = ""
	}
	return r, nil
}

// complete posts one chat completion and returns the message content.
func (c *Client) complete(ctx context.Context, body []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("assistant: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if res.StatusCode/100 != 2 {
		return "", fmt.Errorf("assistant: HTTP %d", res.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return "", errors.New("assistant: unreadable reply")
	}
	content := strings.TrimSpace(out.Choices[0].Message.Content)
	content = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(content, "```json"), "```"), "```")
	return strings.TrimSpace(content), nil
}
