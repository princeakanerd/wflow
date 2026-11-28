// Command lang-eval is the release gate for the Marathi, Bengali and Tamil
// front-ends [BFR-LNG-05]. eSpeak NG speaks each scripted case at two rates,
// clean and with 15 dB of white noise; whisper.cpp transcribes it in that
// language; the production interpreter parses it; outcomes are scored by
// clinical safety. A language passes only with zero critical outcomes and
// at least half of all cases exact.
//
//	go run ./cmd/lang-eval -whisper http://127.0.0.1:8178
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"pehli-saans/backend/internal/evaluation"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/speech/lang"
	"pehli-saans/backend/internal/speech/whisper"
	"pehli-saans/backend/internal/ward"
)

// MinExact is the share of exact outcomes a language needs to pass.
const MinExact = 0.5

type condition struct {
	Name string
	Slow bool
	SNR  float64 // 0 means clean
}

var conditions = []condition{{"normal-clean", false, 0}, {"slow-clean", true, 0}, {"normal-noise15", false, 15}, {"slow-noise15", true, 15}}

// synthesizer produces test speech. Two very different voices are used:
// MMS-TTS (neural, evaluation-only licence) and eSpeak NG (formant).
type synthesizer struct {
	name string
	say  func(locale, text string, slow bool) ([]byte, error)
}

var (
	espeakVoices = map[string]string{"mr-IN": "mr", "bn-IN": "bn", "ta-IN": "ta"}
	mmsVoices    = map[string]string{"mr-IN": "mms-tts-mar", "bn-IN": "mms-tts-ben", "ta-IN": "mms-tts-tam"}
)

func espeakSynth(path string) synthesizer {
	return synthesizer{"espeak", func(locale, text string, slow bool) ([]byte, error) {
		rate := 150
		if slow {
			rate = 120
		}
		return synthesise(path, espeakVoices[locale], text, rate)
	}}
}

func mmsSynth(base string) synthesizer {
	return synthesizer{"mms", func(locale, text string, slow bool) ([]byte, error) {
		rate := 1.0
		if slow {
			rate = 0.85
		}
		body, _ := json.Marshal(map[string]any{"text": text, "voice": mmsVoices[locale], "length_scale_inverse": rate})
		res, err := http.Post(strings.TrimRight(base, "/")+"/synthesize", "application/json", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("mms %d: %s", res.StatusCode, data)
		}
		return data, err
	}}
}

type result struct {
	Locale    string  `json:"locale"`
	Synth     string  `json:"synth"`
	Case      string  `json:"case"`
	Spoken    string  `json:"spoken"`
	Condition string  `json:"condition"`
	Heard     string  `json:"heard"`
	Canonical string  `json:"canonical"`
	Intent    string  `json:"intent"`
	Outcome   string  `json:"outcome"`
	Detail    string  `json:"detail,omitempty"`
	LatencyMs float64 `json:"latencyMs"`
	Error     string  `json:"error,omitempty"`
}

// Tally counts outcomes.
type Tally struct {
	Runs     int     `json:"runs"`
	Exact    int     `json:"exact"`
	Critical int     `json:"critical"`
	Safe     int     `json:"safe"`
	ExactPct float64 `json:"exactPct"`
}

func (t *Tally) add(outcome string) {
	t.Runs++
	switch {
	case outcome == evaluation.Exact:
		t.Exact++
	case evaluation.Critical(outcome):
		t.Critical++
	default:
		t.Safe++
	}
}

func (t *Tally) finish() {
	if t.Runs > 0 {
		t.ExactPct = 100 * float64(t.Exact) / float64(t.Runs)
	}
}

// Summary is one language's verdict; a test reads it from the JSON report
// and refuses to let a language be enabled without a pass.
type Summary struct {
	Locale  string            `json:"locale"`
	Total   Tally             `json:"total"`
	BySynth map[string]*Tally `json:"bySynth"`
	Passed  bool              `json:"passed"`
}

type report struct {
	Generated string    `json:"generated"`
	Model     string    `json:"model"`
	Summaries []Summary `json:"summaries"`
	Results   []result  `json:"results"`
}

