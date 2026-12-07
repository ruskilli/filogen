package tones

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
)

// Mallet instruments: marimba, xylophone, vibes, glockenspiel and kalimba.
//
// They share one modal-synthesis voice (malletVoice). A struck bar or tine is
// a handful of damped resonators at inharmonic frequency ratios, each one a
// complex phasor that is rotated by a fixed angle and shrunk by a fixed factor
// every sample (4 multiplies and 2 adds per mode, no trig in Process). The
// strike adds a short low-passed noise click (and, for the kalimba, a low
// thump and an optional buzz). All coefficients are computed in NoteOn.
//
// Velocity drives the strike hardness (mode tilt and click brightness) and the
// level. The "hardness" parameter sets the mallet: soft yarn to hard plastic.
// Modes above 0.45 x the sample rate are muted. Noise comes from a per-note
// LCG seeded by pitch and velocity, so renders are reproducible.
//
// Voicing. Marimba and vibes use KeyboardVoicing(4): a player holds up to four
// mallets, so a chord is a voice-led four-note close voicing (a 9th or 13th
// chord loses its fifth and root first). Xylophone and glockenspiel use
// KeyboardVoicing(2): they are played with two mallets, so a chord becomes a
// shell dyad of its guide tones. The kalimba uses KeyboardVoicing(4): thumbs
// plus a finger or two easily reach a triad or four-note chord.
//
// The parameters of each type are listed at its registration below.

const (
	malletMaxModes = 6
	malletMaxHz    = 0.45 * dsp.SampleRate
)

// malletSpec is the fixed character of one instrument.
type malletSpec struct {
	ratio    [malletMaxModes]float64 // mode frequencies relative to the fundamental
	amp      [malletMaxModes]float64 // relative mode levels at a hard strike
	dec      [malletMaxModes]float64 // mode decay time relative to the fundamental's
	n        int
	tilt     float64 // how much a soft strike darkens the upper modes
	regOct   float64 // decay halves every regOct semitones going up
	regLo    float64 // clamp of the register decay scale
	regHi    float64
	click    float64 // strike click level
	clickT   float64 // click decay in seconds
	thump    float64 // low thump level (kalimba)
	target   float64 // output scale for the L2-normalised modes
	velFloor float64 // level at velocity 0 relative to velocity 1
}

var (
	marimbaSpec = malletSpec{
		n: 3, ratio: [6]float64{1, 3.9, 9.2}, amp: [6]float64{1, 0.65, 0.3}, dec: [6]float64{1, 0.28, 0.1},
		tilt: 0.85, regOct: 14, regLo: 0.3, regHi: 2.5, click: 0.35, clickT: 0.004, target: 0.2, velFloor: 0.4,
	}
	xylophoneSpec = malletSpec{
		n: 3, ratio: [6]float64{1, 3, 6}, amp: [6]float64{1, 0.55, 0.35}, dec: [6]float64{1, 0.45, 0.25},
		tilt: 0.7, regOct: 24, regLo: 0.4, regHi: 1.8, click: 0.6, clickT: 0.003, target: 0.19, velFloor: 0.45,
	}
	vibesSpec = malletSpec{
		n: 3, ratio: [6]float64{1, 4, 10}, amp: [6]float64{1, 0.45, 0.18}, dec: [6]float64{1, 0.35, 0.12},
		tilt: 0.9, regOct: 20, regLo: 0.4, regHi: 2.2, click: 0.2, clickT: 0.004, target: 0.2, velFloor: 0.4,
	}
	glockenspielSpec = malletSpec{
		n: 4, ratio: [6]float64{1, 2.76, 5.4, 8.9}, amp: [6]float64{1, 0.55, 0.4, 0.25}, dec: [6]float64{1, 0.7, 0.45, 0.3},
		tilt: 0.6, regOct: 40, regLo: 0.5, regHi: 1.5, click: 0.35, clickT: 0.002, target: 0.2, velFloor: 0.45,
	}
	kalimbaSpec = malletSpec{
		n: 3, ratio: [6]float64{1, 5.4, 12.9}, amp: [6]float64{1, 0.5, 0.16}, dec: [6]float64{1, 0.15, 0.06},
		tilt: 0.8, regOct: 24, regLo: 0.4, regHi: 2, click: 0.15, clickT: 0.003, thump: 0.5, target: 0.2, velFloor: 0.5,
	}
)

