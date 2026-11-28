// Command human-eval manages the frozen set of consented human recordings
// [BFR-HRE-01–04].
//
//	human-eval prompts -locale hi-IN            # reading sheet for collectors
//	human-eval freeze  -dir evaldata/recordings [-reason "..."]
//	human-eval run     -dir evaldata/recordings -whisper http://127.0.0.1:8178
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"pehli-saans/backend/internal/evaluation"
	"pehli-saans/backend/internal/speech/whisper"
	"pehli-saans/backend/internal/ward"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "prompts":
		err = prompts(os.Args[2:])
	case "freeze":
		err = freeze(os.Args[2:])
	case "run":
		err = run(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "human-eval:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: human-eval prompts|freeze|run [flags]")
	os.Exit(2)
}

func prompts(args []string) error {
	fs := flag.NewFlagSet("prompts", flag.ExitOnError)
	locale := fs.String("locale", "hi-IN", "hi-IN, en-IN, mr-IN, bn-IN or ta-IN")
	_ = fs.Parse(args)
	cases := evaluation.Cases()
	if *locale != "hi-IN" && *locale != "en-IN" {
		cases = evaluation.LanguageCases(*locale)
	}
	fmt.Printf("# Reading sheet (%s)\n\nRead each line once, naturally, as you would at the bedside. Do not say any patient name or anything that is not on the sheet. Leave about two seconds of silence before and after. Save each as `<case>-<take>.wav` (16 kHz or higher, mono).\n\n| Case | Say |\n|---|---|\n", *locale)
	n := 0
	for _, c := range cases {
		if c.Locale == *locale {
			fmt.Printf("| %s | %s |\n", c.ID, c.Text)
			n++
		}
	}
	if n == 0 {
		return fmt.Errorf("no scripted cases for %s", *locale)
	}
	return nil
}

func freeze(args []string) error {
	fs := flag.NewFlagSet("freeze", flag.ExitOnError)
	dir := fs.String("dir", "evaldata/recordings", "recording set")
	reason := fs.String("reason", "", "why the set is being re-frozen (required after the first freeze)")
	_ = fs.Parse(args)
	m, raw, err := evaluation.LoadManifest(*dir)
	if err != nil {
		return err
	}
	lock, err := evaluation.Freeze(*dir, raw, len(m.Clips), *reason, time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("frozen %d clips: %s\n", lock.Clips, lock.ManifestSHA256)
	return nil
}

func run(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	dir := fs.String("dir", "evaldata/recordings", "recording set")
	whisperURL := fs.String("whisper", "http://127.0.0.1:8178", "whisper.cpp server")
	model := fs.String("model", "ggml-large-v3-turbo-q5_0", "model label for the report")
	report := fs.String("report", "docs/HUMAN_EVAL.md", "markdown report")
	raw := fs.String("json", "docs/HUMAN_EVAL.json", "results; the trainer refuses to learn from their transcripts")
	_ = fs.Parse(args)
	stt := whisper.NewCPP(*whisperURL, *model, 60*time.Second)
	results, err := evaluation.EvaluateRecordings(context.Background(), *dir, stt, ward.DemoState().Now(time.Now()))
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*raw, append(data, '\n'), 0o644); err != nil {
		return err
	}
	critical := 0
	for _, r := range results {
		if evaluation.Critical(r.Outcome) {
			critical++
		}
		fmt.Printf("%-24s %-14s %-20s %s\n", r.Clip, r.Case, r.Outcome, strings.TrimSpace(r.Heard))
	}
	fmt.Printf("%d clips, %d critical\n", len(results), critical)
	return os.WriteFile(*report, []byte(evaluation.HumanReport(results, *model)), 0o644)
}
