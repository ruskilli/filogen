package dsp

import "math"

// RingDelay is a preallocated power-of-two delay buffer shared by the
// modulation and delay effects. Read first, then write, once per sample.
type RingDelay struct {
	buf  []float64
	mask int
	pos  int
}

// NewRingDelay returns a buffer able to delay by at least maxSamples.
func NewRingDelay(maxSamples int) RingDelay {
	n := 8
	for n < maxSamples+4 {
		n <<= 1
	}
	return RingDelay{buf: make([]float64, n), mask: n - 1}
}

// Reset clears the buffer.
func (d *RingDelay) Reset() {
	clear(d.buf)
	d.pos = 0
}

// Read returns the sample written delay samples ago (linear interpolation).
// delay is clamped to [1, len-2]; a delay of exactly 1 is the previous write.
func (d *RingDelay) Read(delay float64) float64 {
	delay = Clamp(delay, 1, float64(len(d.buf)-2))
	rp := float64(d.pos) - delay
	if rp < 0 {
		rp += float64(len(d.buf))
	}
	i := int(rp)
	frac := rp - float64(i)
	a := d.buf[i&d.mask]
	b := d.buf[(i+1)&d.mask]
	return a + (b-a)*frac
}

// Write stores x and advances.
func (d *RingDelay) Write(x float64) {
	d.buf[d.pos] = x
	d.pos = (d.pos + 1) & d.mask
}

// Finite replaces NaN and Inf by 0.
func Finite(x float64) float64 {
	if x-x != 0 {
		return 0
	}
	return x
}

// FlushDenormal zeroes values too small to matter so feedback tails reach
// exact silence instead of crawling through denormals.
func FlushDenormal(x float64) float64 {
	if x < 1e-18 && x > -1e-18 {
		return 0
	}
	return x
}

// LFOSin is a sine of a phase measured in cycles.
func LFOSin(phase float64) float64 { return math.Sin(2 * math.Pi * phase) }