// malletGen is the gen of every mallet instrument; the indexes are -1 for the
// parameters a type does not have.
type malletGen struct {
	base
	spec                                           *malletSpec
	iHard, iDecay, iRel, iRes, iBuzz, iOct, iPedal int
	iMotor, iDepth                                 int
	trem                                           float64
	voicing                                        int
	layer                                          LayerDefaults
}

func (g *malletGen) p(i int, def float64) float64 {
	if i < 0 {
		return def
	}
	return g.v(i)
}

func (g *malletGen) NewVoice() ToneVoice          { return &malletVoice{g: g} }
func (g *malletGen) Voicing() VoicingStyle        { return KeyboardVoicing(g.voicing) }
func (g *malletGen) LayerDefaults() LayerDefaults { return g.layer }

// vibesGen adds the motor tremolo bus; the other mallets are plain gens.
type vibesGen struct{ *malletGen }

// ProcessBus is the vibraphone motor: the rotating discs in the resonators
// modulate the amplitude; the two channels are a little out of phase.
func (g vibesGen) ProcessBus(buf [][2]float32) {
	rate, depth := g.v(g.iMotor), g.v(g.iDepth)
	if rate < 0.01 || depth < 1e-4 {
		return
	}
	inc := rate / dsp.SampleRate
	for i := range buf {
		g.trem = dsp.Wrap(g.trem + inc)
		l := 1 - depth*0.5*(1+math.Sin(2*math.Pi*g.trem))
		r := 1 - depth*0.5*(1+math.Sin(2*math.Pi*(g.trem+0.12)))
		buf[i][0] *= float32(l)
		buf[i][1] *= float32(r)
	}
}

func newMalletGen(typ string, spec *malletSpec, voicing int, layer LayerDefaults, specs ...param.ParamSpec) *malletGen {
	g := &malletGen{spec: spec, voicing: voicing, layer: layer,
		iHard: -1, iDecay: -1, iRel: -1, iRes: -1, iBuzz: -1, iOct: -1, iPedal: -1, iMotor: -1, iDepth: -1}
	g.init(typ, specs...)
	for name, p := range map[string]*int{"hardness": &g.iHard, "decay": &g.iDecay, "release": &g.iRel,
		"resonator": &g.iRes, "buzz": &g.iBuzz, "octave": &g.iOct, "pedal": &g.iPedal, "motor": &g.iMotor, "depth": &g.iDepth} {
		if i, ok := g.Index(name); ok {
			*p = i
		}
	}
	return g
}

func hardnessSpec(def float64) param.ParamSpec {
	return param.ParamSpec{Name: "hardness", Label: "Mallet hardness", Min: 0, Max: 1, Default: def}
}
func decaySpec(def, lo, hi float64) param.ParamSpec {
	return param.ParamSpec{Name: "decay", Label: "Decay", Min: lo, Max: hi, Default: def, Unit: "s", Log: true}
}
func releaseSpec(def float64) param.ParamSpec {
	return param.ParamSpec{Name: "release", Label: "Release", Min: 0.02, Max: 3, Default: def, Unit: "s", Log: true}
}

