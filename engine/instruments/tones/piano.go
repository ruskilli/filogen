package tones

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
)

// Piano: a synthesized acoustic piano, additive with modal partials.
//
// A note is 1-3 strings (by register). Each string is a bank of damped
// resonators (one rotating phasor per partial) at the inharmonic frequencies
// f_n = n f0 sqrt(1 + B n^2) where the stiffness coefficient B grows with
// register. The strings of a note are detuned by fractions of a cent so the
// partials beat; the first string decays at the prompt rate and the others
// ring longer at lower level, giving the two-stage decay of real pianos.
// Higher partials decay faster. The hammer sets the starting amplitudes: a
// strike-point comb (1/8 of the string) and a low-pass whose corner rises
// with velocity, so soft notes are dull and hard notes bright. A short
// band-passed noise burst is the hammer thump. NoteOff applies the damper.
// There are no sympathetic resonances, soundboard or pedal: it is a synthesised
// approximation, not a sampled piano.
const (
	pnDecay = iota
	pnBright
	pnDetune
	pnInharm
	pnHammer
	pnRelease
)

const (
	pnMaxStrings = 3
	pnMaxPartial = 28
	pnVoiceGain  = 0.22
	pnStrikePos  = 0.125
)

type pianoGen struct {
	base
	seed toneSeed
}

func init() {
	RegisterTone("piano", func(sr float64) ToneGen {
		g := &pianoGen{}
		g.init("piano",
			param.ParamSpec{Name: "decay", Label: "Decay", Min: 0.2, Max: 3, Default: 1, Log: true},
			param.ParamSpec{Name: "brightness", Label: "Brightness", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "detune", Label: "String detune", Min: 0, Max: 4, Default: 1, Unit: "cent"},
			param.ParamSpec{Name: "inharm", Label: "Inharmonicity", Min: 0, Max: 3, Default: 1},
			param.ParamSpec{Name: "hammer", Label: "Hammer noise", Min: 0, Max: 1, Default: 0.4},
			param.ParamSpec{Name: "release", Label: "Damper release", Min: 0.03, Max: 2, Default: 0.25, Unit: "s", Log: true})
		return g
	})
}

func (g *pianoGen) NewVoice() ToneVoice   { return &pianoVoice{g: g, seed: g.seed.next()} }
func (g *pianoGen) Voicing() VoicingStyle { return KeyboardVoicing(6) }
func (g *pianoGen) LayerDefaults() LayerDefaults {
	return LayerDefaults{Cutoff: 8000, Level: 0.5}
}

// pnMode is one damped resonator: a phasor (re, im) rotated by (cos, sin)
// and shrunk by d every sample.
type pnMode struct {
	re, im  float64
	c, s, d float64
}

type pianoVoice struct {
	g        *pianoGen
	seed     uint64
	noise    dsp.Noise
	modes    [pnMaxStrings * pnMaxPartial]pnMode
	nModes   int
	f0       float64
	on       bool
	released bool
	rel      float64
	relCoef  float64
	checkN   int
	hamEnv   float64
	hamAmp   float64
	hamLP    [2]float64
	hamK     float64
	gain     float64
}

var pnHammerCoef = dsp.DecayCoef(0.012)

