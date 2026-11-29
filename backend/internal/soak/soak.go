// Package soak runs the real HTTP handler, service and SQLite store under a
// long scripted load with injected engine faults, then checks the
// properties a short test cannot show: no duplicate writes, no runaway
// retries, breakers that stop calls, and memory and goroutines that level
// off [BFR-SOAK-01–04].
package soak

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/speech/chain"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/telemetry"
	"pehli-saans/backend/internal/ward"
)

// Config sets the load.
type Config struct {
	Duration    time.Duration
	Workers     int           // simulated recording devices, one clinician each
	Think       time.Duration // mean pause between a worker's flows
	Seed        uint64
	Dir         string        // database directory; a temporary one when empty
	SampleEvery time.Duration // memory and goroutine sampling interval
	// Outage takes the primary recogniser down for OutageFor at the start
	// of every OutageEvery.
	OutageEvery, OutageFor time.Duration
	ErrorRate, SlowRate    float64 // random primary faults outside outages
	// ArchiveAfter moves finished proposals out of the snapshot after this
	// long (zero disables archiving in the run), for measuring BFR-NXT-08.
	ArchiveAfter time.Duration
	Progress     func(string)
}

// Default is the one-hour profile of BFR-SOAK-01.
func Default() Config {
	return Config{Duration: time.Hour, Workers: 6, Think: 250 * time.Millisecond, Seed: 1, SampleEvery: 15 * time.Second,
		OutageEvery: 5 * time.Minute, OutageFor: 45 * time.Second, ErrorRate: 0.05, SlowRate: 0.03}
}

// Check is one pass/fail property.
type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

// Sample is one periodic runtime measurement.
type Sample struct {
	AtSeconds  float64 `json:"atSeconds"`
	HeapMB     float64 `json:"heapMb"` // heap in use: live data plus in-flight requests
	LiveMB     float64 `json:"liveMb"` // allocated bytes after GC
	Goroutines int     `json:"goroutines"`
	DBMB       float64 `json:"dbMb"`
	Requests   int64   `json:"requests"`
}

// Report is the outcome of a run.
type Report struct {
	Config    Config                      `json:"-"`
	Started   time.Time                   `json:"started"`
	Elapsed   time.Duration               `json:"elapsed"`
	Requests  int64                       `json:"requests"`
	ByStatus  map[int]int64               `json:"byStatus"`
	Flows     map[string]int64            `json:"flows"`
	Latency   map[string][]float64        `json:"-"`
	Deciles   []map[string]float64        `json:"deciles"` // p95 ms per route class per tenth of the run
	Samples   []Sample                    `json:"samples"`
	Engine    map[string]map[string]int64 `json:"engine"`
	Confirmed int                         `json:"confirmedProposals"`
	Committed int                         `json:"committedObservations"`
	Checks    []Check                     `json:"checks"`
	// Snapshot is the stored ward state\'s size by section, in bytes.
	Snapshot  map[string]int `json:"snapshotBytes"`
	Counts    map[string]int `json:"snapshotCounts"`
	mu        sync.Mutex
	decileLat []map[string][]float64
}

// Passed reports whether every check passed.
func (r *Report) Passed() bool {
	for _, c := range r.Checks {
		if !c.Passed {
			return false
		}
	}
	return len(r.Checks) > 0
}

// engine is a recogniser with scheduled outages and random faults. It reads
// the transcript embedded in the fixture audio.
type engine struct {
	name                   string
	calls, ok, outageCalls atomic.Int64
	down                   func() bool
	errorRate, slowRate    float64
	rng                    *lockedRand
}

func (e *engine) Name() string      { return e.name }
func (e *engine) Model() string     { return "soak" }
func (e *engine) Locales() []string { return []string{"hi-IN", "en-IN"} }

func (e *engine) Transcribe(ctx context.Context, audio []byte, _, locale string) (speech.Transcription, error) {
	e.calls.Add(1)
	if e.down != nil && e.down() {
		e.outageCalls.Add(1)
		return speech.Transcription{}, fault.New(503, "ENGINE_DOWN", "injected outage")
	}
	if e.rng != nil {
		switch p := e.rng.Float64(); {
		case p < e.errorRate:
			return speech.Transcription{}, fault.New(502, "ENGINE_ERROR", "injected error")
		case p < e.errorRate+e.slowRate:
			select {
			case <-time.After(800 * time.Millisecond):
			case <-ctx.Done():
				return speech.Transcription{}, ctx.Err()
			}
		}
	}
	text := embedded(audio)
	if text == "" {
		text = "Bed 1 FHR 140" // stream audio carries no marker
	}
	e.ok.Add(1)
	c := 0.93
	return speech.Transcription{Transcript: text, Language: locale, Provider: e.name, Model: "soak", Confidence: &c}, nil
}

