// Command train-intent generates the synthetic corpus, trains the utterance
// classifier, evaluates it on held-out template families and on real
// recogniser transcripts, and writes the embedded model and a report.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"pehli-saans/backend/internal/evaluation"
	"pehli-saans/backend/internal/nlu"
	"pehli-saans/backend/internal/nlu/corpus"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// policyOutcome runs the full runtime decision (grammar, speculative-question
// guard, classifier thresholds) and returns what the nurse would experience.
func policyOutcome(model *nlu.Model, text string) string {
	cmd := speech.InterpretUsing(text, ward.DemoState().Now(time.Now()), speech.Options{}, model)
	switch cmd.Intent {
	case "other":
		return "silent"
	case "clarify":
		return "clarify"
	case "due", "query", "handover":
		return "read-only answer"
	default:
		return "handled by grammar"
	}
}

type policyStats struct {
	counts map[string]map[string]int // label -> outcome -> n
}

func policy(model *nlu.Model, examples []nlu.Example) policyStats {
	ps := policyStats{counts: map[string]map[string]int{}}
	for _, e := range examples {
		kind := e.Kind
		if kind == "" {
			kind = e.Label
		}
		if ps.counts[kind] == nil {
			ps.counts[kind] = map[string]int{}
		}
		ps.counts[kind][policyOutcome(model, e.Text)]++
	}
	return ps
}

