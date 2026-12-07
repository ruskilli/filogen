package textures

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	windStrength = iota
	windGust
	windPitch
	windMix
)

const windControl = 32 // samples between filter updates

// gustLFO is a slow smoothed random walk in [-1,1]: a new random target is
// picked every 0.7-3 s and the value glides towards it.
type gustLFO struct {
	val, target float64
	left        int
}

func (g *gustLFO) next(n *dsp.Noise, sr float64) float64 {
	if g.left--; g.left <= 0 {
		g.left = int((0.7 + 2.3*n.Next01()) * sr)
		g.target = n.Next()
	}
	g.val += (g.target - g.val) * (1.5 / sr)
	return g.val
}

// wind is a stereo texture: noise through a resonant band-pass whose cutoff
// and level are pushed around by slow random gusts. Each channel has its own
// noise and a partly independent gust, so the sound is decorrelated.
type wind struct {
	base
	sr     float64
	noise  dsp.Noise
	seed   uint64
	bp     [2]dsp.SVF
	gust   [3]gustLFO // 0 common, 1 left, 2 right
	count  int
	gain   [2]float64
	target [2]float64
}

func init() {
	fx.RegisterEffect("wind", func(sr float64) fx.Effect {
		w := &wind{sr: sr, noise: dsp.NewNoise(0x31d7), seed: 0x31d7}
		w.init("wind", fx.Texture,
			param.ParamSpec{Name: "strength", Label: "Strength", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "gustiness", Label: "Gustiness", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "pitch", Label: "Pitch", Min: 150, Max: 1500, Default: 500, Unit: "Hz", Log: true},
			fx.MixSpec(0.5))
		return w
	})
}

// SetSeed reseeds the noise source.
func (w *wind) SetSeed(seed uint64) { w.seed, w.noise = seed, dsp.NewNoise(seed) }

func (w *wind) Reset() {
	w.noise = dsp.NewNoise(w.seed)
	w.bp[0].Reset()
	w.bp[1].Reset()
	w.gust = [3]gustLFO{}
	w.count = 0
	w.gain, w.target = [2]float64{}, [2]float64{}
}

func (w *wind) Process(buf [][2]float32) {
	mix := w.v(windMix)
	if mix <= 0 {
		return
	}
	strength, gusty, pitch := w.v(windStrength), w.v(windGust), w.v(windPitch)
	for i := range buf {
		if w.count--; w.count <= 0 {
			w.count = windControl
			common := w.gust[0].next(&w.noise, w.sr)
			for c := 0; c < 2; c++ {
				g := 0.6*common + 0.4*w.gust[c+1].next(&w.noise, w.sr)
				w.bp[c].SetAt(pitch*math.Exp2(g*gusty*1.2), 0.75, w.sr)
				lvl := dsp.Clamp(0.5+0.8*g*gusty, 0, 1)
				w.target[c] = strength * (0.25 + 0.75*lvl)
			}
		}
		for c := 0; c < 2; c++ {
			w.gain[c] += (w.target[c] - w.gain[c]) * 0.002
			_, y, _ := w.bp[c].Process(w.noise.Next())
			buf[i][c] += float32(y * w.gain[c] * 1.2 * mix)
		}
	}
}
