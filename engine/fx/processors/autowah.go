package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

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
	awSource
	awPedal
	awRate
	awDirection
)

// Pedal position sources.
const (
	awEnvelope = iota
	awLFO
	awManual
)

// Wah voicing. The peak is a normalised band-pass (unity at the centre)
// scaled by awPeak; a non-resonant low-pass at the same frequency keeps some
// low end, like the inductor circuit of a Cry Baby does.
const (
	awPeak       = 3.0  // peak gain at mode 0 (+9.5 dB)
	awLowKeep    = 0.4  // low-end gain at mode 0
	awPeakLP     = 1.5  // peak gain at mode 1 (synth-like low-pass voicing)
	awLowKeepLP  = 1.2  // low-end gain at mode 1
	awQMin       = 2.5  // Q at resonance 0
	awQMax       = 12.0 // Q at resonance 1
	awEnvRangeDB = 30.0 // level span that covers the whole pedal travel
	awDetectHz   = 1500 // detector low-pass
	awPosSmooth  = 0.002
)

// wahSVF is a TPT state-variable filter whose damping k is given directly.
type wahSVF struct{ ic1, ic2 float64 }

func (f *wahSVF) process(x, a1, a2, a3 float64) (lp, bp float64) {
	v3 := x - f.ic2
	v1 := a1*f.ic1 + a2*v3
	v2 := f.ic2 + a2*f.ic1 + a3*v3
	f.ic1 = 2*v1 - f.ic1
	f.ic2 = 2*v2 - f.ic2
	return v2, v1
}

// autowah is a Cry Baby style wah: a high-Q resonant band-pass peak (plus a
// little low end) swept exponentially between minfreq and maxfreq. The pedal
// position comes from the input level (source 0, an envelope follower on a
// low-passed copy of the input, fast attack, slower release, mapped from dB so
// normal playing covers the whole range), a free-running LFO (source 1) or the
// pedal parameter (source 2). Direction 1 reverses the sweep.
//
// Compatibility: sensitivity, minfreq, maxfreq, resonance, attack, release,
// mode (still the wah to low-pass voicing blend), level and mix keep their
// names. Resonance now maps to Q 2.5..12 and the defaults are a wah voicing
// (mix 1, minfreq 350).
//
// TODO: effects have no tempo hook yet; the LFO rate is in Hz. Once chains
// receive the song tempo, add a note-division rate.
type autowah struct {
	base
	sr      float64
	env     float64
	det     [2]float64 // detector low-pass states
	pos     float64    // smoothed pedal position
	phase   float64
	peak    [2]wahSVF // resonant stage
	low     [2]wahSVF // fixed-damping low-end stage
	posCoef float64
}

func init() {
	fx.RegisterEffect("autowah", func(sr float64) fx.Effect {
		a := &autowah{sr: sr}
		a.posCoef = 1 - math.Exp(-1/(awPosSmooth*sr))
		a.init("autowah", fx.Processor,
			param.ParamSpec{Name: "sensitivity", Label: "Sensitivity", Min: 0, Max: 1, Default: 0.6},
			param.ParamSpec{Name: "minfreq", Label: "Min freq", Min: 80, Max: 1000, Default: 350, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "maxfreq", Label: "Max freq", Min: 500, Max: 6000, Default: 2200, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "resonance", Label: "Resonance", Min: 0, Max: 1, Default: 0.6},
			param.ParamSpec{Name: "attack", Label: "Attack", Min: 1, Max: 100, Default: 4, Unit: "ms", Log: true},
			param.ParamSpec{Name: "release", Label: "Release", Min: 20, Max: 1000, Default: 130, Unit: "ms", Log: true},
			param.ParamSpec{Name: "mode", Label: "Voicing", Min: 0, Max: 1, Default: 0},
			param.ParamSpec{Name: "level", Label: "Level", Min: -24, Max: 6, Default: 0, Unit: "dB"},
			fx.MixSpec(1),
			param.ParamSpec{Name: "source", Label: "Source", Min: 0, Max: 2, Default: 0, Choices: []string{"Envelope", "LFO", "Manual"}},
			param.ParamSpec{Name: "pedal", Label: "Pedal", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "rate", Label: "LFO rate", Min: 0.1, Max: 12, Default: 2, Unit: "Hz", Log: true},
			param.ParamSpec{Name: "direction", Label: "Direction", Min: 0, Max: 1, Default: 0})
		return a
	})
}

func (a *autowah) Reset() {
	a.env, a.det, a.pos, a.phase = 0, [2]float64{}, 0, 0
	a.peak = [2]wahSVF{}
	a.low = [2]wahSVF{}
}

func (a *autowah) Process(buf [][2]float32) {
	mix := a.v(awMix)
	sens := a.v(awSensitivity)
	lo, hi := a.v(awMinFreq), a.v(awMaxFreq)
	if hi < lo {
		hi = lo
	}
	ratio := hi / lo
	kp := 1 / (awQMin + (awQMax-awQMin)*a.v(awResonance))
	const kl = 1.4
	atk := math.Exp(-1 / (a.v(awAttack) * 0.001 * a.sr))
	rel := math.Exp(-1 / (a.v(awRelease) * 0.001 * a.sr))
	mode := a.v(awMode)
	lvl := dbToLin(a.v(awLevel))
	src := int(a.v(awSource) + 0.5)
	pedal := a.v(awPedal)
	inc := a.v(awRate) / a.sr
	down := a.v(awDirection) > 0.5
	peakG := awPeak + (awPeakLP-awPeak)*mode
	lowG := awLowKeep + (awLowKeepLP-awLowKeep)*mode
	detCoef := 1 - math.Exp(-2*math.Pi*awDetectHz/a.sr)
	// Top of the level window: +6 dB at sensitivity 0 down to -18 dB at 1.
	topDB := 6 - 24*sens
	maxF := 0.45 * a.sr

	for i := range buf {
		l := sanitize(float64(buf[i][0]))
		r := sanitize(float64(buf[i][1]))
		var target float64
		switch src {
		case awLFO:
			a.phase += inc
			a.phase -= math.Floor(a.phase)
			target = 0.5 + 0.5*dsp.LFOSin(a.phase)
		case awManual:
			target = pedal
		default:
			a.det[0] += detCoef * (l - a.det[0])
			a.det[1] += detCoef * (r - a.det[1])
			level := math.Max(math.Abs(a.det[0]), math.Abs(a.det[1]))
			if level > a.env {
				a.env = atk*a.env + (1-atk)*level
			} else {
				a.env = rel*a.env + (1-rel)*level
			}
			a.env += 1e-18
			db := 20 * math.Log10(a.env)
			target = dsp.Clamp((db-(topDB-awEnvRangeDB))/awEnvRangeDB, 0, 1)
		}
		if down {
			target = 1 - target
		}
		a.pos += a.posCoef * (target - a.pos)
		f := math.Min(lo*math.Pow(ratio, a.pos), maxF)
		g := math.Tan(math.Pi * f / a.sr)
		p1 := 1 / (1 + g*(g+kp))
		p2 := g * p1
		p3 := g * p2
		l1 := 1 / (1 + g*(g+kl))
		l2 := g * l1
		l3 := g * l2
		for c, x := range [2]float64{l, r} {
			_, bp := a.peak[c].process(x, p1, p2, p3)
			lp, _ := a.low[c].process(x, l1, l2, l3)
			y := (peakG*kp*bp + lowG*lp) * lvl
			buf[i][c] = fx.MixInto(float64(buf[i][c]), y, mix)
		}
	}
}
