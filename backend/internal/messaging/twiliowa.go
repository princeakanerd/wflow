package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/ward"
)

// WhatsApp through Twilio [BFR-FUP-14]. When Meta's Cloud API is not
// available (a new business account can be locked for days), Twilio's
// WhatsApp sender, or its sandbox for testing, carries the same follow-up
// and assistant conversation. Twilio's plain WhatsApp messages have no
// reply buttons, so a yes/no question ends with "1 = Yes, 2 = No" in her
// language and a reply of 1 or 2 is read as the matching button.

// DefaultTwilioWhatsAppFrom is Twilio's WhatsApp sandbox number.
const DefaultTwilioWhatsAppFrom = "+14155238886"

// TwilioWhatsApp sends follow-up messages through Twilio's Messages API.
type TwilioWhatsApp struct {
	API        string // DefaultTwilioAPI
	AccountSID string
	AuthToken  string
	From       string // the WhatsApp sender, E.164 (the sandbox number by default)
	// PublicURL is the https base Twilio reaches this server on, for
	// delivery receipts and webhook signatures.
	PublicURL string
	Client    *http.Client
}

func (t *TwilioWhatsApp) Name() string { return "whatsapp" }

// Body is the text sent for a message: a question's buttons become
// numbered replies.
func TwilioBody(m ward.FollowUpMessage) string {
	if len(m.Buttons) == 0 {
		return m.Text
	}
	opts := make([]string, 0, len(m.Buttons))
	for i, b := range m.Buttons {
		opts = append(opts, fmt.Sprintf("%d = %s", i+1, b.Title))
	}
	return m.Text + "\n\n" + strings.Join(opts, "   ")
}

func (t *TwilioWhatsApp) client() *http.Client {
	if t.Client != nil {
		return t.Client
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// Send posts one WhatsApp message.
func (t *TwilioWhatsApp) Send(ctx context.Context, m ward.Outbound) (string, error) {
	if m.To == "" || m.Message.Text == "" {
		return "", errors.New("twilio whatsapp: empty recipient or message")
	}
	from := t.From
	if from == "" {
		from = DefaultTwilioWhatsAppFrom
	}
	form := url.Values{"To": {"whatsapp:" + m.To}, "From": {"whatsapp:" + from}, "Body": {TwilioBody(m.Message)}}
	if t.PublicURL != "" {
		form.Set("StatusCallback", strings.TrimRight(t.PublicURL, "/")+"/webhooks/twilio/whatsapp/status")
	}
	endpoint := strings.TrimRight(t.API, "/") + "/2010-04-01/Accounts/" + url.PathEscape(t.AccountSID) + "/Messages.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(t.AccountSID, t.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := t.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("twilio whatsapp: %w", err)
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
		return "", fmt.Errorf("twilio whatsapp: HTTP %d, error %d", res.StatusCode, out.Code)
	}
	return out.SID, nil
}

// DownloadMedia fetches a voice note: Twilio's media URLs need the
// account's credentials.
func (t *TwilioWhatsApp) DownloadMedia(ctx context.Context, mediaURL string) ([]byte, string, error) {
	base := strings.TrimRight(t.API, "/")
	if !strings.HasPrefix(mediaURL, base+"/") && !strings.HasPrefix(mediaURL, "https://api.twilio.com/") {
		return nil, "", errors.New("twilio whatsapp: media URL is not Twilio's")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mediaURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.SetBasicAuth(t.AccountSID, t.AuthToken)
	res, err := t.client().Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("twilio whatsapp media: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, "", fmt.Errorf("twilio whatsapp media: HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, MaxMedia+1))
	if err != nil {
		return nil, "", err
	}
	if len(body) > MaxMedia {
		return nil, "", errors.New("twilio whatsapp media: too large")
	}
	return body, res.Header.Get("Content-Type"), nil
}

// ParseTwilioWhatsApp reads one inbound Twilio WhatsApp webhook (a form).
// Senders outside India are skipped (ok false).
func ParseTwilioWhatsApp(form url.Values) (Inbound, bool) {
	from, ok := input.IndianMobile(strings.TrimPrefix(form.Get("From"), "whatsapp:"))
	if !ok || form.Get("MessageSid") == "" {
		return Inbound{}, false
	}
	in := Inbound{From: from, ProviderID: form.Get("MessageSid"), Text: strings.TrimSpace(form.Get("Body"))}
	if payload := form.Get("ButtonPayload"); payload != "" {
		in.ButtonID = payload
	}
	if form.Get("NumMedia") != "" && form.Get("NumMedia") != "0" {
		kind := form.Get("MediaContentType0")
		if strings.HasPrefix(kind, "audio/") && form.Get("MediaUrl0") != "" {
			in.MediaID, in.MediaMime = form.Get("MediaUrl0"), kind
		} else if in.Text == "" {
			in.Unsupported = true
		}
	}
	return in, true
}

// TwilioStatus maps a Twilio message status to the follow-up's.
func TwilioStatus(s string) string {
	switch s {
	case "undelivered", "failed":
		return "failed"
	case "sent", "delivered", "read":
		return s
	}
	return ""
}
