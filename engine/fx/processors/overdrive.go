package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	odGain = iota
	odTone
	odLevel
	odMix
)

const (
	odBias     = 0.2 // pre-clip offset: asymmetric, even-harmonic clipping
	odCorner   = 720 // Hz, below this the clipping stage amplifies less
	odMaxDrive = 60
)

var odBiasTanh = math.Tanh(odBias)

// overdrive is a tube-screamer style stage: a mid-focused gain stage (highs
// get the full gain, bass about its square root), asymmetric soft clipping at
// 2x oversampling, a DC blocker and a post tone low-pass.
type overdrive struct {
	base
	sr    float64
	split [2]dsp.SVF
	tone  [2]dsp.SVF
	os    [2]oversampler
	dc    [2]dcBlock
}

func init() {
	fx.RegisterEffect("overdrive", func(sr float64) fx.Effect {
		o := &overdrive{sr: sr}
		o.init("overdrive", fx.Processor,
			param.ParamSpec{Name: "gain", Label: "Gain", Min: 0, Max: 1, Default: 0.4},
			param.ParamSpec{Name: "tone", Label: "Tone", Min: 500, Max: 12000, Default: 3500, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "level", Label: "Level", Min: -24, Max: 6, Default: 0, Unit: "dB"},
			fx.MixSpec(1))
		for c := range o.os {
			o.os[c].factor = 2
		}
		return o
	})
}

func (o *overdrive) Reset() {
	for c := range o.split {
		o.split[c].Reset()
		o.tone[c].Reset()
		o.os[c].reset()
		o.dc[c] = dcBlock{}
	}
}

func odClip(z float64) float64 { return math.Tanh(z+odBias) - odBiasTanh }

func (o *overdrive) Process(buf [][2]float32) {
	mix := o.v(odMix)
	g := math.Pow(odMaxDrive, o.v(odGain))
	lowG := math.Sqrt(g)
	refG := math.Pow(g, 0.75)
	comp := autoMakeup(func(x float64) float64 { return odClip(x * refG) })
	lvl := dbToLin(o.v(odLevel)) * comp
	tone := o.v(odTone)
	for c := range o.split {
		o.split[c].SetAt(odCorner, 0, o.sr)
		o.tone[c].SetAt(tone, 0, o.sr)
	}
	var u [4]float64
	for i := range buf {
		for c := 0; c < 2; c++ {
			x := sanitize(float64(buf[i][c]))
			_, _, hi := o.split[c].Process(x)
			pre := lowG*x + (g-lowG)*hi
			os := &o.os[c]
			os.up(pre, &u)
			for k := 0; k < os.factor; k++ {
				u[k] = odClip(u[k])
			}
			y := o.dc[c].process(os.down(&u)) * lvl
			y, _, _ = o.tone[c].Process(y)
			buf[i][c] = fx.MixInto(float64(buf[i][c]), y, mix)
		}
	}
}
