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
)

// Charting commands [BFR-LNG-21]. The model reads what the nurse said, in
// any language, word order or mix, with filler and asides, and fills a
// small schema: what she wants, the bed, and the readings. It never writes
// to the chart: the service turns its reading into the grammar's canonical
// command, checks every number against her own words, and the usual
// read-back and "haan" still decide what is saved.

// Fields the model may report, with the canonical words the grammar reads.
var Fields = []string{"fhr", "pulse", "bp", "temperature", "dilation", "contractions", "duration", "liquor",
	"blood_loss", "uterine_tone", "apgar1", "apgar5", "birth_weight", "oxytocin", "breastfeeding", "skin_to_skin"}

// Spoken is one reading as the model heard it.
type Spoken struct {
	Field  string   `json:"field"`
	Value  *float64 `json:"value"`  // the number, or null if she did not say one
	Value2 *float64 `json:"value2"` // the diastolic for bp; else null
	Text   string   `json:"text"`   // liquor, uterine tone: the finding in English
}

// CommandReading is the model's reading of one utterance.
type CommandReading struct {
	// Intent: record, query (how is bed N), due (whose readings are due),
	// handover, confirm, cancel, undo, doctor_informed, or other.
	Intent   string   `json:"intent"`
	Bed      int      `json:"bed"` // 0 when no bed was said
	Readings []Spoken `json:"readings"`
}

// CommandContext is what the model needs to read one utterance.
type CommandContext struct {
	Said          string
	Language      string
	Beds          string // e.g. "1 Sunita, 2 Rukhsana, 3 Meena, 4 Pooja (5 and 6 empty)"
	Pending       string // what an earlier, incomplete command already gave, e.g. "bed 3" or "fhr 140"
	ReadbackShown bool   // a read-back is waiting for yes or no
}

const commandSystem = `You read spoken commands from a labour-ward nurse in India and return JSON only.
She may speak any Indian language, English, or a mix (Hinglish), in any word order, with filler words, asides or self-corrections ("140, no, 144" means 144). Numbers may be words ("ek sau chalis" = 140).
Schema: {"intent": "...", "bed": 0, "readings": [{"field": "...", "value": null, "value2": null, "text": ""}]}
- intent: "record" (she gives one or more readings), "query" (asks about one bed), "due" (asks whose readings are due), "handover", "confirm" (yes/correct/haan to a waiting read-back), "cancel" (no/wrong/nahi to a waiting read-back), "undo" (remove the last entry), "doctor_informed", or "other" (anything else: chatter, a stage change, a birth, a question for the mother).
- bed: the bed number she said, or 0 if she did not say a bed. Never guess a bed.
- readings: only what she actually said. field is one of: fhr (fetal or baby's heart rate, dhadkan), pulse (mother's pulse), bp (value = systolic, value2 = diastolic), temperature, dilation (cervix in cm), contractions (number in 10 minutes), duration (contraction length in seconds), liquor (text: clear, green, blood, meconium grade 3, intact), blood_loss (ml), uterine_tone (text: firm or soft), apgar1, apgar5, birth_weight (grams), oxytocin (units), breastfeeding (text: started), skin_to_skin (text: started).
- value is always a JSON number in digits (140, not "140" and not "ek sau chalis"); text is only for liquor, uterine_tone, breastfeeding and skin_to_skin, else "".
- If she names a reading without its number, include it with value null. Never invent a number.
- If she says only a bed number ("bed 3", "teen number bed"), the intent is "record" with no readings: she is about to give a reading.
- If an earlier command is waiting for completion, her words may only complete it (for example just "bed 3", or just "140"): return only what THIS utterance says.`

// ReadCommand asks the model to read one charting utterance.
func (c *Client) ReadCommand(ctx context.Context, in CommandContext) (CommandReading, error) {
	if c.URL == "" {
		return CommandReading{}, errors.New("assistant: not configured")
	}
	user := fmt.Sprintf("Occupied beds: %s\nSelected language: %s\nWaiting for completion: %s\nA read-back is waiting for yes or no: %v\nShe said: %s",
		in.Beds, in.Language, orNone(in.Pending), in.ReadbackShown, in.Said)
	num := map[string]any{"type": []string{"number", "null"}}
	body, _ := json.Marshal(map[string]any{
		"model": c.Model, "temperature": 0, "max_tokens": 200,
		"messages": []map[string]string{{"role": "system", "content": commandSystem}, {"role": "user", "content": user}},
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "command", "strict": true,
			"schema": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"intent", "bed", "readings"},
				"properties": map[string]any{
					"intent": map[string]any{"type": "string", "enum": []string{"record", "query", "due", "handover", "confirm", "cancel", "undo", "doctor_informed", "other"}},
					"bed":    map[string]any{"type": "integer"},
					"readings": map[string]any{"type": "array", "items": map[string]any{"type": "object", "additionalProperties": false,
						"required": []string{"field", "value", "value2", "text"},
						"properties": map[string]any{"field": map[string]any{"type": "string", "enum": Fields},
							"value": num, "value2": num, "text": map[string]any{"type": "string"}}}}}}}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return CommandReading{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return CommandReading{}, fmt.Errorf("assistant: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if res.StatusCode/100 != 2 {
		return CommandReading{}, fmt.Errorf("assistant: HTTP %d", res.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return CommandReading{}, errors.New("assistant: unreadable reply")
	}
	content := strings.TrimSpace(out.Choices[0].Message.Content)
	content = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(content, "```json"), "```"), "```")
	var r CommandReading
	if err := json.Unmarshal([]byte(strings.TrimSpace(content)), &r); err != nil {
		return CommandReading{}, errors.New("assistant: reply was not the expected JSON")
	}
	return r, nil
}

func orNone(s string) string {
	if s == "" {
		return "nothing"
	}
	return s
}
