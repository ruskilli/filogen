package tones

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
)

// Small test helpers shared by the tests of this package.

func secs(s float64) int { return int(s * dsp.SampleRate) }

// renderTone plays one note on a fresh voice and returns the left channel.
func renderTone(typ string, midi, vel float64, hold, tail float64, params map[string]float64) []float32 {
	g, _ := NewToneGen(typ)
	for k, v := range params {
		g.Set(k, v)
	}
	v := g.NewVoice()
	v.Reset()
	v.NoteOn(midi, vel)
	n := secs(hold + tail)
	out := make([]float32, 0, n)
	buf := make([][2]float32, 256)
	for len(out) < n {
		clear(buf)
		if len(out) >= secs(hold) && len(out) < secs(hold)+256 {
			v.NoteOff()
		}
		v.Process(buf)
		for _, f := range buf {
			out = append(out, f[0])
		}
	}
	return out
}

func rmsOf(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(max(1, len(x))))
}

// goertzel returns the windowed power of x at f Hz.
func goertzel(x []float32, f float64) float64 {
	var re, im float64
	w := 2 * math.Pi * f / dsp.SampleRate
	for i, v := range x {
		h := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(len(x)-1))
		s, c := math.Sincos(w * float64(i))
		re += float64(v) * h * c
		im += float64(v) * h * s
	}
	return re*re + im*im
}

// estimatePitch finds, within +-60 cents of f0, the frequency whose first
// harmonics carry the most power, and returns its offset from f0 in cents.
func estimatePitch(x []float32, f0 float64, harmonics int) float64 {
	best, bestC := -1.0, 0.0
	for c := -60.0; c <= 60; c++ {
		f := f0 * math.Exp2(c/1200)
		var p float64
		for k := 1; k <= harmonics; k++ {
			p += goertzel(x, f*float64(k))
		}
		if p > best {
			best, bestC = p, c
		}
	}
	return bestC
}

func brightnessOf(x []float32) float64 {
	var d, s float64
	for i := 1; i < len(x); i++ {
		dd := float64(x[i] - x[i-1])
		d += dd * dd
		s += float64(x[i]) * float64(x[i])
	}
	return math.Sqrt(d / math.Max(s, 1e-12))
}
