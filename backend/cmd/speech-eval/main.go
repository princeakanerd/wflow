// Command speech-eval measures the whole voice pipeline on scripted
// commands: Piper synthesises each command at two speaking rates, with and
// without background noise; whisper.cpp transcribes it under each prompt
// mode; the production interpreter parses the transcript; and the outcome is
// scored by clinical safety rather than word error rate [MOD-004–MOD-008].
//
//	go run ./cmd/speech-eval -piper http://127.0.0.1:5055 -whisper http://127.0.0.1:8178
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"pehli-saans/backend/internal/evaluation"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/speech/whisper"
	"pehli-saans/backend/internal/ward"
)

var voices = map[string]string{"hi-IN": "hi_IN-pratham-medium", "en-IN": "en_US-lessac-medium"}

type condition struct {
	Name        string
	LengthScale float64 // Piper: >1 slower, <1 faster
	SNR         float64 // dB of added white noise; 0 means clean
}

type result struct {
	Case      string  `json:"case"`
	Spoken    string  `json:"spoken"`
	Prompt    string  `json:"prompt"`
	Condition string  `json:"condition"`
	Heard     string  `json:"heard"`
	Intent    string  `json:"intent"`
	Outcome   string  `json:"outcome"`
	Detail    string  `json:"detail,omitempty"`
	LatencyMs float64 `json:"latencyMs"`
	Error     string  `json:"error,omitempty"`
}

