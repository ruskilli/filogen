// Package dsp holds the low-level building blocks of the engine: sample rate
// and math helpers, band-limited oscillators (polyBLEP), the ADSR envelope,
// the TPT state-variable filter, noise, the FFT and delay-line helpers. It
// has no dependencies inside filogen.
package dsp

import "math"

// SampleRate is the fixed output sample rate in Hz.
const SampleRate = 44100

// Clamp limits v to [lo, hi]. NaN maps to lo.
func Clamp(v, lo, hi float64) float64 {
	if v != v || v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// MidiToFreq converts a MIDI note number to Hz.
func MidiToFreq(note float64) float64 {
	return 440 * math.Exp2((note-69)/12)
}

// DecayCoef returns the per-sample multiplier that decays a value by 40 dB
// over the given time in seconds.
func DecayCoef(seconds float64) float64 {
	if seconds < 1e-4 {
		seconds = 1e-4
	}
	return math.Exp(-4.6 / (seconds * SampleRate))
}

// Wrap folds a phase that advanced by less than one cycle back into [0,1).
func Wrap(p float64) float64 {
	if p >= 1 {
		return p - 1
	}
	return p
}