func (v *pianoVoice) NoteOn(midi, vel float64) {
	g := v.g
	vel = dsp.Clamp(vel, 0, 1)
	f0 := dsp.MidiToFreq(midi)
	v.f0 = f0
	v.noise = dsp.NewNoise(v.seed)
	v.seed = v.seed*6364136223846793005 + 1442695040888963407

	strings := 3
	switch {
	case midi < 31:
		strings = 1
	case midi < 48:
		strings = 2
	}
	b := 7e-5 * math.Exp2((midi-40)/8.5) * g.v(pnInharm)
	// Decay: low notes ring long, high notes die quickly.
	t0 := dsp.Clamp(9*math.Exp2(-(midi-48)/18), 1, 22) * g.v(pnDecay)
	// Hammer low-pass corner (Hz): velocity and the brightness control.
	fc := 500 + (900+7000*vel*vel)*(0.4+1.2*g.v(pnBright))
	detune := g.v(pnDetune)
	detunes := [pnMaxStrings]float64{0, 1, -0.8}
	amps := [pnMaxStrings]float64{1, 0.7, 0.7}
	decMul := [pnMaxStrings]float64{1, 1.9, 1.9}

	v.nModes = 0
	var sum float64
	for s := 0; s < strings; s++ {
		ratio := math.Exp2(detunes[s] * detune / 1200)
		for n := 1; n <= pnMaxPartial; n++ {
			fn := float64(n) * f0 * math.Sqrt(1+b*float64(n*n)) * ratio
			if fn > 0.45*dsp.SampleRate {
				break
			}
			a := math.Sin(math.Pi*float64(n)*pnStrikePos) / float64(n)
			a *= 1 / (1 + (fn/fc)*(fn/fc)) // hammer low-pass
			a *= amps[s]
			if math.Abs(a) < 1e-4*amps[s] {
				continue
			}
			tn := t0 * decMul[s] / (1 + 0.12*math.Pow(float64(n-1), 1.2))
			w := 2 * math.Pi * fn / dsp.SampleRate
			m := &v.modes[v.nModes]
			*m = pnMode{re: a, im: 0, c: math.Cos(w), s: math.Sin(w), d: dsp.DecayCoef(tn)}
			sum += math.Abs(a)
			v.nModes++
		}
	}
	// Normalise so the strongest-note peak is predictable, scale by velocity.
	v.gain = pnVoiceGain / math.Max(sum*0.35, 1e-6) * (0.45 + 0.55*vel)
	v.hamAmp = g.v(pnHammer) * (0.3 + 0.7*vel)
	v.hamEnv = 1
	v.hamLP = [2]float64{}
	v.hamK = dsp.Clamp(2*math.Pi*dsp.Clamp(f0*5, 800, 4000)/dsp.SampleRate, 0.05, 0.6)
	v.on, v.released, v.rel, v.checkN = true, false, 1, 0
}

func (v *pianoVoice) NoteOff() {
	if v.on && !v.released {
		v.released = true
		v.relCoef = dsp.DecayCoef(v.g.v(pnRelease))
	}
}

// SetPitch retunes the partials by the ratio to the current pitch.
func (v *pianoVoice) SetPitch(midi float64) {
	ratio := dsp.MidiToFreq(midi) / v.f0
	v.f0 = dsp.MidiToFreq(midi)
	for i := 0; i < v.nModes; i++ {
		m := &v.modes[i]
		w := math.Atan2(m.s, m.c) * ratio
		m.c, m.s = math.Cos(w), math.Sin(w)
	}
}

func (v *pianoVoice) Active() bool { return v.on }
func (v *pianoVoice) Reset()       { *v = pianoVoice{g: v.g, seed: v.seed} }

func (v *pianoVoice) Process(buf [][2]float32) {
	for i := range buf {
		if !v.on {
			return
		}
		var s float64
		var energy float64
		for k := 0; k < v.nModes; k++ {
			m := &v.modes[k]
			re := m.d * (m.re*m.c - m.im*m.s)
			im := m.d * (m.re*m.s + m.im*m.c)
			m.re, m.im = re, im
			s += im
		}
		s *= v.gain
		if v.hamEnv > 1e-3 {
			x := v.noise.Next()
			v.hamLP[0] += v.hamK * (x - v.hamLP[0])
			v.hamLP[1] += v.hamK * (v.hamLP[0] - v.hamLP[1])
			s += (v.hamLP[0] - v.hamLP[1]) * 6 * v.hamEnv * v.hamAmp * pnVoiceGain
			v.hamEnv *= pnHammerCoef
		}
		if v.released {
			v.rel *= v.relCoef
			s *= v.rel
		}
		v.checkN++
		if v.checkN >= 256 {
			v.checkN = 0
			for k := 0; k < v.nModes; k++ {
				energy += v.modes[k].re*v.modes[k].re + v.modes[k].im*v.modes[k].im
			}
			if energy*v.gain*v.gain < 1e-10 || v.rel < 1e-4 {
				v.on = false
			}
		}
		o := float32(s)
		buf[i][0] += o
		buf[i][1] += o
	}
}
