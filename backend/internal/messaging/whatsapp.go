package messaging

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/ward"
)

// DefaultWhatsAppAPI is the Graph API base for the Cloud API, version 27.
const DefaultWhatsAppAPI = "https://graph.facebook.com/v27.0"

// WhatsApp sends through the WhatsApp Business Cloud API.
//
// WhatsApp only delivers a business-initiated message as a pre-approved
// template; free-form and interactive messages are allowed for 24 hours
// after the user last wrote. So a check-in opens with the template named in
// Template (body parameters: mother's name, facility; two quick-reply
// buttons), and questions after her first reply are interactive reply-button
// messages. Template text per language is in docs/FOLLOW_UP.md.
type WhatsApp struct {
	API           string // e.g. DefaultWhatsAppAPI
	PhoneNumberID string
	Token         string
	Template      string // approved template name; empty sends interactive (sandbox testing only)
	// ASHAUrgentTemplate (body: ASHA, mother, danger signs, mother's number,
	// facility) and ASHARoutineTemplate (ASHA, mother, number, facility)
	// tell an ASHA about a new task; each has one quick-reply button.
	ASHAUrgentTemplate, ASHARoutineTemplate string
	Client                                  *http.Client
}

func (w *WhatsApp) Name() string { return "whatsapp" }

type waText struct {
	Body string `json:"body"`
}

type waButton struct {
	Type  string `json:"type"`
	Reply struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"reply"`
}

type waInteractive struct {
	Type   string `json:"type"`
	Body   waText `json:"body"`
	Action struct {
		Buttons []waButton `json:"buttons"`
	} `json:"action"`
}

type waParam struct {
	Type    string `json:"type"`
	Text    string `json:"text,omitempty"`
	Payload string `json:"payload,omitempty"`
}

type waComponent struct {
	Type       string    `json:"type"`
	SubType    string    `json:"sub_type,omitempty"`
	Index      string    `json:"index,omitempty"`
	Parameters []waParam `json:"parameters"`
}

type waTemplate struct {
	Name     string `json:"name"`
	Language struct {
		Code string `json:"code"`
	} `json:"language"`
	Components []waComponent `json:"components"`
}

type waMessage struct {
	MessagingProduct string         `json:"messaging_product"`
	RecipientType    string         `json:"recipient_type"`
	To               string         `json:"to"`
	Type             string         `json:"type"`
	Text             *waText        `json:"text,omitempty"`
	Interactive      *waInteractive `json:"interactive,omitempty"`
	Template         *waTemplate    `json:"template,omitempty"`
}

// truncate keeps a button title within WhatsApp's 20-character limit.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// templateFor names the approved template for a business-initiated message.
func (w *WhatsApp) templateFor(kind string) string {
	switch kind {
	case "asha_urgent":
		return w.ASHAUrgentTemplate
	case "asha_routine":
		return w.ASHARoutineTemplate
	}
	return w.Template
}

// payload builds the Cloud API request body for one message.
func (w *WhatsApp) payload(m ward.Outbound) waMessage {
	msg := waMessage{MessagingProduct: "whatsapp", RecipientType: "individual", To: m.To}
	lang, _, _ := strings.Cut(m.Locale, "-")
	switch {
	case m.Message.Template && w.templateFor(m.Message.Kind) != "":
		t := &waTemplate{Name: w.templateFor(m.Message.Kind)}
		t.Language.Code = lang
		params := m.Message.Params
		if len(params) == 0 {
			params = []string{m.MotherName, m.Facility}
		}
		body := waComponent{Type: "body", Parameters: []waParam{}}
		for _, p := range params {
			body.Parameters = append(body.Parameters, waParam{Type: "text", Text: p})
		}
		t.Components = []waComponent{body}
		for i, b := range m.Message.Buttons {
			t.Components = append(t.Components, waComponent{Type: "button", SubType: "quick_reply",
				Index: fmt.Sprint(i), Parameters: []waParam{{Type: "payload", Payload: b.ID}}})
		}
		msg.Type, msg.Template = "template", t
	case len(m.Message.Buttons) > 0:
		in := &waInteractive{Type: "button", Body: waText{Body: m.Message.Text}}
		for _, b := range m.Message.Buttons {
			var button waButton
			button.Type, button.Reply.ID, button.Reply.Title = "reply", b.ID, truncate(b.Title, 20)
			in.Action.Buttons = append(in.Action.Buttons, button)
		}
		msg.Type, msg.Interactive = "interactive", in
	default:
		msg.Type, msg.Text = "text", &waText{Body: m.Message.Text}
	}
	return msg
}

// Send posts one message. Errors carry WhatsApp's error code but never the
// recipient or text.
func (w *WhatsApp) Send(ctx context.Context, m ward.Outbound) (string, error) {
	body, err := json.Marshal(w.payload(m))
	if err != nil {
		return "", err
	}
	client := w.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(w.API, "/")+"/"+w.PhoneNumberID+"/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+w.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("whatsapp: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	var out struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
		Error *struct {
			Code    int    `json:"code"`
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &out)
	if res.StatusCode/100 != 2 || len(out.Messages) == 0 {
		if out.Error != nil {
			return "", fmt.Errorf("whatsapp: HTTP %d, error %d (%s)", res.StatusCode, out.Error.Code, out.Error.Type)
		}
		return "", fmt.Errorf("whatsapp: HTTP %d", res.StatusCode)
	}
	return out.Messages[0].ID, nil
}

// VerifySignature checks Meta's X-Hub-Signature-256 header: an HMAC-SHA256
// of the raw request body keyed with the app secret.
func VerifySignature(appSecret string, body []byte, header string) bool {
	sig, ok := strings.CutPrefix(header, "sha256=")
	if !ok || appSecret == "" {
		return false
	}
	want, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), want)
}

// Inbound is a mother's message from a webhook.
type Inbound struct {
	From       string // E.164
	ProviderID string
	Text       string
	ButtonID   string
	// MediaID and MediaMime identify a voice note or audio message, which
	// the service downloads and transcribes in the mother's language.
	MediaID, MediaMime string
	Unsupported        bool // an image, video or other type we cannot read
}

// Status is a delivery receipt from a webhook.
type Status struct {
	ProviderID string
	Status     string // sent, delivered, read, failed
}

type webhook struct {
	Object string `json:"object"`
	Entry  []struct {
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				Messages []struct {
					From        string  `json:"from"`
					ID          string  `json:"id"`
					Type        string  `json:"type"`
					Text        *waText `json:"text"`
					Interactive *struct {
						Type        string `json:"type"`
						ButtonReply *struct {
							ID    string `json:"id"`
							Title string `json:"title"`
						} `json:"button_reply"`
					} `json:"interactive"`
					Button *struct {
						Payload string `json:"payload"`
						Text    string `json:"text"`
					} `json:"button"`
					Audio *struct {
						ID       string `json:"id"`
						MimeType string `json:"mime_type"`
					} `json:"audio"`
				} `json:"messages"`
				Statuses []struct {
					ID     string `json:"id"`
					Status string `json:"status"`
				} `json:"statuses"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// ParseWebhook reads a Cloud API webhook: inbound messages (text, an
// interactive button reply, or a template quick-reply tap) and delivery
// statuses. Senders outside India are skipped.
func ParseWebhook(body []byte) ([]Inbound, []Status, error) {
	var w webhook
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, nil, errors.New("malformed webhook")
	}
	if w.Object != "whatsapp_business_account" {
		return nil, nil, errors.New("not a WhatsApp Business webhook")
	}
	var in []Inbound
	var st []Status
	for _, e := range w.Entry {
		for _, c := range e.Changes {
			if c.Field != "messages" {
				continue
			}
			for _, m := range c.Value.Messages {
				from, ok := input.IndianMobile(m.From)
				if !ok {
					continue
				}
				msg := Inbound{From: from, ProviderID: m.ID}
				switch {
				case m.Type == "text" && m.Text != nil:
					msg.Text = m.Text.Body
				case m.Type == "interactive" && m.Interactive != nil && m.Interactive.ButtonReply != nil:
					msg.ButtonID, msg.Text = m.Interactive.ButtonReply.ID, m.Interactive.ButtonReply.Title
				case m.Type == "button" && m.Button != nil:
					msg.ButtonID, msg.Text = m.Button.Payload, m.Button.Text
				case m.Type == "audio" && m.Audio != nil && input.ID(m.Audio.ID):
					msg.MediaID, msg.MediaMime = m.Audio.ID, m.Audio.MimeType
				default:
					msg.Unsupported = true
				}
				in = append(in, msg)
			}
			for _, s := range c.Value.Statuses {
				st = append(st, Status{ProviderID: s.ID, Status: s.Status})
			}
		}
	}
	return in, st, nil
}

