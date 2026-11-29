package messaging

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"pehli-saans/backend/internal/ward"
)

// Voice calls for postpartum follow-up [BFR-FUP-09]. Many mothers have a
// basic phone and no WhatsApp, or cannot read; a call in her language
// reaches both. The questions are spoken and she presses 1 for yes or 2
// for no. A keypad answer is unambiguous in every language and on every
// phone, which speech recognition over a phone line is not.
//
// The provider is Twilio Programmable Voice: the outbox places a call
// (Calls API) whose answer webhook returns TwiML, and each key press comes
// back to a gather webhook that answers with the next question. Plivo's
// XML and Exotel's flows have the same shape and could implement the same
// pieces.

// DefaultTwilioAPI is the Twilio REST API base.
const DefaultTwilioAPI = "https://api.twilio.com"

// TwilioVoices are the Twilio text-to-speech voices for the languages
// Twilio can speak (Google voices, per Twilio's text-to-speech list).
// Other languages are spoken with the server's own speech engine and
// played from a short-lived URL.
var TwilioVoices = map[string]string{
	"bn-IN": "Google.bn-IN-Standard-A", "en-IN": "Google.en-IN-Standard-A", "gu-IN": "Google.gu-IN-Standard-A",
	"hi-IN": "Google.hi-IN-Standard-A", "kn-IN": "Google.kn-IN-Standard-A", "ml-IN": "Google.ml-IN-Standard-A",
	"mr-IN": "Google.mr-IN-Standard-A", "pa-IN": "Google.pa-IN-Standard-A", "ta-IN": "Google.ta-IN-Standard-C",
	"te-IN": "Google.te-IN-Standard-A",
}

// Twilio places follow-up calls.
type Twilio struct {
	API        string // DefaultTwilioAPI
	AccountSID string
	AuthToken  string
	From       string // the caller ID, an E.164 number on the account
	// PublicURL is the https base Twilio reaches this server on; webhook
	// signatures are computed over it, never over the Host header.
	PublicURL string
	Client    *http.Client
}

func (t *Twilio) Name() string { return "voice" }

// CallbackURL is the absolute URL of a voice webhook path.
func (t *Twilio) CallbackURL(path string, q url.Values) string {
	u := strings.TrimRight(t.PublicURL, "/") + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u
}

// Send places the call that speaks this message. Twilio fetches the call
// script from the answer webhook once she picks up.
func (t *Twilio) Send(ctx context.Context, m ward.Outbound) (string, error) {
	if m.To == "" {
		return "", errors.New("voice: empty recipient")
	}
	form := url.Values{
		"To": {m.To}, "From": {t.From}, "Method": {"POST"}, "Timeout": {"30"},
		"Url":                  {t.CallbackURL("/webhooks/voice/answer", url.Values{"f": {m.FollowUpID}, "m": {m.Message.ID}})},
		"StatusCallback":       {t.CallbackURL("/webhooks/voice/status", nil)},
		"StatusCallbackMethod": {"POST"},
	}
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	endpoint := strings.TrimRight(t.API, "/") + "/2010-04-01/Accounts/" + url.PathEscape(t.AccountSID) + "/Calls.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(t.AccountSID, t.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("voice: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	var out struct {
		SID  string `json:"sid"`
		Code int    `json:"code"`
	}
	_ = json.Unmarshal(raw, &out)
	if res.StatusCode/100 != 2 || out.SID == "" {
		// Twilio's error code, never the number or the text.
		return "", fmt.Errorf("voice: HTTP %d, error %d", res.StatusCode, out.Code)
	}
	return out.SID, nil
}

// VerifyTwilioSignature checks X-Twilio-Signature: the base64 HMAC-SHA1,
// keyed with the auth token, of the full webhook URL followed by every
// POST parameter name and value, sorted by name (repeated values sorted and
// de-duplicated).
func VerifyTwilioSignature(authToken, fullURL string, form url.Values, header string) bool {
	if authToken == "" || header == "" {
		return false
	}
	// Compared as text: decoding would accept a header altered in its
	// padding bits.
	return hmac.Equal([]byte(SignTwilio(authToken, fullURL, form)), []byte(header))
}

// SignTwilio computes the signature Twilio would send; tests use it.
func SignTwilio(authToken, fullURL string, form url.Values) string {
	return base64.StdEncoding.EncodeToString(twilioMAC(authToken, fullURL, form))
}

