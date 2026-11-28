package stream

import (
	"math"
	"math/rand/v2"
	"testing"
)

const rate = 16000

type signal struct {
	r       *rand.Rand
	samples []int16
}

func newSignal() *signal { return &signal{r: rand.New(rand.NewPCG(1, 2))} }

// noise appends white noise of the given RMS.
func (s *signal) noise(ms int, level float64) *signal {
	for range rate * ms / 1000 {
		s.samples = append(s.samples, int16(s.r.NormFloat64()*level))
	}
	return s
}

// voice appends a 220 Hz tone with a 4 Hz syllable envelope over noise.
func (s *signal) voice(ms int, amp, noise float64) *signal {
	for i := range rate * ms / 1000 {
		t := float64(i) / rate
		env := 0.6 + 0.4*math.Sin(2*math.Pi*4*t)
		v := amp*env*math.Sin(2*math.Pi*220*t) + s.r.NormFloat64()*noise
		s.samples = append(s.samples, int16(max(-32767, min(32767, v))))
	}
	return s
}

func run(v *VAD, samples []int16, chunk int) []VADEvent {
	var events []VADEvent
	for len(samples) > 0 {
		n := min(chunk, len(samples))
		events = append(events, v.Write(samples[:n])...)
		samples = samples[n:]
	}
	return append(events, v.Flush()...)
}

func kinds(events []VADEvent) []string {
	out := []string{}
	for _, e := range events {
		out = append(out, e.Kind)
	}
	return out
}

func TestVADFindsTwoUtterancesInQuietRoom(t *testing.T) {
	s := newSignal().noise(1000, 30).voice(1200, 4000, 30).noise(1000, 30).voice(800, 4000, 30).noise(1000, 30)
	// Odd chunk sizes exercise the partial-frame buffer.
	events := run(NewVAD(DefaultVAD(rate)), s.samples, 333)
	got := kinds(events)
	want := []string{SpeechStart, SpeechEnd, SpeechStart, SpeechEnd}
	if len(got) != len(want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	first := events[1].Segment
	// Starts within pre-roll (300 ms) of the true onset at 1000 ms and
	// keeps at most the 200 ms tail after the offset at 2200 ms.
	if first.StartMs < 650 || first.StartMs > 1000 || first.EndMs < 2200 || first.EndMs > 2450 {
		t.Fatalf("first segment %d–%d ms", first.StartMs, first.EndMs)
	}
	if first.SpeechMs < 1000 {
		t.Fatalf("voiced duration %d ms", first.SpeechMs)
	}
}

func TestVADDropsClicksAndCutsLongSpeech(t *testing.T) {
	click := newSignal().noise(1000, 30).voice(120, 8000, 30).noise(1500, 30)
	if got := kinds(run(NewVAD(DefaultVAD(rate)), click.samples, 320)); len(got) != 2 || got[1] != Dropped {
		t.Fatalf("click: %v", got)
	}
	long := newSignal().noise(500, 30).voice(32000, 4000, 30).noise(1500, 30)
	events := run(NewVAD(DefaultVAD(rate)), long.samples, 320)
	cuts := 0
	for _, e := range events {
		if e.Segment != nil && e.Segment.Cut {
			cuts++
			if ms := len(e.Segment.Samples) * 1000 / rate; ms > 15000 {
				t.Fatalf("segment of %d ms exceeds the cap", ms)
			}
		}
	}
	if cuts != 2 {
		t.Fatalf("32 s of speech should be cut twice, got %d: %v", cuts, kinds(events))
	}
}

func TestVADAdaptsToNoisyRoom(t *testing.T) {
	// 15 dB SNR: noise RMS 400, voice RMS ≈ 2250.
	s := newSignal().noise(2000, 400).voice(1500, 3600, 400).noise(2000, 400)
	v := NewVAD(DefaultVAD(rate))
	got := kinds(run(v, s.samples, 320))
	if len(got) != 2 || got[0] != SpeechStart || got[1] != SpeechEnd {
		t.Fatalf("noisy room: %v", got)
	}
	if f := v.NoiseFloor(); f < 300 || f > 600 {
		t.Fatalf("noise floor %f, want near 400", f)
	}
	// Steady noise alone never opens a segment.
	if got := kinds(run(NewVAD(DefaultVAD(rate)), newSignal().noise(10000, 400).samples, 320)); len(got) != 0 {
		t.Fatalf("noise produced %v", got)
	}
}