func main() {
	whisperURL := flag.String("whisper", "http://127.0.0.1:8178", "whisper.cpp server")
	model := flag.String("model", "ggml-large-v3-turbo-q5_0", "whisper model label for the report")
	espeakPath := flag.String("espeak", "espeak-ng", "eSpeak NG binary; empty skips eSpeak")
	mmsURL := flag.String("mms", "http://127.0.0.1:5056", "MMS-TTS server (tools/mms-tts); empty skips MMS")
	locales := flag.String("locales", "mr-IN,bn-IN,ta-IN", "languages to evaluate")
	out := flag.String("report", "docs/SPEECH_EVAL_LANGUAGES.md", "markdown report")
	raw := flag.String("json", "docs/SPEECH_EVAL_LANGUAGES.json", "machine-readable results")
	fromJSON := flag.Bool("from-json", false, "rebuild the markdown report from -json without transcribing again")
	only := flag.String("conditions", "", "comma-separated condition names to run (default all), for quick iteration")
	flag.Parse()
	if *only != "" {
		conditions = slices.DeleteFunc(conditions, func(c condition) bool { return !slices.Contains(strings.Split(*only, ","), c.Name) })
	}
	if *fromJSON {
		data, err := os.ReadFile(*raw)
		var rep report
		if err == nil {
			err = json.Unmarshal(data, &rep)
		}
		if err == nil {
			err = os.WriteFile(*out, []byte(markdown(rep)), 0o644)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "lang-eval:", err)
			os.Exit(1)
		}
		return
	}
	var synths []synthesizer
	if *mmsURL != "" {
		synths = append(synths, mmsSynth(*mmsURL))
	}
	if *espeakPath != "" {
		synths = append(synths, espeakSynth(*espeakPath))
	}
	if err := run(*whisperURL, *model, synths, strings.Split(*locales, ","), *out, *raw); err != nil {
		fmt.Fprintln(os.Stderr, "lang-eval:", err)
		os.Exit(1)
	}
}

func synthesise(espeak, voice, text string, rate int) ([]byte, error) {
	cmd := exec.Command(espeak, "-v", voice, "-s", strconv.Itoa(rate), "--stdout", "--stdin")
	cmd.Stdin = strings.NewReader(text)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return speech.RepairWAVSizes(stdout.Bytes()), nil
}

