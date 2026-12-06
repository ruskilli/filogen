package engine

import "math"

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
	delay [2]ringDelay
	fb    [2]float64
	phase float64
}

func init() {
	RegisterEffect("flanger", func(sr float64) Effect {
		f := &flanger{sr: sr}
		f.delay[0] = newRingDelay(int(0.0201 * sr))
		f.delay[1] = newRingDelay(int(0.0201 * sr))
		f.init("flanger", Processor,
			ParamSpec{Name: "rate", Label: "Rate", Min: 0.05, Max: 5, Default: 0.25, Unit: "Hz", Log: true},
			ParamSpec{Name: "delay", Label: "Delay", Min: 0.5, Max: 10, Default: 2.5, Unit: "ms", Log: true},
			ParamSpec{Name: "depth", Label: "Depth", Min: 0, Max: 1, Default: 0.7},
			ParamSpec{Name: "feedback", Label: "Feedback", Min: -0.95, Max: 0.95, Default: 0.5},
			ParamSpec{Name: "stereo", Label: "Stereo phase", Min: 0, Max: 1, Default: 0.5},
			mixSpec(0.5))
		return f
	})
}

func (f *flanger) Reset() {
	f.delay[0].reset()
	f.delay[1].reset()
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
			x := finite(float64(buf[i][ch]))
			ph := f.phase
			if ch == 1 {
				ph += rightLead
			}
			d := centre * (1 + depth*lfoSin(ph))
			wet := f.delay[ch].read(d)
			f.delay[ch].write(x + fb*f.fb[ch])
			f.fb[ch] = flushDenormal(math.Tanh(wet))
			buf[i][ch] = mixInto(float64(buf[i][ch]), wet, mix)
		}
	}
}
