package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	tapeWow = iota
	tapeFlutter
	tapeSat
	tapeTone
	tapeHiss
	tapeMix
)

const (
	delayLen  = 1024
	delayBase = 128.0
)

type delayLine struct {
	buf [delayLen]float64
	pos int
}

// process writes x and reads back the signal delay samples ago (linear interpolation).
func (d *delayLine) process(x, delay float64) float64 {
	d.buf[d.pos] = x
	return d.read(delay)
}

// read returns the signal delay samples before the last written one, then advances.
func (d *delayLine) read(delay float64) float64 {
	rp := float64(d.pos) - delay
	if rp < 0 {
		rp += delayLen
	}
	i := int(rp)
	frac := rp - float64(i)
	a := d.buf[i&(delayLen-1)]
	b := d.buf[(i+1)&(delayLen-1)]
	d.pos = (d.pos + 1) & (delayLen - 1)
	return a + (b-a)*frac
}

// tape models a cassette/reel machine: slow wow and fast flutter from a
// modulated delay, soft saturation, a high-frequency roll-off and hiss.
// The dry path is delayed by the delay line's centre so the mix stays in
// phase; at mix 0 the effect is an exact bypass.
type tape struct {
	base
	sr                 float64
	delay              [2]delayLine
	wowPh, flutPh      float64
	drift, driftTarget float64
	driftCount         int
	lp                 [2]dsp.SVF
	noise              dsp.Noise
	seed               uint64
}

func init() {
	fx.RegisterEffect("tape", func(sr float64) fx.Effect {
		t := &tape{sr: sr, noise: dsp.NewNoise(0x7a9e), seed: 0x7a9e}
		t.init("tape", fx.Processor,
			param.ParamSpec{Name: "wow", Label: "Wow", Min: 0, Max: 1, Default: 0.3},
			param.ParamSpec{Name: "flutter", Label: "Flutter", Min: 0, Max: 1, Default: 0.3},
			param.ParamSpec{Name: "saturation", Label: "Saturation", Min: 0, Max: 1, Default: 0.3},
			param.ParamSpec{Name: "tone", Label: "Tone", Min: 0, Max: 1, Default: 0.8},
			param.ParamSpec{Name: "hiss", Label: "Hiss", Min: 0, Max: 1, Default: 0},
			fx.MixSpec(1))
		return t
	})
}

// SetSeed reseeds the hiss and drift noise.
func (t *tape) SetSeed(seed uint64) { t.seed, t.noise = seed, dsp.NewNoise(seed) }

func (t *tape) Reset() {
	t.noise = dsp.NewNoise(t.seed)
	t.delay = [2]delayLine{}
	t.wowPh, t.flutPh, t.drift, t.driftTarget, t.driftCount = 0, 0, 0, 0, 0
	t.lp[0].Reset()
	t.lp[1].Reset()
}

func (t *tape) Process(buf [][2]float32) {
	mix := t.v(tapeMix)
	wow, flut := t.v(tapeWow), t.v(tapeFlutter)
	sat, tone, hiss := t.v(tapeSat), t.v(tapeTone), t.v(tapeHiss)
	useSat := sat > 0.001
	drive := 0.01 + 3*sat
	norm := 1 / math.Tanh(drive)
	useLP := tone < 0.999
	cut := 600 * math.Pow(20000.0/600, tone)
	t.lp[0].SetAt(cut, 0, t.sr)
	t.lp[1].SetAt(cut, 0, t.sr)
	driftEvery := int(t.sr / 2)

	for i := range buf {
		t.wowPh = dsp.Wrap(t.wowPh + 0.55/t.sr)
		t.flutPh = dsp.Wrap(t.flutPh + 6.3/t.sr)
		if t.driftCount--; t.driftCount <= 0 {
			t.driftCount = driftEvery
			t.driftTarget = t.noise.Next()
		}
		t.drift += (t.driftTarget - t.drift) * 1e-4
		d := delayBase + wow*(60*math.Sin(2*math.Pi*t.wowPh)+25*t.drift) + flut*6*math.Sin(2*math.Pi*t.flutPh)
		dR := d + wow*3*math.Sin(2*math.Pi*t.wowPh*2)

		for c := 0; c < 2; c++ {
			x := float64(buf[i][c])
			dl := d
			if c == 1 {
				dl = dR
			}
			t.delay[c].buf[t.delay[c].pos] = x
			dry := t.delay[c].buf[(t.delay[c].pos-int(delayBase))&(delayLen-1)]
			y := t.delay[c].read(dl)
			if useSat {
				y = math.Tanh(y*drive) * norm
			}
			if useLP {
				y, _, _ = t.lp[c].Process(y)
			}
			if hiss > 0 {
				y += t.noise.Next() * 0.006 * hiss
			}
			if mix <= 1e-4 {
				continue // exact bypass; the delay line keeps filling
			}
			buf[i][c] = fx.MixInto(dry, y, mix)
		}
	}
}