type tts struct{}

func (tts) Name() string      { return "soak-tts" }
func (tts) Model() string     { return "soak" }
func (tts) Locales() []string { return []string{"hi-IN", "en-IN"} }
func (tts) Synthesize(context.Context, string, string) ([]byte, error) {
	return speech.EncodeWAV(make([]int16, 1600), 16000), nil
}

const marker = "PSK1"

// clip is 0.5 s of near-silence whose first samples carry the transcript.
func clip(text string) []byte {
	samples := make([]int16, 8000)
	payload := append([]byte(marker), byte(len(text)))
	payload = append(payload, text...)
	for i := 0; i+1 < len(payload); i += 2 {
		samples[i/2] = int16(binary.LittleEndian.Uint16(payload[i:]))
	}
	if len(payload)%2 == 1 {
		samples[len(payload)/2] = int16(payload[len(payload)-1])
	}
	return speech.EncodeWAV(samples, 16000)
}

func embedded(wav []byte) string {
	if len(wav) < 49 || string(wav[44:48]) != marker {
		return ""
	}
	n := int(wav[48])
	if 49+n > len(wav) {
		return ""
	}
	return string(wav[49 : 49+n])
}

type lockedRand struct {
	mu sync.Mutex
	r  *rand.Rand
}

func (l *lockedRand) Float64() float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.r.Float64()
}

func (l *lockedRand) IntN(n int) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.r.IntN(n)
}

// Run executes a soak and returns its report. ctx cancellation ends the
// run early; the checks still run on what happened.
func Run(ctx context.Context, cfg Config) (*Report, error) {
	dir := cfg.Dir
	if dir == "" {
		tmp, err := os.MkdirTemp("", "pehli-soak-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		dir = tmp
	}
	dbPath := filepath.Join(dir, "soak.sqlite")
	store, err := sqlite.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer store.Close()

	start := time.Now()
	down := func() bool {
		return cfg.OutageEvery > 0 && time.Since(start)%cfg.OutageEvery < cfg.OutageFor
	}
	rng := &lockedRand{r: rand.New(rand.NewPCG(cfg.Seed, cfg.Seed^0x9e3779b97f4a7c15))}
	primary := &engine{name: "primary", down: down, errorRate: cfg.ErrorRate, slowRate: cfg.SlowRate, rng: rng}
	backup := &engine{name: "backup"}
	metrics := telemetry.New()
	voice := chain.New([]speech.Transcriber{primary, backup}, []speech.Synthesizer{tts{}}, metrics, time.Now)
	app := service.New(store, voice, nil).WithMetrics(metrics).WithProposalArchive(cfg.ArchiveAfter, max(cfg.ArchiveAfter/4, time.Second))

	var access []httpapi.Credential
	for i := range cfg.Workers {
		access = append(access, httpapi.Credential{Token: fmt.Sprintf("soak-token-%02d-0123456789abcdef", i),
			Actor: ward.Actor{ID: fmt.Sprintf("nurse-%02d", i), Initials: fmt.Sprintf("N%d", i), Role: "nurse"}})
	}
	server := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{Access: access, Metrics: metrics,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "soak"}))
	defer server.Close()

	runCtx, cancel := context.WithTimeout(ctx, cfg.Duration)
	defer cancel()
	sweepCtx, stopSweep := context.WithCancel(context.Background())
	sweepDone := make(chan struct{})
	go func() { app.RunSweeper(sweepCtx, 2*time.Second, func(error) {}); close(sweepDone) }()

	rep := &Report{Config: cfg, Started: start, ByStatus: map[int]int64{}, Flows: map[string]int64{},
		Latency: map[string][]float64{}, decileLat: make([]map[string][]float64, 10)}
	for i := range rep.decileLat {
		rep.decileLat[i] = map[string][]float64{}
	}
	ledger := &ledger{confirmed: map[string][]string{}}
	runtime.GC()
	baseGoroutines := runtime.NumGoroutine()

	var wg sync.WaitGroup
	for i := range cfg.Workers {
		w := &worker{id: i, base: server.URL, token: access[i].Token, rep: rep, ledger: ledger, cfg: cfg, start: start,
			rng: rand.New(rand.NewPCG(cfg.Seed+uint64(i)+1, 7)), client: &http.Client{Timeout: 30 * time.Second}}
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.loop(runCtx)
		}()
	}
	ticker := time.NewTicker(cfg.SampleEvery)
	sample := func() {
		// Two collections: sync.Pool keeps objects in a victim cache for one
		// GC (encoding/json pools its encode buffers), so a single GC would
		// count pooled scratch space as live data.
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		size := int64(0)
		for _, suffix := range []string{"", "-wal"} {
			if st, err := os.Stat(dbPath + suffix); err == nil {
				size += st.Size()
			}
		}
		rep.mu.Lock()
		rep.Samples = append(rep.Samples, Sample{AtSeconds: time.Since(start).Seconds(), HeapMB: float64(m.HeapInuse) / (1 << 20),
			LiveMB:     float64(m.HeapAlloc) / (1 << 20),
			Goroutines: runtime.NumGoroutine(), DBMB: float64(size) / (1 << 20), Requests: rep.Requests})
		rep.mu.Unlock()
		if cfg.Progress != nil {
			last := rep.Samples[len(rep.Samples)-1]
			cfg.Progress(fmt.Sprintf("%5.0fs requests=%d heap=%.1fMB goroutines=%d db=%.1fMB", last.AtSeconds, last.Requests,
				last.HeapMB, last.Goroutines, last.DBMB))
		}
	}
	sample()
