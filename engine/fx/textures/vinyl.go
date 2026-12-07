package textures

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	vinCrackle = iota
	vinDust
	vinHiss
	vinRumble
	vinMix
)

const crackleDensity = 25.0 // events per second at crackle = 1

// vinyl is a record-surface texture: crackle pops, fine dust ticks, surface
// hiss and an optional low rumble. It adds sound to the input.
type vinyl struct {
	base
	sr             float64
	noise          dsp.Noise
	seed           uint64
	crackle, dustL float64
	dustR          float64
	rumble         float64
}

func init() {
	fx.RegisterEffect("vinyl", func(sr float64) fx.Effect {
		v := &vinyl{sr: sr, noise: dsp.NewNoise(77), seed: 77}
		v.init("vinyl", fx.Texture,
			param.ParamSpec{Name: "crackle", Label: "Crackle", Min: 0, Max: 1, Default: 0.3},
			param.ParamSpec{Name: "dust", Label: "Dust", Min: 0, Max: 1, Default: 0.2},
			param.ParamSpec{Name: "hiss", Label: "Hiss", Min: 0, Max: 1, Default: 0.3},
			param.ParamSpec{Name: "rumble", Label: "Rumble", Min: 0, Max: 1, Default: 0},
			fx.MixSpec(1))
		return v
	})
}

// SetSeed reseeds the noise source.
func (v *vinyl) SetSeed(seed uint64) { v.seed, v.noise = seed, dsp.NewNoise(seed) }

func (v *vinyl) Reset() {
	v.noise = dsp.NewNoise(v.seed)
	v.crackle, v.dustL, v.dustR, v.rumble = 0, 0, 0, 0
}

func (v *vinyl) Process(buf [][2]float32) {
	mix := v.v(vinMix)
	if mix <= 0 {
		return
	}
	cr, dust, hiss, rum := v.v(vinCrackle), v.v(vinDust), v.v(vinHiss), v.v(vinRumble)
	crP := cr * crackleDensity / v.sr
	dustP := dust * 90 / v.sr
	rumA := 2 * math.Pi * 40 / v.sr
	for i := range buf {
		if cr > 0 && v.noise.Next01() < crP {
			amp := 0.05 + 0.25*v.noise.Next01()
			if v.noise.Next01() < 0.05 {
				amp = 0.5
			}
			v.crackle = amp * cr * sgn(v.noise.Next())
		}
		v.crackle *= 0.8
		l := v.crackle + v.noise.Next()*0.004*hiss
		r := v.crackle*0.85 + v.noise.Next()*0.004*hiss

		if dust > 0 {
			if v.noise.Next01() < dustP {
				v.dustL = (0.03 + 0.05*v.noise.Next01()) * sgn(v.noise.Next())
			}
			if v.noise.Next01() < dustP {
				v.dustR = (0.03 + 0.05*v.noise.Next01()) * sgn(v.noise.Next())
			}
			v.dustL *= 0.6
			v.dustR *= 0.6
			l += v.dustL * dust
			r += v.dustR * dust
		}
		if rum > 0 {
			v.rumble += (v.noise.Next() - v.rumble) * rumA
			l += v.rumble * rum * 0.6
			r += v.rumble * rum * 0.6
		}
		buf[i][0] += float32(l * mix)
		buf[i][1] += float32(r * mix)
	}
}

func sgn(x float64) float64 {
	if x < 0 {
		return -1
	}
	return 1
}
