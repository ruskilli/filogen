package engine

import "math"

// FFT is a preallocated radix-2 real-input spectrum analyser: Hann window,
// in-place iterative complex FFT, magnitudes in dBFS. A plan is not safe for
// concurrent use, but Spectrum itself never allocates.
type FFT struct {
	n        int
	rev      []int
	cos, sin []float64 // twiddles for k = 0..n/2-1
	win      []float64
	re, im   []float64
	norm     float64 // 2 / sum(window): a full-scale sine at a bin centre reads 1.0
}

// NewFFT builds a plan for n points; n must be a power of two >= 4.
func NewFFT(n int) *FFT {
	if n < 4 || n&(n-1) != 0 {
		panic("engine: FFT size must be a power of two >= 4")
	}
	f := &FFT{
		n: n, rev: make([]int, n), cos: make([]float64, n/2), sin: make([]float64, n/2),
		win: make([]float64, n), re: make([]float64, n), im: make([]float64, n),
	}
	bits := 0
	for 1<<bits < n {
		bits++
	}
	for i := range f.rev {
		r := 0
		for b := 0; b < bits; b++ {
			if i&(1<<b) != 0 {
				r |= 1 << (bits - 1 - b)
			}
		}
		f.rev[i] = r
	}
	for k := range f.cos {
		a := -2 * math.Pi * float64(k) / float64(n)
		f.cos[k], f.sin[k] = math.Cos(a), math.Sin(a)
	}
	sum := 0.0
	for i := range f.win {
		f.win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n)) // periodic Hann
		sum += f.win[i]
	}
	f.norm = 2 / sum
	return f
}

// Size is the number of input samples consumed per Spectrum call.
func (f *FFT) Size() int { return f.n }

// Bins is the number of output magnitudes (n/2).
func (f *FFT) Bins() int { return f.n / 2 }

// BinHz returns the centre frequency of bin k at the given sample rate.
func (f *FFT) BinHz(k int, sampleRate float64) float64 {
	return float64(k) * sampleRate / float64(f.n)
}

// Spectrum windows the first Size samples of in (zero padded when shorter)
// and writes Bins dBFS magnitudes to out (-200 for silence).
func (f *FFT) Spectrum(in []float32, out []float64) {
	for i := 0; i < f.n; i++ {
		x := 0.0
		if i < len(in) {
			x = float64(in[i])
		}
		f.re[f.rev[i]] = x * f.win[i]
		f.im[f.rev[i]] = 0
	}
	for size := 2; size <= f.n; size <<= 1 {
		half, step := size/2, f.n/size
		for start := 0; start < f.n; start += size {
			for j := 0; j < half; j++ {
				c, s := f.cos[j*step], f.sin[j*step]
				a, b := start+j, start+j+half
				tr := f.re[b]*c - f.im[b]*s
				ti := f.re[b]*s + f.im[b]*c
				f.re[b], f.im[b] = f.re[a]-tr, f.im[a]-ti
				f.re[a], f.im[a] = f.re[a]+tr, f.im[a]+ti
			}
		}
	}
	for k := 0; k < f.n/2 && k < len(out); k++ {
		m := math.Hypot(f.re[k], f.im[k]) * f.norm
		if m < 1e-10 {
			out[k] = -200
		} else {
			out[k] = 20 * math.Log10(m)
		}
	}
}