loop:
	for {
		select {
		case <-runCtx.Done():
			break loop
		case <-ticker.C:
			sample()
		}
	}
	ticker.Stop()
	wg.Wait()
	stopSweep()
	<-sweepDone
	// Close waits for every in-flight handler, including those whose
	// clients abandoned them, so the last sample sees an idle server.
	server.Close()
	sample()
	rep.Elapsed = time.Since(start)

	state, err := store.Load(context.Background())
	if err != nil {
		return rep, err
	}
	rep.Engine = map[string]map[string]int64{}
	for _, e := range []*engine{primary, backup} {
		rep.Engine[e.name] = map[string]int64{"calls": e.calls.Load(), "ok": e.ok.Load(), "duringOutage": e.outageCalls.Load()}
	}
	rep.Snapshot, rep.Counts = composition(state)
	rep.check(state, ledger, primary, backup, baseGoroutines)
	return rep, nil
}

// ledger is what clients were told: confirmed proposal → observation IDs.
type ledger struct {
	mu        sync.Mutex
	confirmed map[string][]string
	// voiceKeys counts distinct /voice/command idempotency keys sent.
	voiceKeys atomic.Int64
	// outageCommands counts voice commands first sent during an outage.
	outageCommands atomic.Int64
}

func (l *ledger) add(proposal string, observations []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if prev, ok := l.confirmed[proposal]; ok {
		if strings.Join(prev, ",") != strings.Join(observations, ",") {
			return fmt.Errorf("proposal %s confirmed twice with different observations", proposal)
		}
		return nil
	}
	l.confirmed[proposal] = observations
	return nil
}

func (r *Report) observe(class string, status int, elapsed time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Requests++
	r.ByStatus[status]++
	ms := float64(elapsed.Microseconds()) / 1000
	r.Latency[class] = append(r.Latency[class], ms)
	d := min(9, int(10*time.Since(r.Started).Seconds()/r.Config.Duration.Seconds()))
	r.decileLat[d][class] = append(r.decileLat[d][class], ms)
}

func (r *Report) flow(name string) {
	r.mu.Lock()
	r.Flows[name]++
	r.mu.Unlock()
}

// Percentile returns the p-th percentile of values.
func Percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	s := append([]float64(nil), values...)
	sort.Float64s(s)
	i := int(p / 100 * float64(len(s)-1))
	return s[i]
}

