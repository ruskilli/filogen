package textures

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	rainDensity = iota
	rainIntensity
	rainBright
	rainMix
)

const rainVoices = 12

type rainDrop struct {
	active bool
	env    float64
	decay  float64
	amp    float64
	panL   float64
	panR   float64
	bp     dsp.SVF
}

// rain is a stereo texture: a filtered-noise bed (the distant wash) plus
// random droplet pings, each a short resonant band-passed noise burst with
// its own pitch and pan.
type rain struct {
	base
	sr       float64
	noise    dsp.Noise
	seed     uint64
	bedLP    [2]dsp.SVF
	bedHP    [2]dsp.SVF
	drops    [rainVoices]rainDrop
	lastBrig float64
}

func init() {
	fx.RegisterEffect("rain", func(sr float64) fx.Effect {
		r := &rain{sr: sr, noise: dsp.NewNoise(0x5a17), seed: 0x5a17, lastBrig: -1}
		r.init("rain", fx.Texture,
			param.ParamSpec{Name: "density", Label: "Density", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "intensity", Label: "Intensity", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "brightness", Label: "Brightness", Min: 0, Max: 1, Default: 0.5},
			fx.MixSpec(0.5))
		return r
	})
}

// SetSeed reseeds the noise source.
func (r *rain) SetSeed(seed uint64) { r.seed, r.noise = seed, dsp.NewNoise(seed) }

func (r *rain) Reset() {
	r.noise = dsp.NewNoise(r.seed)
	for c := range r.bedLP {
		r.bedLP[c].Reset()
		r.bedHP[c].Reset()
	}
	r.drops = [rainVoices]rainDrop{}
}

func (r *rain) trigger(bright float64) {
	for i := range r.drops {
		d := &r.drops[i]
		if d.active {
			continue
		}
		f := 1500 * math.Pow(5, r.noise.Next01()) * (0.6 + 0.9*bright)
		d.bp.SetAt(math.Min(f, 14000), 0.85, r.sr)
		d.bp.Reset()
		d.env = 1
		d.decay = math.Exp(-1 / ((0.004 + 0.012*r.noise.Next01()) * r.sr))
		d.amp = 0.25 + 0.75*r.noise.Next01()
		p := r.noise.Next01() * math.Pi / 2
		d.panL, d.panR = math.Cos(p), math.Sin(p)
		d.active = true
		return
	}
}

func (r *rain) Process(buf [][2]float32) {
	mix := r.v(rainMix)
	if mix <= 0 {
		return
	}
	dens, inten, bright := r.v(rainDensity), r.v(rainIntensity), r.v(rainBright)
	cut := 1500 * math.Pow(9000.0/1500, bright)
	for c := range r.bedLP {
		r.bedLP[c].SetAt(cut, 0, r.sr)
		r.bedHP[c].SetAt(350, 0, r.sr)
	}
	rate := (3 + 110*dens*dens) / r.sr
	bedGain := 1.0 * inten * (0.3 + 0.7*dens)
	dropGain := 0.7 * inten
	for i := range buf {
		if r.noise.Next01() < rate {
			r.trigger(bright)
		}
		var o [2]float64
		for c := 0; c < 2; c++ {
			y, _, _ := r.bedLP[c].Process(r.noise.Next())
			_, _, y = r.bedHP[c].Process(y)
			o[c] = y * bedGain
		}
		for k := range r.drops {
			d := &r.drops[k]
			if !d.active {
				continue
			}
			_, bp, _ := d.bp.Process(r.noise.Next())
			s := bp * d.env * d.amp * dropGain
			o[0] += s * d.panL
			o[1] += s * d.panR
			d.env *= d.decay
			if d.env < 1e-3 {
				d.active = false
			}
		}
		buf[i][0] += float32(o[0] * mix)
		buf[i][1] += float32(o[1] * mix)
	}
}