// MediaDownloader fetches an inbound attachment. The WhatsApp channel
// implements it; channels without media (the simulator) do not.
type MediaDownloader interface {
	DownloadMedia(ctx context.Context, mediaID string) (data []byte, mime string, err error)
}

// MaxMedia bounds a downloaded voice note (about two minutes of Opus).
const MaxMedia = 2 << 20

// DownloadMedia resolves a media ID to its short-lived URL and fetches it,
// both with the access token, as the Cloud API requires.
func (w *WhatsApp) DownloadMedia(ctx context.Context, mediaID string) ([]byte, string, error) {
	if !input.ID(mediaID) {
		return nil, "", errors.New("invalid media id")
	}
	client := w.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	get := func(url string, limit int64) ([]byte, string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, "", err
		}
		req.Header.Set("Authorization", "Bearer "+w.Token)
		res, err := client.Do(req)
		if err != nil {
			return nil, "", errors.New("media request failed")
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, "", fmt.Errorf("media request: status %d", res.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if err != nil {
			return nil, "", err
		}
		if int64(len(body)) > limit {
			return nil, "", errors.New("media too large")
		}
		return body, res.Header.Get("Content-Type"), nil
	}
	meta, _, err := get(strings.TrimRight(w.API, "/")+"/"+mediaID, 64<<10)
	if err != nil {
		return nil, "", err
	}
	var info struct {
		URL      string `json:"url"`
		MimeType string `json:"mime_type"`
		FileSize int64  `json:"file_size"`
	}
	if err := json.Unmarshal(meta, &info); err != nil || !strings.HasPrefix(info.URL, "https://") {
		return nil, "", errors.New("media metadata unusable")
	}
	if info.FileSize > MaxMedia {
		return nil, "", errors.New("media too large")
	}
	data, mime, err := get(info.URL, MaxMedia)
	if err != nil {
		return nil, "", err
	}
	if info.MimeType != "" {
		mime = info.MimeType
	}
	return data, mime, nil
}