func (ps policyStats) table(b *strings.Builder) {
	outcomes := []string{"handled by grammar", "clarify", "read-only answer", "silent"}
	b.WriteString("| Spoken as | " + strings.Join(outcomes, " | ") + " |\n|---|" + strings.Repeat("---|", len(outcomes)) + "\n")
	labels := make([]string, 0, len(ps.counts))
	for l := range ps.counts {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	for _, l := range labels {
		fmt.Fprintf(b, "| %s |", l)
		for _, o := range outcomes {
			fmt.Fprintf(b, " %d |", ps.counts[l][o])
		}
		b.WriteString("\n")
	}
}

func main() {
	seed := flag.Int64("seed", 20261127, "random seed for corpus and training")
	perFamily := flag.Int("per-family", 120, "examples per generative template family")
	epochs := flag.Int("epochs", 12, "training epochs")
	buckets := flag.Int("buckets", 1<<15, "hashed feature buckets")
	out := flag.String("out", "internal/nlu/model", "model output directory")
	report := flag.String("report", "docs/INTENT_MODEL.md", "markdown report path")
	version := flag.String("version", "intent-1", "model version label")
	heldOut := flag.String("held-out", "docs/HUMAN_EVAL.json", "human-recording results whose transcripts must not be trained on")
	flag.Parse()
	if err := run(*seed, *perFamily, *epochs, *buckets, *out, *report, *version, *heldOut); err != nil {
		fmt.Fprintln(os.Stderr, "train-intent:", err)
		os.Exit(1)
	}
}

func run(seed int64, perFamily, epochs, buckets int, out, report, version, heldOut string) error {
	started := time.Now()
	train, test := corpus.Generate(seed, perFamily)
	// Human recordings are a frozen held-out test [BFR-HRE-02]: training on
	// what the recogniser heard from them would inflate every later
	// measurement.
	if data, err := os.ReadFile(heldOut); err == nil {
		var results []evaluation.HumanResult
		if err := json.Unmarshal(data, &results); err != nil {
			return fmt.Errorf("held-out results: %w", err)
		}
		texts := make([]string, 0, len(train))
		for _, e := range train {
			texts = append(texts, e.Text)
		}
		if clash := evaluation.Overlap(texts, evaluation.HeldOutTranscripts(results)); len(clash) > 0 {
			return fmt.Errorf("%d training examples equal held-out human transcripts, e.g. %s", len(clash), clash[0])
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("held-out results: %w", err)
	}
	cfg := nlu.TrainConfig{Buckets: buckets, Epochs: epochs, LearningRate: 0.5, L2: 1e-6, Seed: seed, Version: version}
	model := nlu.Train(train, cfg)
	held := nlu.Evaluate(model, test)
	real := nlu.Evaluate(model, corpus.Real())
	model.Metrics = map[string]any{"trainExamples": len(train), "heldOutExamples": len(test),
		"heldOutAccuracy": held.Accuracy, "heldOutMacroF1": held.MacroF1, "realAccuracy": real.Accuracy}
	weights, meta, err := model.Encode()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "intent.bin"), weights, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "intent.json"), meta, 0o644); err != nil {
		return err
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	resources := fmt.Sprintf("\n## Training resources\n\nCorpus generation, training and evaluation took %.1f s of wall time, single-threaded (the machine has %d cores, %s/%s), with %.0f MB of memory obtained from the OS. No GPU, Python, network access or model download is needed; `make train` reproduces the embedded model byte for byte. Whisper and Piper are used as pre-trained models for inference only and are not trained by this project.\n",
		time.Since(started).Seconds(), runtime.GOMAXPROCS(0), runtime.GOOS, runtime.GOARCH, float64(mem.Sys)/(1<<20))
	text := markdown(model, train, test, held, real, cfg) + policyReport(model, test) + resources
	if err := os.WriteFile(report, []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Printf("train %d, held-out %d: accuracy %.3f, macro-F1 %.3f, false activation %.3f, missed %.3f; real %d: accuracy %.3f\n",
		len(train), len(test), held.Accuracy, held.MacroF1, held.FalseActivation, held.MissedCommand, len(corpus.Real()), real.Accuracy)
	return nil
}

func markdown(m *nlu.Model, train, test []nlu.Example, held, real nlu.Evaluation, cfg nlu.TrainConfig) string {
	var b strings.Builder
	families := func(list []nlu.Example) int {
		set := map[string]bool{}
		for _, e := range list {
			set[e.Family] = true
		}
		return len(set)
	}
	fmt.Fprintf(&b, "# Utterance classifier — %s\n\n", m.Version)
	fmt.Fprintf(&b, "Generated by `make train` (`go run ./cmd/train-intent`). Multinomial logistic regression over %d hashed character 2–4-gram and word uni/bigram features, AdaGrad, %d epochs, L2 %.0e, seed %d. All training data is synthetic.\n\n",
		cfg.Buckets, cfg.Epochs, cfg.L2, cfg.Seed)
	b.WriteString("The model only chooses how to respond when the deterministic grammar cannot parse an utterance: stay silent for chatter, answer a read-only query, or ask the nurse to repeat. It never creates, changes or confirms a clinical value.\n\n")
	fmt.Fprintf(&b, "| Split | Examples | Template families | Accuracy | Macro F1 |\n|---|---|---|---|---|\n")
	fmt.Fprintf(&b, "| Train | %d | %d | — | — |\n", len(train), families(train))
	fmt.Fprintf(&b, "| Held-out families (never seen in training) | %d | %d | %.3f | %.3f |\n", len(test), families(test), held.Accuracy, held.MacroF1)
	fmt.Fprintf(&b, "| Real whisper transcripts | %d | — | %.3f | — |\n\n", real.Examples, real.Accuracy)
	fmt.Fprintf(&b, "Safety on held-out families: **false activation %.1f%%** (chatter or a hypothetical question predicted as a command, which only triggers \"please repeat\") and **missed commands %.1f%%** (a command predicted as chatter, which stays silent). On real transcripts: false activation %.1f%%, missed commands %.1f%%.\n\n",
		100*held.FalseActivation, 100*held.MissedCommand, 100*real.FalseActivation, 100*real.MissedCommand)
	b.WriteString("## Held-out results by label\n\n| Label | Precision | Recall | F1 | Support |\n|---|---|---|---|---|\n")
	labels := append([]string(nil), m.Labels...)
	sort.Strings(labels)
	for _, l := range labels {
		s := held.PerLabel[l]
		fmt.Fprintf(&b, "| %s | %.3f | %.3f | %.3f | %d |\n", l, s.Precision, s.Recall, s.F1, s.Support)
	}
	b.WriteString("\n## Confusion matrix (held-out; rows are true labels)\n\n| true \\ predicted |")
	for _, l := range labels {
		fmt.Fprintf(&b, " %s |", l)
	}
	b.WriteString("\n|---|" + strings.Repeat("---|", len(labels)) + "\n")
	for _, row := range labels {
		fmt.Fprintf(&b, "| %s |", row)
		for _, col := range labels {
			fmt.Fprintf(&b, " %d |", held.Confusion[row][col])
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Real transcript errors\n\n")
	if len(real.Errors) == 0 {
		b.WriteString("None.\n")
	}
	for _, e := range real.Errors {
		fmt.Fprintf(&b, "- `%s` — spoken as %s, predicted %s (%.2f)\n", e.Text, e.Want, e.Got, e.Certainty)
	}
	b.WriteString("\n## Most confident held-out errors\n\n")
	for i, e := range held.Errors {
		if i == 15 {
			break
		}
		fmt.Fprintf(&b, "- `%s` — %s predicted as %s (%.2f)\n", e.Text, e.Want, e.Got, e.Certainty)
	}
	return b.String()
}

func policyReport(model *nlu.Model, test []nlu.Example) string {
	var b strings.Builder
	b.WriteString("\n## End-to-end policy (grammar → speculative-question guard → classifier)\n\n")
	b.WriteString("What a nurse experiences. *Handled by grammar* means the deterministic grammar produced a proposal (which still needs read-back confirmation) or a reply/action on a pending item; the classifier can only cause *clarify* (please repeat), a *read-only answer*, or *silent*.\n\n### Held-out families\n\n")
	policy(model, test).table(&b)
	b.WriteString("\n### Real whisper transcripts\n\n")
	policy(model, corpus.Real()).table(&b)
	return b.String()
}