func (r *Report) check(state *ward.State, l *ledger, primary, backup *engine, baseGoroutines int) {
	add := func(name string, passed bool, format string, args ...any) {
		r.Checks = append(r.Checks, Check{name, passed, fmt.Sprintf(format, args...)})
	}
	var server5xx int64
	for status, n := range r.ByStatus {
		if status >= 500 {
			server5xx += n
		}
	}
	add("no server errors", server5xx == 0, "%d responses with status ≥ 500 out of %d", server5xx, r.Requests)

	byProposal := map[string][]string{}
	for _, o := range state.Observations {
		if o.ProposalID != "" {
			byProposal[o.ProposalID] = append(byProposal[o.ProposalID], o.ID)
		}
	}
	r.Confirmed, r.Committed = len(l.confirmed), len(state.Observations)
	var missing, extra, mismatched int
	for p, ids := range l.confirmed {
		got := byProposal[p]
		sort.Strings(got)
		want := append([]string(nil), ids...)
		sort.Strings(want)
		switch {
		case len(got) == 0:
			missing++
		case strings.Join(got, ",") != strings.Join(want, ","):
			mismatched++
		}
	}
	for p := range byProposal {
		if _, ok := l.confirmed[p]; !ok {
			extra++
		}
	}
	add("no duplicate or lost writes", missing == 0 && extra == 0 && mismatched == 0,
		"%d confirmed proposals; %d committed without the client knowing, %d acknowledged but missing, %d with different observations",
		len(l.confirmed), extra, missing, mismatched)

	// Each distinct voice command may try each engine once; replays must
	// not reach an engine at all.
	keys := l.voiceKeys.Load()
	calls := primary.calls.Load() + backup.calls.Load()
	add("no runaway recogniser retries", calls <= 2*keys && primary.ok.Load()+backup.ok.Load() <= keys,
		"%d engine calls and %d successful transcriptions for %d distinct utterances (voice commands and streamed; bound: 2 calls, 1 success each)",
		calls, primary.ok.Load()+backup.ok.Load(), keys)

	if r.Config.OutageEvery > 0 {
		outages := int64(r.Elapsed/r.Config.OutageEvery) + 1
		probes := int64(r.Config.OutageFor/(30*time.Second)) + 1
		bound := outages * (3 + probes)
		add("breaker stops calls to a failed engine", primary.outageCalls.Load() <= bound,
			"%d calls reached the primary during %d outages while %d voice commands were sent in them (bound %d: 3 failures to open plus one probe per 30 s)",
			primary.outageCalls.Load(), outages, l.outageCommands.Load(), bound)
	}

	first, last := r.Samples[0], r.Samples[len(r.Samples)-1]
	add("no memory leak", last.LiveMB <= first.LiveMB+16,
		"live heap after GC: %.1f MB before the load, %.1f MB after it stopped and every handler returned (peak heap in use under load: %.1f MB)",
		first.LiveMB, last.LiveMB, peakHeap(r.Samples))
	final := r.Samples[len(r.Samples)-1].Goroutines
	add("goroutines return to baseline", final <= baseGoroutines+8,
		"%d goroutines before the load, %d after it stopped", baseGoroutines, final)

	for d := range r.decileLat {
		row := map[string]float64{}
		for class, v := range r.decileLat[d] {
			row[class] = Percentile(v, 95)
		}
		r.Deciles = append(r.Deciles, row)
	}
}

// composition measures what the ward snapshot, decoded and re-encoded on
// every request, is made of.
func composition(s *ward.State) (map[string]int, map[string]int) {
	size := func(v any) int {
		b, _ := json.Marshal(v)
		return len(b)
	}
	terminal := 0
	for _, p := range s.Proposals {
		if p.Status != "pending" {
			terminal++
		}
	}
	bytes := map[string]int{"total": size(s), "observations": size(s.Observations), "proposals": size(s.Proposals),
		"audit": size(s.Audit), "alerts": size(s.Alerts)}
	counts := map[string]int{"observations": len(s.Observations), "proposals": len(s.Proposals),
		"terminalProposals": terminal, "audit": len(s.Audit), "alerts": len(s.Alerts)}
	return bytes, counts
}

func peakHeap(s []Sample) float64 {
	peak := 0.0
	for _, x := range s {
		peak = max(peak, x.HeapMB)
	}
	return peak
}

var errAbandoned = errors.New("abandoned")
