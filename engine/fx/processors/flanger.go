package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	flaRate = iota
	flaDelay
	flaDepth
	flaFeedback
	flaStereo
	flaMix
)

// flanger is a short modulated delay with feedback. The delay sweeps between
// 0.1x and 1.9x of the base time at depth 1 (a depth-scaled sine). The
// feedback path is soft-clipped, so it stays bounded at +-0.95. With depth 0
// and feedback 0, mix 1 is a pure delayed passthrough.
type flanger struct {
	base
	sr    float64
	delay [2]dsp.RingDelay
	fb    [2]float64
	phase float64
}

func init() {
	fx.RegisterEffect("flanger", func(sr float64) fx.Effect {
		f := &flanger{sr: sr}
		f.delay[0] = dsp.NewRingDelay(int(0.0201 * sr))
		f.delay[1] = dsp.NewRingDelay(int(0.0201 * sr))
		f.init("flanger", fx.Processor,
			param.ParamSpec{Name: "rate", Label: "Rate", Min: 0.05, Max: 5, Default: 0.25, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "delay", Label: "Delay", Min: 0.5, Max: 10, Default: 2.5, Unit: "ms", Log: true},
			param.ParamSpec{Name: "depth", Label: "Depth", Min: 0, Max: 1, Default: 0.7},
			param.ParamSpec{Name: "feedback", Label: "Feedback", Min: -0.95, Max: 0.95, Default: 0.5},
			param.ParamSpec{Name: "stereo", Label: "Stereo phase", Min: 0, Max: 1, Default: 0.5},
			fx.MixSpec(0.5))
		return f
	})
}

func (f *flanger) Reset() {
	f.delay[0].Reset()
	f.delay[1].Reset()
	f.fb = [2]float64{}
	f.phase = 0
}

func (f *flanger) Process(buf [][2]float32) {
	mix := f.v(flaMix)
	inc := f.v(flaRate) / f.sr
	centre := f.v(flaDelay) * 1e-3 * f.sr
	depth := 0.9 * f.v(flaDepth)
	fb := f.v(flaFeedback)
	rightLead := 0.5 * f.v(flaStereo)

	for i := range buf {
		f.phase += inc
		f.phase -= math.Floor(f.phase)
		for ch := 0; ch < 2; ch++ {
			x := dsp.Finite(float64(buf[i][ch]))
			ph := f.phase
			if ch == 1 {
				ph += rightLead
			}
			d := centre * (1 + depth*dsp.LFOSin(ph))
			wet := f.delay[ch].Read(d)
			f.delay[ch].Write(x + fb*f.fb[ch])
			f.fb[ch] = dsp.FlushDenormal(math.Tanh(wet))
			buf[i][ch] = fx.MixInto(float64(buf[i][ch]), wet, mix)
		}
	}
}
