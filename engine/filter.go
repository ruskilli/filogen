package engine

import "math"

// SVF is a trapezoidal-integrated state-variable filter (Cytomic/Simper).
// It is unconditionally stable for any cutoff and resonance within the
// clamped ranges used by Set. The zero value is not usable; call Set first.
type SVF struct {
	ic1, ic2   float64
	a1, a2, a3 float64
	k          float64
}

// Set configures cutoff (Hz) and resonance in [0,1]. Resonance 0 is a
// Butterworth-like response; 1 is strongly resonant but never self-oscillates.
func (f *SVF) Set(cutoff, res float64) { f.SetAt(cutoff, res, SampleRate) }

// SetAt is Set for an explicit sample rate.
func (f *SVF) SetAt(cutoff, res, sampleRate float64) {
	cutoff = clamp(cutoff, 20, 0.45*sampleRate)
	res = clamp(res, 0, 1)
	g := math.Tan(math.Pi * cutoff / sampleRate)
	f.k = 1.4 - 1.25*res
	f.a1 = 1 / (1 + g*(g+f.k))
	f.a2 = g * f.a1
	f.a3 = g * f.a2
}

// Process filters one sample and returns the low-pass, band-pass and
// high-pass outputs.
func (f *SVF) Process(x float64) (lp, bp, hp float64) {
	if x-x != 0 { // NaN or Inf
		x = 0
	}
	v3 := x - f.ic2
	v1 := f.a1*f.ic1 + f.a2*v3
	v2 := f.ic2 + f.a2*f.ic1 + f.a3*v3
	f.ic1 = 2*v1 - f.ic1
	f.ic2 = 2*v2 - f.ic2
	return v2, v1, x - f.k*v1 - v2
}

// Reset clears the filter state.
func (f *SVF) Reset() { f.ic1, f.ic2 = 0, 0 }
