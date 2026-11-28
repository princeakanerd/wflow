// Package telemetry records operational counters and latency histograms and
// renders them in the Prometheus text exposition format. It never stores
// clinical payloads: label values must be route patterns, codes or provider
// names, never transcripts, names or measurements.
package telemetry

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"sync"
)

// Default latency buckets in seconds, covering local commands to slow
// cloud speech recognition.
var defaultBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}

type series struct {
	labels  string
	count   uint64
	sum     float64
	buckets []uint64 // cumulative counts are computed at render time
}

type family struct {
	kind   string // counter or histogram
	help   string
	series map[string]*series
}

// Registry is safe for concurrent use. A nil *Registry is a valid no-op so
// packages can record metrics without checking whether telemetry is wired.
type Registry struct {
	mu       sync.Mutex
	families map[string]*family
}

func New() *Registry { return &Registry{families: map[string]*family{}} }

func labelString(pairs []string) string {
	if len(pairs)%2 != 0 {
		pairs = append(pairs, "")
	}
	type kv struct{ k, v string }
	items := make([]kv, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		items = append(items, kv{pairs[i], pairs[i+1]})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].k < items[j].k })
	parts := make([]string, len(items))
	for i, item := range items {
		value := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(item.v)
		parts[i] = fmt.Sprintf(`%s="%s"`, item.k, value)
	}
	return strings.Join(parts, ",")
}

func (r *Registry) get(name, kind, help string, labels []string) *series {
	f, ok := r.families[name]
	if !ok {
		f = &family{kind: kind, help: help, series: map[string]*series{}}
		r.families[name] = f
	}
	key := labelString(labels)
	s, ok := f.series[key]
	if !ok {
		s = &series{labels: key}
		if kind == "histogram" {
			s.buckets = make([]uint64, len(defaultBuckets))
		}
		f.series[key] = s
	}
	return s
}

// Add increases a counter. Labels are alternating key, value pairs.
func (r *Registry) Add(name, help string, delta float64, labels ...string) {
	if r == nil || delta < 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.get(name, "counter", help, labels)
	s.sum += delta
}

// Gauge moves a gauge up or down by delta.
func (r *Registry) Gauge(name, help string, delta float64, labels ...string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.get(name, "gauge", help, labels).sum += delta
}

func (r *Registry) Inc(name, help string, labels ...string) { r.Add(name, help, 1, labels...) }

// Observe records one latency sample in seconds.
func (r *Registry) Observe(name, help string, seconds float64, labels ...string) {
	if r == nil || math.IsNaN(seconds) || seconds < 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.get(name, "histogram", help, labels)
	s.count++
	s.sum += seconds
	for i, upper := range defaultBuckets {
		if seconds <= upper {
			s.buckets[i]++
			break
		}
	}
}

// Value returns a counter's current value, or a histogram's sample count.
func (r *Registry) Value(name string, labels ...string) float64 {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.families[name]
	if !ok {
		return 0
	}
	s, ok := f.series[labelString(labels)]
	if !ok {
		return 0
	}
	if f.kind == "histogram" {
		return float64(s.count)
	}
	return s.sum
}

func braces(labels string, extra string) string {
	switch {
	case labels == "" && extra == "":
		return ""
	case labels == "":
		return "{" + extra + "}"
	case extra == "":
		return "{" + labels + "}"
	default:
		return "{" + labels + "," + extra + "}"
	}
}

func number(v float64) string {
	if math.IsInf(v, 1) {
		return "+Inf"
	}
	return fmt.Sprintf("%g", v)
}

// Write renders every metric in a stable order.
func (r *Registry) Write(w io.Writer) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(r.families))
	for name := range r.families {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		f := r.families[name]
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", name, f.help, name, f.kind)
		keys := make([]string, 0, len(f.series))
		for key := range f.series {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			s := f.series[key]
			if f.kind == "counter" || f.kind == "gauge" {
				fmt.Fprintf(&b, "%s%s %s\n", name, braces(s.labels, ""), number(s.sum))
				continue
			}
			var cumulative uint64
			for i, upper := range defaultBuckets {
				cumulative += s.buckets[i]
				fmt.Fprintf(&b, "%s_bucket%s %d\n", name, braces(s.labels, `le="`+number(upper)+`"`), cumulative)
			}
			fmt.Fprintf(&b, "%s_bucket%s %d\n", name, braces(s.labels, `le="+Inf"`), s.count)
			fmt.Fprintf(&b, "%s_sum%s %s\n%s_count%s %d\n", name, braces(s.labels, ""), number(s.sum),
				name, braces(s.labels, ""), s.count)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