func twilioMAC(authToken, fullURL string, form url.Values) []byte {
	var b strings.Builder
	b.WriteString(fullURL)
	keys := make([]string, 0, len(form))
	for k := range form {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		// Repeated parameters: values sorted, duplicates once, as in
		// Twilio's own validators.
		values := slices.Clone(form[k])
		slices.Sort(values)
		for _, v := range slices.Compact(values) {
			b.WriteString(k)
			b.WriteString(v)
		}
	}
	mac := hmac.New(sha1.New, []byte(authToken))
	mac.Write([]byte(b.String()))
	return mac.Sum(nil)
}

// Prompt is one thing said on the call: by a Twilio voice, or as audio
// from the server's own engine when Twilio has no voice for the language.
type Prompt struct {
	Text, Locale string
	AudioURL     string
}

// Gather asks for one key press.
type Gather struct {
	Action string // absolute URL of the gather webhook
	// SpeechLocale enables a spoken answer as well as keys; empty takes
	// keys only.
	SpeechLocale string
	// Digits is how many keys to take (1 by default); with more than one,
	// # ends the entry early.
	Digits int
}

type twimlSay struct {
	XMLName  xml.Name `xml:"Say"`
	Voice    string   `xml:"voice,attr,omitempty"`
	Language string   `xml:"language,attr,omitempty"`
	Text     string   `xml:",chardata"`
}

type twimlPlay struct {
	XMLName xml.Name `xml:"Play"`
	URL     string   `xml:",chardata"`
}

type twimlGather struct {
	XMLName       xml.Name `xml:"Gather"`
	Input         string   `xml:"input,attr"`
	NumDigits     int      `xml:"numDigits,attr"`
	Timeout       int      `xml:"timeout,attr"`
	Action        string   `xml:"action,attr"`
	Method        string   `xml:"method,attr"`
	Language      string   `xml:"language,attr,omitempty"`
	SpeechTimeout string   `xml:"speechTimeout,attr,omitempty"`
	FinishOnKey   string   `xml:"finishOnKey,attr,omitempty"`
	Prompts       []any    `xml:",any"`
}

type twimlRedirect struct {
	XMLName xml.Name `xml:"Redirect"`
	Method  string   `xml:"method,attr"`
	URL     string   `xml:",chardata"`
}

type twimlHangup struct {
	XMLName xml.Name `xml:"Hangup"`
}

type twimlResponse struct {
	XMLName xml.Name `xml:"Response"`
	Verbs   []any
}

func promptVerb(p Prompt) any {
	if p.AudioURL != "" {
		return twimlPlay{URL: p.AudioURL}
	}
	return twimlSay{Voice: TwilioVoices[p.Locale], Language: p.Locale, Text: p.Text}
}

// TwiML renders a call step: the prompts, then either a gather for the
// answer (with a redirect back to the same action when no key is pressed,
// so silence is handled by the server) or a hang-up.
func TwiML(prompts []Prompt, g *Gather) []byte {
	resp := twimlResponse{}
	if g == nil {
		for _, p := range prompts {
			resp.Verbs = append(resp.Verbs, promptVerb(p))
		}
		resp.Verbs = append(resp.Verbs, twimlHangup{})
	} else {
		gather := twimlGather{Input: "dtmf", NumDigits: 1, Timeout: 8, Action: g.Action, Method: "POST"}
		if g.Digits > 1 {
			gather.NumDigits, gather.FinishOnKey, gather.Timeout = g.Digits, "#", 5
		}
		if g.SpeechLocale != "" {
			gather.Input, gather.Language, gather.SpeechTimeout = "dtmf speech", g.SpeechLocale, "auto"
		}
		for _, p := range prompts {
			gather.Prompts = append(gather.Prompts, promptVerb(p))
		}
		resp.Verbs = append(resp.Verbs, gather, twimlRedirect{Method: "POST", URL: g.Action})
	}
	out, _ := xml.Marshal(resp)
	return append([]byte(xml.Header), out...)
}

// CallStatus maps Twilio's final call status to a delivery status: an
// answered call is delivered; busy, unanswered and failed calls are
// failed, and the check-in's reminder calls again later.
func CallStatus(s string) (string, bool) {
	switch s {
	case "completed":
		return "delivered", true
	case "busy", "no-answer", "failed", "canceled":
		return "failed", true
	}
	return "", false
}

// VoiceSimulator "places" calls instantly for demonstrations: the web app
// shows the spoken prompts and a keypad.
type VoiceSimulator struct{}

func (VoiceSimulator) Name() string { return "voice" }

func (VoiceSimulator) Send(_ context.Context, m ward.Outbound) (string, error) {
	if m.To == "" || m.Message.Text == "" {
		return "", errors.New("empty recipient or message")
	}
	return "call." + m.Message.ID, nil
}