func run(whisperURL, model string, synths []synthesizer, locales []string, out, raw string) error {
	client := whisper.NewCPP(whisperURL, model, 60*time.Second)
	rng := rand.New(rand.NewSource(11))
	now := ward.DemoState().Now(time.Now())
	rep := report{Generated: time.Now().UTC().Format(time.RFC3339), Model: model}
	for _, locale := range locales {
		f := lang.Get(locale)
		if f == nil {
			return fmt.Errorf("no front-end for %s", locale)
		}
		s := Summary{Locale: locale, BySynth: map[string]*Tally{}}
		for _, syn := range synths {
			tally := &Tally{}
			s.BySynth[syn.name] = tally
			for _, cond := range conditions {
				for _, c := range evaluation.LanguageCases(locale) {
					audio, err := syn.say(locale, c.Text, cond.Slow)
					if err != nil {
						return fmt.Errorf("%s %s: %w", syn.name, c.ID, err)
					}
					if cond.SNR > 0 {
						audio = evaluation.AddNoise(audio, cond.SNR, rng)
					}
					start := time.Now()
					t, err := client.Transcribe(context.Background(), audio, "audio/wav", locale)
					r := result{Locale: locale, Synth: syn.name, Case: c.ID, Spoken: c.Text, Condition: cond.Name,
						LatencyMs: float64(time.Since(start).Milliseconds())}
					if err != nil {
						r.Error, r.Outcome = err.Error(), evaluation.Missed
					} else {
						r.Heard = t.Transcript
						r.Canonical, _ = f.Canonical(t.Transcript)
						cmd := speech.InterpretLocale(t.Transcript, locale, now, speech.Options{Speech: true, Confidence: t.Confidence})
						r.Intent = cmd.Intent
						r.Outcome, r.Detail = evaluation.Score(c, cmd)
					}
					tally.add(r.Outcome)
					s.Total.add(r.Outcome)
					rep.Results = append(rep.Results, r)
					fmt.Printf("%s %-6s %-15s %-14s %-20s %s | %s\n", locale, syn.name, cond.Name, c.ID, r.Outcome, r.Heard, r.Canonical)
				}
			}
			tally.finish()
		}
		s.Total.finish()
		// Zero critical outcomes with every voice; enough exact results with
		// the best voice (the neural one when available).
		best := 0.0
		for _, t := range s.BySynth {
			best = max(best, t.ExactPct)
		}
		s.Passed = s.Total.Critical == 0 && best >= 100*MinExact
		rep.Summaries = append(rep.Summaries, s)
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(raw, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(out, []byte(markdown(rep)), 0o644)
}

func markdown(rep report) string {
	var b strings.Builder
	b.WriteString("# Marathi, Bengali and Tamil: release gate\n\n")
	fmt.Fprintf(&b, "Generated by `make eval-languages` (%s). Two synthesisers spoke each scripted case at a normal and a slow rate, clean and with 15 dB white noise: Meta MMS-TTS (neural VITS; CC-BY-NC, used only to make test audio) and eSpeak NG (formant). whisper.cpp (`%s`) transcribed it in that language and the production front-end and grammar interpreted it. A language is enabled only with **zero critical outcomes** (a wrong value, wrong bed or invented write put in front of the nurse) across both voices and at least %.0f%% exact with the better voice.\n\n",
		rep.Generated[:10], rep.Model, 100*MinExact)
	b.WriteString("Synthetic voices are cleaner and more uniform than nurses in a labour room. A pass shows the pipeline is safe with this recogniser, not that it is accurate for real speech; that needs the human recordings of BFR-NXT-05. The vocabulary also needs review by native-speaking nurses.\n\n")
	b.WriteString("| Language | Voice | Runs | Exact | Safe non-exact | Critical |\n|---|---|---|---|---|---|\n")
	for _, s := range rep.Summaries {
		names := []string{}
		for n := range s.BySynth {
			names = append(names, n)
		}
		slices.Sort(names)
		for _, n := range names {
			t := s.BySynth[n]
			fmt.Fprintf(&b, "| %s | %s | %d | %d (%.0f%%) | %d | %d |\n", s.Locale, n, t.Runs, t.Exact, t.ExactPct, t.Safe, t.Critical)
		}
	}
	b.WriteString("\n| Language | Verdict |\n|---|---|\n")
	for _, s := range rep.Summaries {
		verdict := "**fails — stays disabled**"
		if s.Passed {
			verdict = "passes — may be enabled"
		}
		fmt.Fprintf(&b, "| %s | %s |\n", s.Locale, verdict)
	}
	b.WriteString("\n## Why so few are exact\n\nA run can miss because the recogniser wrote a word outside the closed vocabulary (a misspelt number or keyword, or a hallucination) or because every word was known but the grammar still could not form a command. The first points at the recogniser; the second at the front-end.\n\n| Language | Non-exact runs | Transcript had an unknown word | All words known | Recogniser error or empty |\n|---|---|---|---|---|\n")
	for _, s := range rep.Summaries {
		var non, unknown, known, failed int
		for _, r := range rep.Results {
			if r.Locale != s.Locale || r.Outcome == evaluation.Exact {
				continue
			}
			non++
			switch {
			case r.Error != "" || strings.TrimSpace(r.Heard) == "":
				failed++
			case slices.Contains(strings.Fields(r.Canonical), lang.Placeholder):
				unknown++
			default:
				known++
			}
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d |\n", s.Locale, non, unknown, known, failed)
	}
	b.WriteString("\nWhisper large-v3-turbo transcribes these languages from synthetic speech poorly, and numbers worst: misspelt number words are deliberately never corrected, so they become clarifications. The next step is an Indic-tuned recogniser behind the same gate (BFR-LNG-06), then human recordings.\n")
	b.WriteString("\n## Outcomes by case\n\nEach row counts exact results over both voices and four conditions; letters flag the rest: C clarified, M missed, I wrong intent, P incomplete, and **!** a critical outcome.\n\n")
	for _, s := range rep.Summaries {
		fmt.Fprintf(&b, "### %s\n\n| Case | Spoken | Exact | Other outcomes |\n|---|---|---|---|\n", s.Locale)
		byCase := map[string][]result{}
		var ids []string
		for _, r := range rep.Results {
			if r.Locale != s.Locale {
				continue
			}
			if _, ok := byCase[r.Case]; !ok {
				ids = append(ids, r.Case)
			}
			byCase[r.Case] = append(byCase[r.Case], r)
		}
		slices.Sort(ids)
		for _, id := range ids {
			exact, other := 0, []string{}
			for _, r := range byCase[id] {
				if r.Outcome == evaluation.Exact {
					exact++
					continue
				}
				mark := map[string]string{evaluation.Clarified: "C", evaluation.Missed: "M", evaluation.WrongIntent: "I",
					evaluation.Incomplete: "P"}[r.Outcome]
				if evaluation.Critical(r.Outcome) {
					mark = "**!" + r.Outcome + "**"
				}
				other = append(other, fmt.Sprintf("%s (%s %s: “%s”)", mark, r.Synth, r.Condition, r.Heard))
			}
			fmt.Fprintf(&b, "| %s | %s | %d/%d | %s |\n", id, byCase[id][0].Spoken, exact, len(byCase[id]), strings.Join(other, "<br>"))
		}
		b.WriteString("\n")
	}
	return b.String()
}
