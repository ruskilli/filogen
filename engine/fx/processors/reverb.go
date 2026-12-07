package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	revSize = iota
	revDamping
	revPreDelay
	revWidth
	revLowCut
	revMix
)

const (
	revCombs  = 8
	revAPs    = 4
	revSpread = 23 // right-channel length offset at 44.1 kHz, samples
	revMaxPre = 200.0
	revMaxG   = 0.985 // comb gain ceiling: the loop can never reach 1
	revAPGain = 0.5
	revSlew   = 0.001
)

// Freeverb tunings (samples at 44.1 kHz).
var (
	revCombTune = [revCombs]int{1116, 1188, 1277, 1356, 1422, 1491, 1557, 1617}
	revAPTune   = [revAPs]int{556, 441, 341, 225}
)

type revComb struct {
	buf   []float64
	idx   int
	store float64
}

type revAllpass struct {
	buf []float64
	idx int
}

// reverb is a Freeverb-style stereo reverb: the mono input is pre-delayed
// and high-passed, then runs through 8 parallel low-pass-feedback comb
// filters and 4 series all-passes per channel; the right channel's delay
// lengths are offset for decorrelation, and width crossfades the channels.
//
// Size maps to an RT60 of 0.4 s to 8 s, and every comb's feedback gain is set
// from its own length so all combs decay at the same rate: g = 10^(-3 len /
// (sr RT60)), capped below 1, so the loop is stable for every parameter
// combination. Each comb's input is scaled by sqrt(1-g^2), which keeps the
// wet level about constant as size changes. Damping is a one-pole low-pass in
// each comb loop (its DC gain is 1, so it can only shorten the tail).
type reverb struct {
	base
	sr     float64
	pre    dsp.RingDelay
	preCur float64
	primed bool
	hp     dsp.SVF
	combs  [2][revCombs]revComb
	aps    [2][revAPs]revAllpass
}

func init() {
	fx.RegisterEffect("reverb", func(sr float64) fx.Effect {
		r := &reverb{sr: sr, pre: dsp.NewRingDelay(int(revMaxPre*1e-3*sr) + 4)}
		scale := sr / 44100
		for ch := 0; ch < 2; ch++ {
			off := ch * revSpread
			for i, n := range revCombTune {
				r.combs[ch][i].buf = make([]float64, int(float64(n+off)*scale+0.5))
			}
			for i, n := range revAPTune {
				r.aps[ch][i].buf = make([]float64, int(float64(n+off)*scale+0.5))
			}
		}
		r.init("reverb", fx.Processor,
			param.ParamSpec{Name: "size", Label: "Size / decay", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "damping", Label: "Damping", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "predelay", Label: "Pre-delay", Min: 0, Max: revMaxPre, Default: 20, Unit: "ms"},
			param.ParamSpec{Name: "width", Label: "Width", Min: 0, Max: 1, Default: 1},
			param.ParamSpec{Name: "lowcut", Label: "Low cut", Min: 20, Max: 1000, Default: 150, Unit: "Hz", Log: true},
			fx.MixSpec(0.25))
		return r
	})
}

// loopPowerGain is the power gain of a comb feedback loop for white noise,
// averaged over the delay-line phase: the mean over frequency of
// 1/(1 - g^2 |L(w)|^2), where L is the one-pole damping low-pass with
// coefficient damp. It is 1/(1-g^2) when damp is 0.
func loopPowerGain(g, damp float64) float64 {
	const steps = 64
	var sum float64
	for k := 0; k < steps; k++ {
		w := math.Pi * (float64(k) + 0.5) / steps
		l2 := (1 - damp) * (1 - damp) / (1 - 2*damp*math.Cos(w) + damp*damp)
		sum += 1 / (1 - g*g*l2)
	}
	return sum / steps
}

func (r *reverb) Reset() {
	r.pre.Reset()
	r.hp.Reset()
	r.primed = false
	for ch := range r.combs {
		for i := range r.combs[ch] {
			c := &r.combs[ch][i]
			clear(c.buf)
			c.idx, c.store = 0, 0
		}
		for i := range r.aps[ch] {
			a := &r.aps[ch][i]
			clear(a.buf)
			a.idx = 0
		}
	}
}

func (r *reverb) Process(buf [][2]float32) {
	mix := r.v(revMix)
	rt60 := 0.4 * math.Pow(20, r.v(revSize))
	damp := 0.05 + 0.9*r.v(revDamping)
	preTarget := r.v(revPreDelay) * 1e-3 * r.sr
	width := r.v(revWidth)
	wet1, wet2 := 0.5*(1+width), 0.5*(1-width)
	r.hp.SetAt(r.v(revLowCut), 0, r.sr)
	if !r.primed {
		r.preCur, r.primed = preTarget, true
	}

	var gain, inScale [2][revCombs]float64
	for ch := 0; ch < 2; ch++ {
		for i := range r.combs[ch] {
			g := math.Pow(10, -3*float64(len(r.combs[ch][i].buf))/(r.sr*rt60))
			g = min(g, revMaxG)
			gain[ch][i] = g
			inScale[ch][i] = 1 / math.Sqrt(loopPowerGain(g, damp))
		}
	}
	const outScale = 0.35355339059327373 // 1/sqrt(revCombs)

	for i := range buf {
		dryL, dryR := float64(buf[i][0]), float64(buf[i][1])
		in := 0.5 * (dsp.Finite(dryL) + dsp.Finite(dryR))
		r.preCur += (preTarget - r.preCur) * revSlew
		delayed := in
		if r.preCur >= 1 {
			delayed = r.pre.Read(r.preCur)
		}
		r.pre.Write(in)
		_, _, x := r.hp.Process(delayed)

		var out [2]float64
		for ch := 0; ch < 2; ch++ {
			var sum float64
			for k := range r.combs[ch] {
				c := &r.combs[ch][k]
				y := c.buf[c.idx]
				c.store = dsp.FlushDenormal(y*(1-damp) + c.store*damp)
				c.buf[c.idx] = x*inScale[ch][k] + c.store*gain[ch][k]
				if c.idx++; c.idx == len(c.buf) {
					c.idx = 0
				}
				sum += y
			}
			sum *= outScale
			for k := range r.aps[ch] {
				a := &r.aps[ch][k]
				b := a.buf[a.idx]
				v := dsp.FlushDenormal(sum + b*revAPGain)
				a.buf[a.idx] = v
				sum = b - revAPGain*v
				if a.idx++; a.idx == len(a.buf) {
					a.idx = 0
				}
			}
			out[ch] = sum
		}
		buf[i][0] = fx.MixInto(dryL, wet1*out[0]+wet2*out[1], mix)
		buf[i][1] = fx.MixInto(dryR, wet1*out[1]+wet2*out[0], mix)
	}
}