func init() {
	// marimba: rosewood bars (modes 1, 3.9, 9.2) over tuned tube resonators.
	//   hardness  0..1    0.45  soft yarn .. hard
	//   decay     0.2..6 s 1.4  fundamental decay (40 dB) at middle C; low notes ring longer
	//   resonator 0..1    0.6   tube boost and sustain of the fundamental
	//   release   0.02..3 s 0.25 damping time after NoteOff
	RegisterTone("marimba", func(sr float64) ToneGen {
		return newMalletGen("marimba", &marimbaSpec, 4, LayerDefaults{Cutoff: 7500, Level: 0.5},
			hardnessSpec(0.45), decaySpec(1.4, 0.2, 6),
			param.ParamSpec{Name: "resonator", Label: "Resonator", Min: 0, Max: 1, Default: 0.6},
			releaseSpec(0.25))
	})
	// xylophone: bright, short, woody bars tuned to 1, 3, 6.
	//   hardness 0..1 0.65, decay 0.05..2 s 0.4, release 0.02..3 s 0.12
	RegisterTone("xylophone", func(sr float64) ToneGen {
		return newMalletGen("xylophone", &xylophoneSpec, 2, LayerDefaults{Cutoff: 10000, Level: 0.8},
			hardnessSpec(0.65), decaySpec(0.4, 0.05, 2), releaseSpec(0.12))
	})
	// vibes: aluminium bars (1, 4, 10), long sustain, motor tremolo.
	//   hardness 0..1 0.5, decay 0.5..15 s 5, motor 0..8 Hz 4.5 (0 = motor off),
	//   depth 0..1 0.3, pedal 0..1 0.5 (0: NoteOff damps quickly, 1: notes ring),
	//   release 0.02..3 s 0.2 (damping time at pedal 0; the pedal stretches it up to 60x)
	RegisterTone("vibes", func(sr float64) ToneGen {
		return vibesGen{newMalletGen("vibes", &vibesSpec, 4, LayerDefaults{Cutoff: 8000, Level: 0.5},
			hardnessSpec(0.5), decaySpec(5, 0.5, 15),
			param.ParamSpec{Name: "motor", Label: "Motor rate", Min: 0, Max: 8, Default: 4.5, Unit: "Hz"},
			param.ParamSpec{Name: "depth", Label: "Motor depth", Min: 0, Max: 1, Default: 0.3},
			param.ParamSpec{Name: "pedal", Label: "Damper pedal", Min: 0, Max: 1, Default: 0.5},
			releaseSpec(0.2))}
	})
	// glockenspiel: steel bars (1, 2.76, 5.4, 8.9), bright and long ringing.
	// It sounds two octaves above the written pitch, so "octave" shifts every
	// note: sounding pitch = chord pitch + 12 x octave.
	//   hardness 0..1 0.6, decay 0.3..10 s 3, octave -2..4 (rounded) 2,
	//   release 0.02..3 s 0.5
	RegisterTone("glockenspiel", func(sr float64) ToneGen {
		return newMalletGen("glockenspiel", &glockenspielSpec, 2, LayerDefaults{Cutoff: 13000, Level: 0.85},
			hardnessSpec(0.6), decaySpec(3, 0.3, 10),
			param.ParamSpec{Name: "octave", Label: "Octave shift", Min: -2, Max: 4, Default: 2, Unit: "oct"},
			releaseSpec(0.5))
	})
	// kalimba: steel tines (1, 5.4, 12.9) with a thumb thump and optional rattle.
	//   buzz 0..1 0.15, hardness 0..1 0.5, decay 0.2..5 s 1.6, release 0.02..3 s 0.35
	RegisterTone("kalimba", func(sr float64) ToneGen {
		return newMalletGen("kalimba", &kalimbaSpec, 4, LayerDefaults{Cutoff: 6500, Level: 0.55},
			param.ParamSpec{Name: "buzz", Label: "Buzz", Min: 0, Max: 1, Default: 0.15},
			hardnessSpec(0.5), decaySpec(1.6, 0.2, 5), releaseSpec(0.35))
	})
}

type malletVoice struct {
	g        *malletGen
	on       bool
	released bool
	re, im   [malletMaxModes]float64
	cs, sn   [malletMaxModes]float64 // rotation per sample
	r        [malletMaxModes]float64 // decay per sample
	n        int
	env      float64
	relCoef  float64
	// strike click, thump and buzz
	seed                uint64
	clickAmp, clickCoef float64
	clickLP, clickA     float64
	thumpAmp, thumpCoef float64
	t1, t2, thumpA      float64
	buzz, buzzLP        float64
}

func (v *malletVoice) noise() float64 {
	v.seed = v.seed*6364136223846793005 + 1442695040888963407
	return float64(int32(v.seed>>32)) / (1 << 31)
}

func (v *malletVoice) shifted(midi float64) float64 {
	return midi + 12*math.Round(v.g.p(v.g.iOct, 0))
}

