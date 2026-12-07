package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	treRate = iota
	treDepth
	treShape
	treStereo
	treMix
)

// tremSquareK sets how sharp the square edges are (tanh slope).
const tremSquareK = 8.0

var tremSquareNorm = 1 / math.Tanh(tremSquareK)

// tremolo modulates amplitude with an LFO that blends from a sine to a
// soft-edged square (shape). Gain runs from 1 down to 1-depth. Stereo offsets
// the right LFO by up to half a cycle: at 1 the channels alternate (auto-pan).
type tremolo struct {
	base
	sr    float64
	phase float64
}

func init() {
	fx.RegisterEffect("tremolo", func(sr float64) fx.Effect {
		t := &tremolo{sr: sr}
		t.init("tremolo", fx.Processor,
			param.ParamSpec{Name: "rate", Label: "Rate", Min: 0.5, Max: 15, Default: 4, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "depth", Label: "Depth", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "shape", Label: "Shape", Min: 0, Max: 1, Default: 0},
			param.ParamSpec{Name: "stereo", Label: "Auto-pan", Min: 0, Max: 1, Default: 0},
			fx.MixSpec(1))
		return t
	})
}

func (t *tremolo) Reset() { t.phase = 0 }

func (t *tremolo) Process(buf [][2]float32) {
	mix := t.v(treMix)
	inc := t.v(treRate) / t.sr
	depth := t.v(treDepth)
	shape := t.v(treShape)
	rightLead := 0.5 * t.v(treStereo)

	for i := range buf {
		t.phase += inc
		t.phase -= math.Floor(t.phase)
		for ch := 0; ch < 2; ch++ {
			ph := t.phase
			if ch == 1 {
				ph += rightLead
			}
			s := dsp.LFOSin(ph)
			l := s + shape*(math.Tanh(tremSquareK*s)*tremSquareNorm-s)
			gain := 1 - depth*0.5*(1-l)
			x := float64(buf[i][ch])
			buf[i][ch] = fx.MixInto(x, x*gain, mix)
		}
	}
}
