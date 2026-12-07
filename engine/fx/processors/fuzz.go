package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	fzGain = iota
	fzBias
	fzTone
	fzLevel
	fzMix
)

const (
	fzMinDrive  = 8
	fzMaxDrive  = 400
	fzSharpness = 4.0 // extra steepness of the square-ish clipper
	fzBiasScale = 1.5 // pre-clip offset at bias 1
)

// fuzz is a square-ish fuzz: very high gain into a steep tanh with a DC
// offset (bias). A larger bias starves the clipper on quiet input so notes
// sputter and gate out as they decay. 4x oversampled.
type fuzz struct {
	base
	sr   float64
	pre  [2]dsp.SVF
	tone [2]dsp.SVF
	os   [2]oversampler
	dc   [2]dcBlock
}

func init() {
	fx.RegisterEffect("fuzz", func(sr float64) fx.Effect {
		f := &fuzz{sr: sr}
		f.init("fuzz", fx.Processor,
			param.ParamSpec{Name: "gain", Label: "Gain", Min: 0, Max: 1, Default: 0.7},
			param.ParamSpec{Name: "bias", Label: "Bias", Min: 0, Max: 1, Default: 0.25},
			param.ParamSpec{Name: "tone", Label: "Tone", Min: 500, Max: 12000, Default: 3000, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "level", Label: "Level", Min: -24, Max: 6, Default: 0, Unit: "dB"},
			fx.MixSpec(1))
		for c := range f.os {
			f.os[c].factor = 4
		}
		return f
	})
}

func (f *fuzz) Reset() {
	for c := range f.pre {
		f.pre[c].Reset()
		f.tone[c].Reset()
		f.os[c].reset()
		f.dc[c] = dcBlock{}
	}
}

func (f *fuzz) Process(buf [][2]float32) {
	mix := f.v(fzMix)
	g := fzMinDrive * math.Pow(fzMaxDrive/fzMinDrive, f.v(fzGain))
	off := fzBiasScale * f.v(fzBias)
	comp := autoMakeup(func(x float64) float64 { return math.Tanh(fzSharpness * (x*g + off)) })
	lvl := dbToLin(f.v(fzLevel)) * comp
	tone := f.v(fzTone)
	for c := range f.pre {
		f.pre[c].SetAt(60, 0, f.sr)
		f.tone[c].SetAt(tone, 0, f.sr)
	}
	var u [4]float64
	for i := range buf {
		for c := 0; c < 2; c++ {
			x := sanitize(float64(buf[i][c]))
			_, _, hi := f.pre[c].Process(x)
			os := &f.os[c]
			os.up(hi*g+off, &u)
			for k := 0; k < os.factor; k++ {
				u[k] = math.Tanh(fzSharpness * u[k])
			}
			y := f.dc[c].process(os.down(&u)) * lvl
			y, _, _ = f.tone[c].Process(y)
			buf[i][c] = fx.MixInto(float64(buf[i][c]), y, mix)
		}
	}
}
