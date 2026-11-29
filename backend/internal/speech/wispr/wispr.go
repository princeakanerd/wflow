// Package wispr transcribes dictation with the Wispr Flow API (REST,
// platform-api.wisprflow.ai), so Flow dictation works inside the app with
// no desktop app running [BFR-LNG-19]. Flow takes 16 kHz WAV, an expected
// language and context; the ward's vocabulary is sent as dictionary
// context so "FHR", "partograph" and "haan" come back spelled as the
// grammar expects. Flow returns formatted text and no confidence, so the
// result is always read back as unverified dictation.
package wispr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
)

// DefaultURL is the Flow API's REST transcription endpoint.
const DefaultURL = "https://platform-api.wisprflow.ai/api/v1/dash/api"

// Vocabulary is the ward's dictionary context.
var Vocabulary = []string{"FHR", "BP", "partograph", "cervix", "dilatation", "oxytocin", "liquor", "meconium",
	"contraction", "haan", "nahi", "sahi hai", "bed", "dhadkan", "Apgar", "ASHA", "Pehli Saans"}

type Client struct {
	URL, Key string
	HTTP     *http.Client
}

// Result is a transcription.
type Result struct {
	Text             string `json:"text"`
	DetectedLanguage string `json:"detected_language"`
	TotalTimeMS      int    `json:"total_time"`
}

// Transcribe sends one 16 kHz WAV utterance. locale is the nurse's
// language (hi-IN); Flow takes ISO 639-1 codes.
func (c *Client) Transcribe(ctx context.Context, wav []byte, locale string) (Result, error) {
	if c.Key == "" {
		return Result{}, fault.New(503, "WISPR_NOT_CONFIGURED", "Add a Wispr Flow API key in System → Connections.")
	}
	lang, _, _ := strings.Cut(locale, "-")
	body, err := json.Marshal(map[string]any{
		"audio":    base64.StdEncoding.EncodeToString(wav),
		"language": []string{lang},
		"context": map[string]any{
			"app":                map[string]string{"name": "Pehli Saans labour ward", "type": "other"},
			"dictionary_context": Vocabulary,
		},
	})
	if err != nil {
		return Result{}, err
	}
	url := c.URL
	if url == "" {
		url = DefaultURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return Result{}, fault.New(502, "WISPR_UNREACHABLE", "Wispr Flow could not be reached.")
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	switch {
	case res.StatusCode == 401 || res.StatusCode == 403:
		return Result{}, fault.New(502, "WISPR_KEY_REJECTED", "Wispr Flow rejected the API key.")
	case res.StatusCode/100 != 2:
		return Result{}, fault.New(502, "WISPR_ERROR", fmt.Sprintf("Wispr Flow returned HTTP %d.", res.StatusCode))
	}
	var out Result
	if err := json.Unmarshal(raw, &out); err != nil {
		return Result{}, fault.New(502, "WISPR_ERROR", "Wispr Flow's reply was unreadable.")
	}
	out.Text = strings.TrimSpace(out.Text)
	return out, nil
}
