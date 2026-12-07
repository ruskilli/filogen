package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	diGain = iota
	diHardness
	diLowcut
	diTone
	diLevel
	diMix
)

const diMaxDrive = 200

// distortion is a harder stage than overdrive: up to 200x gain into a blend of
// tanh (hardness 0) and hard clipping (hardness 1), 4x oversampled, with a
// pre high-pass that keeps the lows from flubbing the clipper.
type distortion struct {
	base
	sr   float64
	pre  [2]dsp.SVF
	tone [2]dsp.SVF
	os   [2]oversampler
	dc   [2]dcBlock
}

func init() {
	fx.RegisterEffect("distortion", func(sr float64) fx.Effect {
		d := &distortion{sr: sr}
		d.init("distortion", fx.Processor,
			param.ParamSpec{Name: "gain", Label: "Gain", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "hardness", Label: "Hardness", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "lowcut", Label: "Low cut", Min: 20, Max: 1000, Default: 90, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "tone", Label: "Tone", Min: 500, Max: 12000, Default: 4500, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "level", Label: "Level", Min: -24, Max: 6, Default: 0, Unit: "dB"},
			fx.MixSpec(1))
		for c := range d.os {
			d.os[c].factor = 4
		}
		return d
	})
}

func (d *distortion) Reset() {
	for c := range d.pre {
		d.pre[c].Reset()
		d.tone[c].Reset()
		d.os[c].reset()
		d.dc[c] = dcBlock{}
	}
}

func diClip(z, hardness float64) float64 {
	soft := math.Tanh(z)
	return soft + hardness*(dsp.Clamp(z, -1, 1)-soft)
}

func (d *distortion) Process(buf [][2]float32) {
	mix := d.v(diMix)
	g := math.Pow(diMaxDrive, d.v(diGain))
	hard := d.v(diHardness)
	comp := autoMakeup(func(x float64) float64 { return diClip(x*g, hard) })
	lvl := dbToLin(d.v(diLevel)) * comp
	low, tone := d.v(diLowcut), d.v(diTone)
	for c := range d.pre {
		d.pre[c].SetAt(low, 0, d.sr)
		d.tone[c].SetAt(tone, 0, d.sr)
	}
	var u [4]float64
	for i := range buf {
		for c := 0; c < 2; c++ {
			x := sanitize(float64(buf[i][c]))
			_, _, hi := d.pre[c].Process(x)
			os := &d.os[c]
			os.up(hi*g, &u)
			for k := 0; k < os.factor; k++ {
				u[k] = diClip(u[k], hard)
			}
			y := d.dc[c].process(os.down(&u)) * lvl
			y, _, _ = d.tone[c].Process(y)
			buf[i][c] = fx.MixInto(float64(buf[i][c]), y, mix)
		}
	}
}