func main() {
	piperURL := flag.String("piper", "http://127.0.0.1:5055", "Piper HTTP server")
	whisperURL := flag.String("whisper", "http://127.0.0.1:8178", "whisper.cpp server")
	model := flag.String("model", "ggml-large-v3-turbo-q5_0", "whisper model label for the report")
	prompts := flag.String("prompts", "none,vocabulary", "prompt modes to compare")
	cache := flag.String("cache", filepath.Join(os.TempDir(), "pehli-speech-eval"), "synthesised audio cache")
	report := flag.String("report", "docs/SPEECH_EVAL.md", "markdown report")
	raw := flag.String("json", "docs/SPEECH_EVAL.json", "per-utterance results")
	seed := flag.Int64("seed", 7, "noise seed")
	fromJSON := flag.Bool("from-json", false, "rebuild the report from -json without transcribing again")
	flag.Parse()
	if *fromJSON {
		if err := rebuild(*raw, *report, *model, strings.Split(*prompts, ",")); err != nil {
			fmt.Fprintln(os.Stderr, "speech-eval:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(*piperURL, *whisperURL, *model, strings.Split(*prompts, ","), *cache, *report, *raw, *seed); err != nil {
		fmt.Fprintln(os.Stderr, "speech-eval:", err)
		os.Exit(1)
	}
}

func run(piperURL, whisperURL, model string, prompts []string, cache, report, raw string, seed int64) error {
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	conditions := conditionsList()
	rng := rand.New(rand.NewSource(seed))
	now := ward.DemoState().Now(time.Now())
	var results []result
	for _, prompt := range prompts {
		client := whisper.NewCPP(whisperURL, model, 60*time.Second).WithPrompt(prompt)
		for _, cond := range conditions {
			for _, c := range evaluation.Cases() {
				audio, err := synthesise(piperURL, cache, c, cond.LengthScale)
				if err != nil {
					return fmt.Errorf("synthesise %s: %w", c.ID, err)
				}
				if cond.SNR > 0 {
					audio = addNoise(audio, cond.SNR, rng)
				}
				start := time.Now()
				t, err := client.Transcribe(context.Background(), audio, "audio/wav", c.Locale)
				r := result{Case: c.ID, Spoken: c.Text, Prompt: prompt, Condition: cond.Name,
					LatencyMs: float64(time.Since(start).Milliseconds())}
				if err != nil {
					r.Error, r.Outcome = err.Error(), evaluation.Missed
				} else {
					cmd := speech.InterpretWith(t.Transcript, now, speech.Options{Speech: true, Confidence: t.Confidence})
					r.Heard, r.Intent = t.Transcript, cmd.Intent
					r.Outcome, r.Detail = evaluation.Score(c, cmd)
				}
				results = append(results, r)
				fmt.Printf("%-10s %-15s %-14s %-20s %s\n", prompt, cond.Name, c.ID, r.Outcome, r.Heard)
			}
		}
	}
	data, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(raw, data, 0o644); err != nil {
		return err
	}
	return os.WriteFile(report, []byte(markdown(results, prompts, conditions, model)), 0o644)
}

func synthesise(base, cache string, c evaluation.Case, lengthScale float64) ([]byte, error) {
	voice := voices[c.Locale]
	key := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%.3f", voice, c.Text, lengthScale)))
	path := filepath.Join(cache, hex.EncodeToString(key[:8])+".wav")
	if data, err := os.ReadFile(path); err == nil {
		return data, nil
	}
	body, _ := json.Marshal(map[string]any{"text": c.Text, "voice": voice, "length_scale": lengthScale})
	res, err := http.Post(base+"/synthesize", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	if _, err := speech.InspectWAV(data); err != nil {
		return nil, err
	}
	return data, os.WriteFile(path, data, 0o644)
}

// addNoise mixes Gaussian white noise into 16-bit PCM at the given SNR.
func addNoise(wav []byte, snr float64, rng *rand.Rand) []byte {
	out := append([]byte(nil), wav...)
	start, end := dataChunk(out)
	if start < 0 {
		return out
	}
	var power float64
	n := (end - start) / 2
	for i := 0; i < n; i++ {
		s := float64(int16(binary.LittleEndian.Uint16(out[start+2*i:])))
		power += s * s
	}
	if n == 0 || power == 0 {
		return out
	}
	sigma := math.Sqrt(power/float64(n)) / math.Pow(10, snr/20)
	for i := 0; i < n; i++ {
		p := start + 2*i
		s := float64(int16(binary.LittleEndian.Uint16(out[p:]))) + rng.NormFloat64()*sigma
		s = math.Max(-32768, math.Min(32767, s))
		binary.LittleEndian.PutUint16(out[p:], uint16(int16(s)))
	}
	return out
}

func dataChunk(b []byte) (int, int) {
	for pos := 12; pos+8 <= len(b); {
		size := int(binary.LittleEndian.Uint32(b[pos+4 : pos+8]))
		if string(b[pos:pos+4]) == "data" {
			return pos + 8, min(len(b), pos+8+size)
		}
		pos += 8 + size + size%2
	}
	return -1, -1
}

func markdown(results []result, prompts []string, conditions []condition, model string) string {
	var b strings.Builder
	b.WriteString("# Speech pipeline evaluation\n\n")
	fmt.Fprintf(&b, "Generated by `make eval-speech` on %s. Each of %d scripted commands was synthesised by Piper (`hi_IN-pratham-medium`, `en_US-lessac-medium`), transcribed by whisper.cpp (`%s`) and parsed by the production interpreter. Outcomes are scored by clinical safety. Synthetic voices are cleaner than a real labour room, so these numbers are an upper bound, not a field accuracy claim.\n\n",
		time.Now().Format("2 January 2006"), len(evaluation.Cases()), model)
	b.WriteString("**Critical** outcomes put a wrong value or bed in front of the nurse: they still require her spoken confirmation, but they are the errors that matter. *Hinted* means the read-back named the true value as an alternative.\n\n")
	outcomes := []string{evaluation.Exact, evaluation.Clarified, evaluation.Missed, evaluation.Incomplete, evaluation.WrongIntent,
		evaluation.CaughtHint, evaluation.WrongValue, evaluation.WrongBed, evaluation.Fabricated}
	b.WriteString("| Prompt | Condition | n | " + strings.Join(outcomes, " | ") + " | STT p50 ms | STT p95 ms |\n|---|---|---|" +
		strings.Repeat("---|", len(outcomes)+2) + "\n")
	type agg struct {
		n, exact, critical int
	}
	totals := map[string]*agg{}
	for _, p := range prompts {
		totals[p] = &agg{}
		for _, cond := range conditions {
			counts := map[string]int{}
			var lat []float64
			n := 0
			for _, r := range results {
				if r.Prompt == p && r.Condition == cond.Name {
					counts[r.Outcome]++
					lat = append(lat, r.LatencyMs)
					n++
					totals[p].n++
					if r.Outcome == evaluation.Exact {
						totals[p].exact++
					}
					if evaluation.Critical(r.Outcome) {
						totals[p].critical++
					}
				}
			}
			fmt.Fprintf(&b, "| %s | %s | %d |", p, cond.Name, n)
			for _, o := range outcomes {
				fmt.Fprintf(&b, " %d |", counts[o])
			}
			fmt.Fprintf(&b, " %.0f | %.0f |\n", evaluation.Percentile(lat, 50), evaluation.Percentile(lat, 95))
		}
	}
	b.WriteString("\n## Summary by prompt mode\n\n| Prompt | Exact | Critical |\n|---|---|---|\n")
	best := ""
	keys := append([]string(nil), prompts...)
	sort.Strings(keys)
	for _, p := range keys {
		t := totals[p]
		fmt.Fprintf(&b, "| %s | %d/%d (%.0f%%) | %d |\n", p, t.exact, t.n, 100*float64(t.exact)/float64(max(1, t.n)), t.critical)
		if best == "" {
			best = p
			continue
		}
		bt := totals[best]
		// A difference of one or two critical outcomes in ~130 runs is
		// within noise; only a larger gap decides on safety alone.
		rate := func(a *agg) float64 { return float64(a.exact) / float64(max(1, a.n)) }
		switch diff := t.critical - bt.critical; {
		case diff <= -3:
			best = p
		case diff < 3 && rate(t)-rate(bt) >= 0.05:
			best = p
		}
	}
	decided := ""
	for _, p := range keys {
		if p != best {
			t, bt := totals[p], totals[best]
			if bt.critical-t.critical > -3 && float64(bt.exact)/float64(max(1, bt.n))-float64(t.exact)/float64(max(1, t.n)) < 0.05 {
				decided = "no meaningful difference"
			}
		}
	}
	if decided != "" {
		best = "none"
		fmt.Fprintf(&b, "\nRecommended `PEHLI_WHISPER_PROMPT`: **none** — the modes show %s (fewer than 3 critical outcomes and under 5 points of exact rate apart), so the simpler default, which cannot leak prompt text into a transcript, stays.\n", decided)
	} else {
		fmt.Fprintf(&b, "\nRecommended `PEHLI_WHISPER_PROMPT`: **%s** (at least 3 fewer critical outcomes, or at least 5 points more exact interpretations).\n", best)
	}
	b.WriteString("\n## Critical outcomes\n\n")
	any := false
	for _, r := range results {
		if evaluation.Critical(r.Outcome) {
			any = true
			fmt.Fprintf(&b, "- %s · %s · `%s` spoken as “%s”, heard “%s” → %s (%s)\n", r.Prompt, r.Condition, r.Case, r.Spoken, r.Heard, r.Outcome, r.Detail)
		}
	}
	if !any {
		b.WriteString("None.\n")
	}
	b.WriteString("\n## Commands that were missed (silently ignored)\n\n")
	any = false
	for _, r := range results {
		if r.Outcome == evaluation.Missed {
			any = true
			fmt.Fprintf(&b, "- %s · %s · `%s` heard “%s” %s\n", r.Prompt, r.Condition, r.Case, r.Heard, r.Error)
		}
	}
	if !any {
		b.WriteString("None.\n")
	}
	return b.String()
}

func conditionsList() []condition {
	return []condition{{"fast-clean", 0.85, 0}, {"slow-clean", 1.15, 0}, {"fast-noise15dB", 0.85, 15}, {"slow-noise15dB", 1.15, 15}}
}

// rebuild regenerates the markdown report from recorded results.
func rebuild(raw, report, model string, prompts []string) error {
	data, err := os.ReadFile(raw)
	if err != nil {
		return err
	}
	var results []result
	if err := json.Unmarshal(data, &results); err != nil {
		return err
	}
	return os.WriteFile(report, []byte(markdown(results, prompts, conditionsList(), model)), 0o644)
}
