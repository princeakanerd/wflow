// Package stream implements continuous recognition: server-side voice
// activity detection over PCM frames and the streaming session protocol
// [BFR-STR-01–06].
package stream

import "math"

// VADConfig tunes segmentation. Durations are in milliseconds.
type VADConfig struct {
	SampleRate     int
	FrameMs        int     // analysis frame
	StartMs        int     // sustained energy needed to open a segment
	EndSilenceMs   int     // silence that closes a segment
	PreRollMs      int     // audio kept from before the start
	TailMs         int     // trailing silence kept after the end
	MinSpeechMs    int     // shorter segments are dropped as clicks or coughs
	MaxUtteranceMs int     // a segment is cut at this length
	ThresholdRatio float64 // speech threshold relative to the noise floor
	MinThreshold   float64 // absolute RMS floor for the threshold (int16 units)
}

// DefaultVAD returns the configuration documented in BFR-STR-03.
func DefaultVAD(rate int) VADConfig {
	return VADConfig{SampleRate: rate, FrameMs: 20, StartMs: 60, EndSilenceMs: 700, PreRollMs: 300, TailMs: 200,
		MinSpeechMs: 300, MaxUtteranceMs: 15000, ThresholdRatio: 3, MinThreshold: 150}
}

// Segment is one detected utterance.
type Segment struct {
	Samples  []int16
	StartMs  int64
	EndMs    int64
	SpeechMs int
	// Cut is true when the segment hit MaxUtteranceMs while speech went on.
	Cut bool
}

// Event kinds.
const (
	SpeechStart = "speech_start"
	SpeechEnd   = "speech_end"
	Dropped     = "dropped"
)

// VADEvent reports a segment boundary.
type VADEvent struct {
	Kind    string
	AtMs    int64
	Segment *Segment // for SpeechEnd and Dropped
}

// VAD segments a stream of samples. It is not safe for concurrent use.
type VAD struct {
	cfg                                VADConfig
	frame                              int
	startFrames, endFrames, tailFrames int
	maxSamples                         int
	pending                            []int16
	pos                                int64 // samples consumed
	floor                              float64
	started                            bool
	inSpeech                           bool
	preroll                            [][]int16
	prerollCap                         int
	candidate                          [][]int16
	seg                                []int16
	segStart                           int64
	speechFrames, below                int
	endThreshold                       float64
}

func NewVAD(cfg VADConfig) *VAD {
	frame := cfg.SampleRate * cfg.FrameMs / 1000
	per := func(ms int) int { return max(1, ms/cfg.FrameMs) }
	return &VAD{cfg: cfg, frame: frame, startFrames: per(cfg.StartMs), endFrames: per(cfg.EndSilenceMs),
		tailFrames: cfg.TailMs / cfg.FrameMs, prerollCap: cfg.PreRollMs / cfg.FrameMs,
		maxSamples: cfg.SampleRate * cfg.MaxUtteranceMs / 1000}
}

func (v *VAD) ms(samples int64) int64 { return samples * 1000 / int64(v.cfg.SampleRate) }

// InSpeech reports whether a segment is open.
func (v *VAD) InSpeech() bool { return v.inSpeech }

// Current returns a copy of the open segment so far, or nil.
func (v *VAD) Current() []int16 {
	if !v.inSpeech {
		return nil
	}
	return append([]int16(nil), v.seg...)
}

// SpeechMs is the voiced duration of the open segment.
func (v *VAD) SpeechMs() int { return v.speechFrames * v.cfg.FrameMs }

// NoiseFloor is the current noise estimate in int16 RMS units.
func (v *VAD) NoiseFloor() float64 { return v.floor }

// Write consumes samples and returns any boundaries they complete.
func (v *VAD) Write(samples []int16) []VADEvent {
	var events []VADEvent
	v.pending = append(v.pending, samples...)
	for len(v.pending) >= v.frame {
		frame := append([]int16(nil), v.pending[:v.frame]...)
		v.pending = v.pending[v.frame:]
		events = append(events, v.process(frame)...)
	}
	return events
}

