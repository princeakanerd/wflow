// Package nlu contains a small, trained utterance classifier that tells
// labour-room commands apart from ambient conversation [CMD-004].
//
// The classifier decides only how to respond when the deterministic grammar
// cannot parse an utterance: stay silent (chatter), answer a read-only query,
// or ask the nurse to repeat. It never produces, changes or confirms a
// clinical value [NLP-004].
package nlu

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Features maps hashed feature indices to values (L2-normalised counts).
type Features map[uint32]float32

// Extract builds character n-gram (2–4) and word uni/bigram features. Digit
// runs collapse to '#' so the model learns structure, never specific values.
func Extract(text string, buckets int) Features {
	text = norm.NFKC.String(strings.ToLower(text))
	var b strings.Builder
	lastDigit := false
	for _, r := range text {
		switch {
		case unicode.IsDigit(r):
			if !lastDigit {
				b.WriteRune('#')
			}
			lastDigit = true
			continue
		case unicode.IsLetter(r) || unicode.IsMark(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
		lastDigit = false
	}
	words := strings.Fields(b.String())
	f := Features{}
	if len(words) == 0 {
		return f
	}
	add := func(kind, s string) {
		h := fnv.New32a()
		h.Write([]byte(kind))
		h.Write([]byte(s))
		f[h.Sum32()%uint32(buckets)]++
	}
	padded := []rune(" " + strings.Join(words, " ") + " ")
	for n := 2; n <= 4; n++ {
		for i := 0; i+n <= len(padded); i++ {
			add("c", string(padded[i:i+n]))
		}
	}
	for i, w := range words {
		add("w", w)
		if i+1 < len(words) {
			add("b", w+" "+words[i+1])
		}
	}
	var norm2 float64
	for _, v := range f {
		norm2 += float64(v * v)
	}
	if norm2 > 0 {
		inv := float32(1 / math.Sqrt(norm2))
		for k, v := range f {
			f[k] = v * inv
		}
	}
	return f
}

// Model is a multinomial logistic regression over hashed features.
type Model struct {
	Version string    `json:"version"`
	Labels  []string  `json:"labels"`
	Buckets int       `json:"buckets"`
	Seed    int64     `json:"seed"`
	Metrics any       `json:"metrics,omitempty"`
	Bias    []float32 `json:"bias"`
	Weights []float32 `json:"-"` // label-major: Weights[label*Buckets+feature]
}

// Prediction is a label with its probability.
type Prediction struct {
	Label        string             `json:"label"`
	Probability  float64            `json:"probability"`
	ModelVersion string             `json:"modelVersion"`
	All          map[string]float64 `json:"-"`
}

func (m *Model) Predict(text string) Prediction {
	f := Extract(text, m.Buckets)
	scores := make([]float64, len(m.Labels))
	for c := range m.Labels {
		s := float64(m.Bias[c])
		row := m.Weights[c*m.Buckets : (c+1)*m.Buckets]
		for k, v := range f {
			s += float64(row[k] * v)
		}
		scores[c] = s
	}
	probs := softmax(scores)
	best := 0
	all := make(map[string]float64, len(m.Labels))
	for c, p := range probs {
		all[m.Labels[c]] = p
		if p > probs[best] {
			best = c
		}
	}
	return Prediction{Label: m.Labels[best], Probability: probs[best], ModelVersion: m.Version, All: all}
}

func softmax(scores []float64) []float64 {
	maxScore := math.Inf(-1)
	for _, s := range scores {
		maxScore = math.Max(maxScore, s)
	}
	out := make([]float64, len(scores))
	var sum float64
	for i, s := range scores {
		out[i] = math.Exp(s - maxScore)
		sum += out[i]
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}

// Encode writes the weights as little-endian float32 and the metadata as JSON.
func (m *Model) Encode() (weights, meta []byte, err error) {
	var buf bytes.Buffer
	if err = binary.Write(&buf, binary.LittleEndian, m.Weights); err != nil {
		return nil, nil, err
	}
	meta, err = json.MarshalIndent(m, "", "  ")
	return buf.Bytes(), meta, err
}

// Decode restores a model written by Encode.
func Decode(weights, meta []byte) (*Model, error) {
	m := &Model{}
	if err := json.Unmarshal(meta, m); err != nil {
		return nil, err
	}
	if m.Buckets <= 0 || len(m.Labels) == 0 || len(m.Bias) != len(m.Labels) ||
		len(weights) != 4*m.Buckets*len(m.Labels) {
		return nil, fmt.Errorf("model shape does not match its metadata")
	}
	m.Weights = make([]float32, m.Buckets*len(m.Labels))
	if err := binary.Read(bytes.NewReader(weights), binary.LittleEndian, m.Weights); err != nil {
		return nil, err
	}
	return m, nil
}

//go:embed model/intent.bin
var embeddedWeights []byte

//go:embed model/intent.json
var embeddedMeta []byte

var (
	loadOnce sync.Once
	loaded   *Model
	loadErr  error
)

// Default returns the embedded, trained model.
func Default() (*Model, error) {
	loadOnce.Do(func() {
		if len(embeddedWeights) == 0 {
			loadErr = errors.New("no embedded intent model; run make train")
			return
		}
		loaded, loadErr = Decode(embeddedWeights, embeddedMeta)
	})
	return loaded, loadErr
}
