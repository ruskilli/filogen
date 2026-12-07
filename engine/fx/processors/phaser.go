package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	phaRate = iota
	phaDepth
	phaCentre
	phaStages
	phaFeedback
	phaStereo
	phaMix
)

const phaMaxStages = 12

// phaser is a chain of first-order all-pass stages whose corner frequency
// sweeps exponentially around the centre frequency (+-2 octaves at depth 1).
// The stage count is rounded to an even number (2..12). Feedback is
// soft-clipped. With depth 0 and feedback 0 the chain is a flat-magnitude
// all-pass: mix 1 changes only phase.
type phaser struct {
	base
	sr    float64
	z     [2][phaMaxStages]float64
	fb    [2]float64
	phase float64
}

func init() {
	fx.RegisterEffect("phaser", func(sr float64) fx.Effect {
		p := &phaser{sr: sr}
		p.init("phaser", fx.Processor,
			param.ParamSpec{Name: "rate", Label: "Rate", Min: 0.05, Max: 5, Default: 0.3, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "depth", Label: "Depth", Min: 0, Max: 1, Default: 0.6},
			param.ParamSpec{Name: "centre", Label: "Centre", Min: 100, Max: 4000, Default: 700, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "stages", Label: "Stages", Min: 2, Max: phaMaxStages, Default: 6},
			param.ParamSpec{Name: "feedback", Label: "Feedback", Min: -0.95, Max: 0.95, Default: 0.35},
			param.ParamSpec{Name: "stereo", Label: "Stereo phase", Min: 0, Max: 1, Default: 0.5},
			fx.MixSpec(0.5))
		return p
	})
}

func (p *phaser) Reset() {
	p.z = [2][phaMaxStages]float64{}
	p.fb = [2]float64{}
	p.phase = 0
}

func (p *phaser) Process(buf [][2]float32) {
	mix := p.v(phaMix)
	inc := p.v(phaRate) / p.sr
	depth := p.v(phaDepth)
	centre := p.v(phaCentre)
	fb := p.v(phaFeedback)
	rightLead := 0.5 * p.v(phaStereo)
	n := 2 * int(math.Round(p.v(phaStages)/2))
	n = max(2, min(phaMaxStages, n))
	maxF := 0.45 * p.sr

	for i := range buf {
		p.phase += inc
		p.phase -= math.Floor(p.phase)
		for ch := 0; ch < 2; ch++ {
			ph := p.phase
			if ch == 1 {
				ph += rightLead
			}
			f := min(centre*math.Exp2(2*depth*dsp.LFOSin(ph)), maxF)
			t := math.Tan(math.Pi * f / p.sr)
			a := (t - 1) / (t + 1)

			dry := float64(buf[i][ch])
			y := dsp.Finite(dry) + fb*p.fb[ch]
			for s := 0; s < n; s++ {
				// first-order all-pass: out = a*in + z; z = in - a*out
				out := a*y + p.z[ch][s]
				p.z[ch][s] = dsp.FlushDenormal(y - a*out)
				y = out
			}
			p.fb[ch] = dsp.FlushDenormal(math.Tanh(y))
			buf[i][ch] = fx.MixInto(dry, y, mix)
		}
	}
}
