package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	telLow = iota
	telHigh
	telDrive
	telMono
	telMix
)

// telephone is a narrow band-pass (a 2-pole high-pass and a 2-pole low-pass),
// light tanh drive and optional narrowing to mono.
type telephone struct {
	base
	sr     float64
	hp, lp [2]dsp.SVF
}

func init() {
	fx.RegisterEffect("telephone", func(sr float64) fx.Effect {
		t := &telephone{sr: sr}
		t.init("telephone", fx.Processor,
			param.ParamSpec{Name: "low", Label: "Low cut", Min: 100, Max: 1000, Default: 300, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "high", Label: "High cut", Min: 1500, Max: 8000, Default: 3400, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "drive", Label: "Drive", Min: 0, Max: 1, Default: 0.3},
			param.ParamSpec{Name: "mono", Label: "Mono", Min: 0, Max: 1, Default: 1},
			fx.MixSpec(1))
		return t
	})
}

func (t *telephone) Reset() {
	for c := range t.hp {
		t.hp[c].Reset()
		t.lp[c].Reset()
	}
}

func (t *telephone) Process(buf [][2]float32) {
	mix := t.v(telMix)
	mono := t.v(telMono)
	g := 1 + 5*t.v(telDrive)
	norm := 1 / math.Tanh(g)
	for c := range t.hp {
		t.hp[c].SetAt(t.v(telLow), 0.2, t.sr)
		t.lp[c].SetAt(t.v(telHigh), 0.2, t.sr)
	}
	for i := range buf {
		var w [2]float64
		for c := 0; c < 2; c++ {
			_, _, y := t.hp[c].Process(float64(buf[i][c]))
			y, _, _ = t.lp[c].Process(y)
			w[c] = math.Tanh(y*g) * norm
		}
		mid := 0.5 * (w[0] + w[1])
		for c := 0; c < 2; c++ {
			wet := w[c] + (mid-w[c])*mono
			buf[i][c] = fx.MixInto(float64(buf[i][c]), wet, mix)
		}
	}
}
