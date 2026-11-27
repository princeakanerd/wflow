package nlu

import (
	"math"
	"math/rand"
	"sort"
)

// Example is one labelled utterance. Family groups examples generated from
// the same template so that evaluation can hold out whole templates.
type Example struct {
	Text   string `json:"text"`
	Label  string `json:"label"`
	Family string `json:"family"`
	// Kind is the fine-grained template label, used only for reporting.
	Kind string `json:"kind,omitempty"`
}

type TrainConfig struct {
	Buckets      int
	Epochs       int
	LearningRate float64 // AdaGrad base rate
	L2           float64
	Seed         int64
	Version      string
}

// Train fits a multinomial logistic regression with AdaGrad. Training is
// deterministic for a given seed and example order.
func Train(examples []Example, cfg TrainConfig) *Model {
	labelSet := map[string]bool{}
	for _, e := range examples {
		labelSet[e.Label] = true
	}
	labels := make([]string, 0, len(labelSet))
	for l := range labelSet {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	index := map[string]int{}
	for i, l := range labels {
		index[l] = i
	}
	k, d := len(labels), cfg.Buckets
	m := &Model{Version: cfg.Version, Labels: labels, Buckets: d, Seed: cfg.Seed,
		Bias: make([]float32, k), Weights: make([]float32, k*d)}
	features := make([]Features, len(examples))
	for i, e := range examples {
		features[i] = Extract(e.Text, d)
	}
	gradSq := make([]float64, k*d)
	biasSq := make([]float64, k)
	order := make([]int, len(examples))
	for i := range order {
		order[i] = i
	}
	rng := rand.New(rand.NewSource(cfg.Seed))
	scores := make([]float64, k)
	for epoch := 0; epoch < cfg.Epochs; epoch++ {
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		for _, i := range order {
			f := features[i]
			// Iterate features in a fixed order so float rounding is reproducible.
			keys := make([]uint32, 0, len(f))
			for key := range f {
				keys = append(keys, key)
			}
			sort.Slice(keys, func(a, b int) bool { return keys[a] < keys[b] })
			for c := 0; c < k; c++ {
				s := float64(m.Bias[c])
				for _, key := range keys {
					s += float64(m.Weights[c*d+int(key)] * f[key])
				}
				scores[c] = s
			}
			probs := softmax(scores)
			target := index[examples[i].Label]
			for c := 0; c < k; c++ {
				g := probs[c]
				if c == target {
					g--
				}
				biasSq[c] += g * g
				m.Bias[c] -= float32(cfg.LearningRate * g / (math.Sqrt(biasSq[c]) + 1e-8))
				for _, key := range keys {
					j := c*d + int(key)
					grad := g*float64(f[key]) + cfg.L2*float64(m.Weights[j])
					gradSq[j] += grad * grad
					m.Weights[j] -= float32(cfg.LearningRate * grad / (math.Sqrt(gradSq[j]) + 1e-8))
				}
			}
		}
	}
	return m
}

// ClassScore holds precision, recall and F1 for one label.
type ClassScore struct {
	Precision float64 `json:"precision"`
	Recall    float64 `json:"recall"`
	F1        float64 `json:"f1"`
	Support   int     `json:"support"`
}

type Evaluation struct {
	Examples int `json:"examples"`
	// FalseActivation is the share of ambient utterances predicted as a
	// command: it costs a needless "please repeat". MissedCommand is the
	// share of commands predicted as ambient: they are ignored.
	FalseActivation float64                   `json:"falseActivation"`
	MissedCommand   float64                   `json:"missedCommand"`
	Accuracy        float64                   `json:"accuracy"`
	MacroF1         float64                   `json:"macroF1"`
	PerLabel        map[string]ClassScore     `json:"perLabel"`
	Confusion       map[string]map[string]int `json:"confusion"`
	Errors          []Misclassified           `json:"errors,omitempty"`
}

type Misclassified struct {
	Text      string  `json:"text"`
	Want      string  `json:"want"`
	Got       string  `json:"got"`
	Certainty float64 `json:"certainty"`
}

// Evaluate scores a model on labelled examples.
func Evaluate(m *Model, examples []Example) Evaluation {
	ev := Evaluation{Examples: len(examples), PerLabel: map[string]ClassScore{}, Confusion: map[string]map[string]int{}}
	tp, fp, fn := map[string]int{}, map[string]int{}, map[string]int{}
	correct := 0
	writes := map[string]bool{"command": true}
	var chatter, activated, commands, missed int
	for _, e := range examples {
		p := m.Predict(e.Text)
		if e.Label == "ambient" {
			chatter++
			if writes[p.Label] {
				activated++
			}
		}
		if writes[e.Label] {
			commands++
			if p.Label == "ambient" {
				missed++
			}
		}
		if ev.Confusion[e.Label] == nil {
			ev.Confusion[e.Label] = map[string]int{}
		}
		ev.Confusion[e.Label][p.Label]++
		if p.Label == e.Label {
			correct++
			tp[e.Label]++
		} else {
			fp[p.Label]++
			fn[e.Label]++
			ev.Errors = append(ev.Errors, Misclassified{e.Text, e.Label, p.Label, p.Probability})
		}
	}
	if len(examples) > 0 {
		ev.Accuracy = float64(correct) / float64(len(examples))
	}
	if chatter > 0 {
		ev.FalseActivation = float64(activated) / float64(chatter)
	}
	if commands > 0 {
		ev.MissedCommand = float64(missed) / float64(commands)
	}
	var f1Sum float64
	for _, l := range m.Labels {
		s := ClassScore{Support: tp[l] + fn[l]}
		if tp[l]+fp[l] > 0 {
			s.Precision = float64(tp[l]) / float64(tp[l]+fp[l])
		}
		if s.Support > 0 {
			s.Recall = float64(tp[l]) / float64(s.Support)
		}
		if s.Precision+s.Recall > 0 {
			s.F1 = 2 * s.Precision * s.Recall / (s.Precision + s.Recall)
		}
		ev.PerLabel[l] = s
		f1Sum += s.F1
	}
	ev.MacroF1 = f1Sum / float64(len(m.Labels))
	sort.Slice(ev.Errors, func(i, j int) bool { return ev.Errors[i].Certainty > ev.Errors[j].Certainty })
	return ev
}