// Flush closes an open segment at end of stream.
func (v *VAD) Flush() []VADEvent {
	if !v.inSpeech {
		return nil
	}
	if len(v.pending) > 0 {
		v.seg = append(v.seg, v.pending...)
		v.pos += int64(len(v.pending))
		v.pending = nil
	}
	return []VADEvent{v.finish(false)}
}

func rms(frame []int16) float64 {
	var sum float64
	for _, s := range frame {
		f := float64(s)
		sum += f * f
	}
	return math.Sqrt(sum / float64(len(frame)))
}

func (v *VAD) threshold() float64 { return max(v.floor*v.cfg.ThresholdRatio, v.cfg.MinThreshold) }

func (v *VAD) process(frame []int16) []VADEvent {
	energy := rms(frame)
	v.pos += int64(len(frame))
	if !v.started {
		v.started = true
		v.floor = energy
	}
	if !v.inSpeech {
		if energy > v.threshold() {
			v.candidate = append(v.candidate, frame)
			if len(v.candidate) < v.startFrames {
				return nil
			}
			return []VADEvent{v.open()}
		}
		v.track(energy, 0.2, 0.01)
		v.preroll = append(v.preroll, v.candidate...)
		v.preroll = append(v.preroll, frame)
		v.candidate = nil
		if over := len(v.preroll) - v.prerollCap; over > 0 {
			v.preroll = v.preroll[over:]
		}
		return nil
	}
	// A very slow rise during speech lets persistent new noise (a fan
	// switched on) be absorbed instead of producing endless segments.
	v.track(energy, 0.2, 0.0005)
	v.seg = append(v.seg, frame...)
	if energy > v.endThreshold {
		v.below = 0
		v.speechFrames++
	} else {
		v.below++
	}
	switch {
	case v.below >= v.endFrames:
		drop := (v.below - v.tailFrames) * v.frame
		v.seg = v.seg[:len(v.seg)-drop]
		return []VADEvent{v.finish(false)}
	case len(v.seg) >= v.maxSamples:
		end := v.finish(true)
		if v.below == 0 {
			// Speech continues: open the next segment immediately.
			v.inSpeech, v.seg, v.segStart, v.speechFrames = true, nil, v.pos, 0
			return []VADEvent{end, {Kind: SpeechStart, AtMs: v.ms(v.pos)}}
		}
		return []VADEvent{end}
	}
	return nil
}

// track moves the floor quickly down and slowly up.
func (v *VAD) track(energy, fall, rise float64) {
	rate := rise
	if energy < v.floor {
		rate = fall
	}
	v.floor += rate * (energy - v.floor)
}

func (v *VAD) open() VADEvent {
	v.inSpeech = true
	v.endThreshold = v.threshold() * 0.7 // hysteresis: harder to end than to start
	v.seg = nil
	for _, f := range v.preroll {
		v.seg = append(v.seg, f...)
	}
	for _, f := range v.candidate {
		v.seg = append(v.seg, f...)
	}
	v.speechFrames = len(v.candidate)
	v.segStart = v.pos - int64(len(v.seg))
	v.preroll, v.candidate, v.below = nil, nil, 0
	return VADEvent{Kind: SpeechStart, AtMs: v.ms(v.segStart)}
}

func (v *VAD) finish(cut bool) VADEvent {
	seg := &Segment{Samples: v.seg, StartMs: v.ms(v.segStart), EndMs: v.ms(v.segStart + int64(len(v.seg))),
		SpeechMs: v.SpeechMs(), Cut: cut}
	v.inSpeech, v.seg, v.below = false, nil, 0
	kind := SpeechEnd
	if seg.SpeechMs < v.cfg.MinSpeechMs {
		kind = Dropped
	}
	return VADEvent{Kind: kind, AtMs: seg.EndMs, Segment: seg}
}
