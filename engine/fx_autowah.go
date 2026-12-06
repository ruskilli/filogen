package engine

import "math"

const (
	awSensitivity = iota
	awMinFreq
	awMaxFreq
	awResonance
	awAttack
	awRelease
	awMode
	awLevel
	awMix
)

// autowah sweeps a resonant filter with the input level: an envelope
// follower (linked across both channels) moves a state-variable filter
// between min and max frequency. Mode blends band-pass (0) into low-pass (1).
type autowah struct {
	base
	sr  float64
	env float64
	f   [2]SVF
}

func init() {
	RegisterEffect("autowah", func(sr float64) Effect {
		a := &autowah{sr: sr}
		a.init("autowah", Processor,
			ParamSpec{Name: "sensitivity", Label: "Sensitivity", Min: 0, Max: 1, Default: 0.6},
			ParamSpec{Name: "minfreq", Label: "Min freq", Min: 80, Max: 1000, Default: 250, Unit: "Hz", Log: true},
			ParamSpec{Name: "maxfreq", Label: "Max freq", Min: 500, Max: 6000, Default: 2200, Unit: "Hz", Log: true},
			ParamSpec{Name: "resonance", Label: "Resonance", Min: 0, Max: 1, Default: 0.7},
			ParamSpec{Name: "attack", Label: "Attack", Min: 1, Max: 100, Default: 8, Unit: "ms", Log: true},
			ParamSpec{Name: "release", Label: "Release", Min: 20, Max: 1000, Default: 150, Unit: "ms", Log: true},
			ParamSpec{Name: "mode", Label: "Mode (BP-LP)", Min: 0, Max: 1, Default: 0},
			ParamSpec{Name: "level", Label: "Level", Min: -24, Max: 6, Default: 0, Unit: "dB"},
			mixSpec(1))
		return a
	})
}

func (a *autowah) Reset() {
	a.env = 0
	a.f[0].Reset()
	a.f[1].Reset()
}

func (a *autowah) Process(buf [][2]float32) {
	mix := a.v(awMix)
	sens := a.v(awSensitivity)
	lo, hi := a.v(awMinFreq), a.v(awMaxFreq)
	if hi < lo {
		hi = lo
	}
	res := a.v(awResonance)
	atk := math.Exp(-1 / (a.v(awAttack) * 0.001 * a.sr))
	rel := math.Exp(-1 / (a.v(awRelease) * 0.001 * a.sr))
	mode := a.v(awMode)
	lvl := dbToLin(a.v(awLevel))
	ratio := hi / lo
	for i := range buf {
		l := sanitize(float64(buf[i][0]))
		r := sanitize(float64(buf[i][1]))
		level := math.Max(math.Abs(l), math.Abs(r))
		if level > a.env {
			a.env = atk*a.env + (1-atk)*level
		} else {
			a.env = rel*a.env + (1-rel)*level
		}
		pos := math.Tanh(a.env * sens * 10)
		freq := lo * math.Pow(ratio, pos)
		a.f[0].SetAt(freq, res, a.sr)
		a.f[1].SetAt(freq, res, a.sr)
		k := a.f[0].k
		bpGain := 2.5 * k
		lpGain := 0.8 * math.Sqrt(k/1.4)
		for c, x := range [2]float64{l, r} {
			lp, bp, _ := a.f[c].Process(x)
			y := ((1-mode)*bp*bpGain + mode*lp*lpGain) * lvl
			buf[i][c] = mixInto(float64(buf[i][c]), y, mix)
		}
	}
}