func (v *malletVoice) NoteOn(midi, vel float64) {
	g, sp := v.g, v.g.spec
	vel = dsp.Clamp(vel, 0, 1)
	m := v.shifted(midi)
	f0 := dsp.MidiToFreq(m)
	b := 0.6*g.p(g.iHard, 0.5) + 0.4*vel // strike brightness
	t := 0.15 + 0.85*b
	reg := dsp.Clamp(math.Exp2(-(m-60)/sp.regOct), sp.regLo, sp.regHi)
	t0 := g.p(g.iDecay, 1) * reg
	res := g.p(g.iRes, 0)
	var sum2 float64
	var gs [malletMaxModes]float64
	var live [malletMaxModes]bool
	v.n = sp.n
	for k := 0; k < sp.n; k++ {
		gk := sp.amp[k] * math.Pow(t, sp.tilt*float64(k)*1.6)
		tk := t0 * sp.dec[k]
		if k == 0 {
			gk *= 1 + 1.2*res
			tk *= 1 + 0.6*res
		}
		gs[k] = gk
		v.r[k] = dsp.DecayCoef(tk)
		live[k] = f0*sp.ratio[k] < malletMaxHz
		if live[k] {
			sum2 += gk * gk
		}
	}
	lvl := sp.velFloor + (1-sp.velFloor)*vel
	norm := sp.target * lvl / math.Sqrt(math.Max(sum2, 1e-9))
	for k := 0; k < sp.n; k++ {
		v.re[k], v.im[k] = 0, 0
		if live[k] {
			v.re[k] = gs[k] * norm
		}
	}
	v.retune(f0)
	v.seed = math.Float64bits(m*7.31+vel*1.7) | 1
	fc := math.Min(500+9000*b*b+2500*b, 14000)
	v.clickA = 1 - math.Exp(-2*math.Pi*fc/dsp.SampleRate)
	v.clickAmp = sp.click * (0.3 + 0.7*b) * lvl * sp.target * 2
	v.clickCoef = dsp.DecayCoef(sp.clickT)
	v.thumpAmp = sp.thump * lvl * sp.target * 2.5
	v.thumpCoef = dsp.DecayCoef(0.018)
	v.thumpA = 1 - math.Exp(-2*math.Pi*350/dsp.SampleRate)
	v.buzz = g.p(g.iBuzz, 0)
	v.clickLP, v.t1, v.t2, v.buzzLP = 0, 0, 0, 0
	v.env, v.relCoef = 1, 1
	v.on, v.released = true, false
}

// retune sets the rotation of every mode for a fundamental of f0 Hz and mutes
// the modes that would pass 0.45 x the sample rate.
func (v *malletVoice) retune(f0 float64) {
	sp := v.g.spec
	for k := 0; k < sp.n; k++ {
		f := f0 * sp.ratio[k]
		if f >= malletMaxHz {
			v.re[k], v.im[k] = 0, 0
			f = 0
		}
		v.sn[k], v.cs[k] = math.Sincos(2 * math.Pi * f / dsp.SampleRate)
	}
}

func (v *malletVoice) NoteOff() {
	if !v.on || v.released {
		return
	}
	v.released = true
	g := v.g
	rel := g.p(g.iRel, 0.2)
	if g.iPedal >= 0 {
		p := g.v(g.iPedal)
		if p > 0.98 {
			return // pedal down: the bars ring on
		}
		rel *= math.Exp(p * math.Log(60))
	}
	v.relCoef = dsp.DecayCoef(rel)
}

func (v *malletVoice) SetPitch(midi float64) { v.retune(dsp.MidiToFreq(v.shifted(midi))) }
func (v *malletVoice) Active() bool          { return v.on }
func (v *malletVoice) Reset()                { *v = malletVoice{g: v.g} }

func (v *malletVoice) Process(buf [][2]float32) {
	for i := range buf {
		if !v.on {
			return
		}
		var out, e, out0 float64
		for k := 0; k < v.n; k++ {
			re, im := v.re[k], v.im[k]
			nr := (re*v.cs[k] - im*v.sn[k]) * v.r[k]
			ni := (re*v.sn[k] + im*v.cs[k]) * v.r[k]
			v.re[k], v.im[k] = nr, ni
			e += nr*nr + ni*ni
			if k == 0 {
				out0 = ni
			}
			out += ni
		}
		out *= v.env
		if v.released {
			v.env *= v.relCoef
		}
		if v.clickAmp > 1e-6 || v.thumpAmp > 1e-6 || v.buzz > 0 {
			n := v.noise()
			if v.clickAmp > 1e-6 {
				v.clickLP += v.clickA * (n - v.clickLP)
				out += v.clickLP * v.clickAmp
				v.clickAmp *= v.clickCoef
			}
			if v.thumpAmp > 1e-6 {
				v.t1 += v.thumpA * (n - v.t1)
				v.t2 += v.thumpA * (v.t1 - v.t2)
				out += v.t2 * v.thumpAmp * 4
				v.thumpAmp *= v.thumpCoef
			}
			if v.buzz > 0 {
				// rattle: high-passed noise gated by the fundamental's swing
				v.buzzLP += 0.3 * (n - v.buzzLP)
				out += (n - v.buzzLP) * math.Abs(out0) * v.env * v.buzz * 1.2
			}
		}
		if e*v.env*v.env < 1e-9 && v.clickAmp < 1e-6 {
			v.on = false
		}
		o := float32(out)
		buf[i][0] += o
		buf[i][1] += o
	}
}
