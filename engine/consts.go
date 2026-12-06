package engine

import "math"

const (
	// SampleRate is the fixed output sample rate in Hz.
	SampleRate = 44100
	// StepsPerBar is the number of 16th-note steps in one bar.
	StepsPerBar = 16
	// BarsPerLoop is the length of the chord progression in bars.
	BarsPerLoop = 4
	// TempoMin and TempoMax are the tempo range of the engine and the UI, in BPM.
	TempoMin = 45
	TempoMax = 300
	// Channels is the output channel count (stereo).
	Channels = 2
	// SwingMax is the largest swing amount (the knob runs 0..1).
	SwingMax = 1
	// BytesPerFrame is the size of one interleaved stereo float32 frame.
	BytesPerFrame = 8
)

// clamp limits v to [lo, hi]. NaN maps to lo.
func clamp(v, lo, hi float64) float64 {
	if v != v || v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// midiToFreq converts a MIDI note number to Hz.
func midiToFreq(note float64) float64 {
	return 440 * math.Exp2((note-69)/12)
}

// decayCoef returns the per-sample multiplier that decays a value by 40 dB
// over the given time in seconds.
func decayCoef(seconds float64) float64 {
	if seconds < 1e-4 {
		seconds = 1e-4
	}
	return math.Exp(-4.6 / (seconds * SampleRate))
}
