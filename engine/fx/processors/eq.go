package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	eqLowFreq = iota
	eqLowGain
	eqMidFreq
	eqMidGain
	eqMidQ
	eqHighFreq
	eqHighGain
	eqMix
)

// biquad is a transposed direct form II filter section.
type biquad struct {
	b0, b1, b2, a1, a2 float64
	z1, z2             float64
}

func (q *biquad) process(x float64) float64 {
	y := q.b0*x + q.z1
	q.z1 = q.b1*x - q.a1*y + q.z2
	q.z2 = q.b2*x - q.a2*y
	return y
}

func (q *biquad) reset() { q.z1, q.z2 = 0, 0 }

type biquadKind int

const (
	lowShelf biquadKind = iota
	peaking
	highShelf
)

// set designs the section (RBJ cookbook; shelf slope 1) without touching its state.
func (q *biquad) set(kind biquadKind, freq, gainDB, qual, sr float64) {
	freq = dsp.Clamp(freq, 10, 0.45*sr)
	a := math.Pow(10, gainDB/40)
	w := 2 * math.Pi * freq / sr
	cos, sin := math.Cos(w), math.Sin(w)
	var b0, b1, b2, a0, a1, a2 float64
	switch kind {
	case peaking:
		alpha := sin / (2 * qual)
		b0, b1, b2 = 1+alpha*a, -2*cos, 1-alpha*a
		a0, a1, a2 = 1+alpha/a, -2*cos, 1-alpha/a
	case lowShelf:
		t := 2 * math.Sqrt(a) * sin / math.Sqrt2
		b0 = a * ((a + 1) - (a-1)*cos + t)
		b1 = 2 * a * ((a - 1) - (a+1)*cos)
		b2 = a * ((a + 1) - (a-1)*cos - t)
		a0 = (a + 1) + (a-1)*cos + t
		a1 = -2 * ((a - 1) + (a+1)*cos)
		a2 = (a + 1) + (a-1)*cos - t
	case highShelf:
		t := 2 * math.Sqrt(a) * sin / math.Sqrt2
		b0 = a * ((a + 1) + (a-1)*cos + t)
		b1 = -2 * a * ((a - 1) + (a+1)*cos)
		b2 = a * ((a + 1) + (a-1)*cos - t)
		a0 = (a + 1) - (a-1)*cos + t
		a1 = 2 * ((a - 1) - (a+1)*cos)
		a2 = (a + 1) - (a-1)*cos - t
	}
	q.b0, q.b1, q.b2 = b0/a0, b1/a0, b2/a0
	q.a1, q.a2 = a1/a0, a2/a0
}

// eq is a three-band equaliser: low shelf, peaking mid, high shelf.
type eq struct {
	base
	sr float64
	b  [2][3]biquad
}

func init() {
	fx.RegisterEffect("eq", func(sr float64) fx.Effect {
		e := &eq{sr: sr}
		e.init("eq", fx.Processor,
			param.ParamSpec{Name: "lowfreq", Label: "Low freq", Min: 40, Max: 500, Default: 120, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "lowgain", Label: "Low gain", Min: -18, Max: 18, Default: 0, Unit: "dB"},
			param.ParamSpec{Name: "midfreq", Label: "Mid freq", Min: 200, Max: 8000, Default: 1000, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "midgain", Label: "Mid gain", Min: -18, Max: 18, Default: 0, Unit: "dB"},
			param.ParamSpec{Name: "midq", Label: "Mid Q", Min: 0.2, Max: 8, Default: 0.8, Log: true},
			param.ParamSpec{Name: "highfreq", Label: "High freq", Min: 2000, Max: 16000, Default: 6000, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "highgain", Label: "High gain", Min: -18, Max: 18, Default: 0, Unit: "dB"},
			fx.MixSpec(1))
		return e
	})
}

func (e *eq) Reset() {
	for c := range e.b {
		for i := range e.b[c] {
			e.b[c][i].reset()
		}
	}
}

func (e *eq) Process(buf [][2]float32) {
	mix := e.v(eqMix)
	for c := range e.b {
		e.b[c][0].set(lowShelf, e.v(eqLowFreq), e.v(eqLowGain), 0, e.sr)
		e.b[c][1].set(peaking, e.v(eqMidFreq), e.v(eqMidGain), e.v(eqMidQ), e.sr)
		e.b[c][2].set(highShelf, e.v(eqHighFreq), e.v(eqHighGain), 0, e.sr)
	}
	for i := range buf {
		for c := 0; c < 2; c++ {
			x := sanitize(float64(buf[i][c]))
			y := e.b[c][2].process(e.b[c][1].process(e.b[c][0].process(x)))
			buf[i][c] = fx.MixInto(float64(buf[i][c]), y, mix)
		}
	}
}
