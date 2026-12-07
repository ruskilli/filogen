package tones

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
)

// Harpsichord: Karplus-Strong plucked strings.
//
// Each note has an 8' string and an optional 4' string an octave above (the
// "register" param is the level of the 4' choir). A string is a delay line
// with a two-tap low-pass in the loop (brightness), a first-order all-pass for
// fractional tuning and a loop gain derived from the decay time. It is
// excited by noise that is low-passed (excitation brightness) and combed at
// the plectrum position, so the plucking point colours the harmonics. On
// release a damper (jack) fades the string quickly and adds a short thump.
const (
	hcBright = iota
	hcDecay
	hcRegister
	hcPluck
	hcJack
	hcRelease
)

const (
	hcLineLen   = 2048 // delay line size, power of two
	hcLineMask  = hcLineLen - 1
	hcMinFreq   = 22.5 // lowest tunable frequency (line must hold one period)
	hcVoiceGain = 0.8
)

type harpsichordGen struct {
	base
	seed toneSeed
}

func init() {
	RegisterTone("harpsichord", func(sr float64) ToneGen {
		g := &harpsichordGen{}
		g.init("harpsichord",
			param.ParamSpec{Name: "brightness", Label: "Brightness", Min: 0, Max: 1, Default: 0.7},
			param.ParamSpec{Name: "decay", Label: "Decay", Min: 0.2, Max: 8, Default: 2.2, Unit: "s", Log: true},
			param.ParamSpec{Name: "register", Label: "4' register", Min: 0, Max: 1, Default: 0.3},
			param.ParamSpec{Name: "pluck", Label: "Pluck position", Min: 0.05, Max: 0.5, Default: 0.2},
			param.ParamSpec{Name: "jack", Label: "Jack noise", Min: 0, Max: 1, Default: 0.35},
			param.ParamSpec{Name: "release", Label: "Release", Min: 0.02, Max: 1.5, Default: 0.12, Unit: "s", Log: true})
		return g
	})
}

func (g *harpsichordGen) NewVoice() ToneVoice   { return &harpsichordVoice{g: g, seed: g.seed.next()} }
func (g *harpsichordGen) Voicing() VoicingStyle { return KeyboardVoicing(6) }
func (g *harpsichordGen) LayerDefaults() LayerDefaults {
	return LayerDefaults{Cutoff: 9000, Level: 0.5}
}

// ksString is one Karplus-Strong string.
type ksString struct {
	line     [hcLineLen]float64
	w        int
	n        int     // integer delay
	apC      float64 // all-pass coefficient
	apX, apY float64
	lpPrev   float64
	a        float64 // loop low-pass weight of the current sample, 0.5..1
	gain     float64 // loop gain
}

// tune sets the delay for frequency f. The loop low-pass a*x + (1-a)*x[-1]
// delays low frequencies by 1-a samples, which is taken off the line.
func (s *ksString) tune(f, a float64) {
	f = dsp.Clamp(f, hcMinFreq, 9000)
	rem := dsp.SampleRate/f - (1 - a) - 1 // the line reads n+1 samples back
	n := math.Floor(rem - 0.5)
	d := rem - n
	s.n = int(n)
	s.apC = (1 - d) / (1 + d)
}

// pluck fills the line with a combed, low-passed noise burst.
func (s *ksString) pluck(noise *dsp.Noise, brightness, pos float64) {
	n := s.n + 1
	if n > hcLineLen-2 {
		n = hcLineLen - 2
	}
	k := dsp.Clamp(0.15+0.8*brightness*brightness, 0.05, 0.98) // excitation one-pole coefficient
	var lp, mean, peak float64
	for i := 0; i < n; i++ {
		lp += k * (noise.Next() - lp)
		s.line[i] = lp
		mean += lp
	}
	mean /= float64(n)
	off := int(math.Round(pos * float64(n)))
	if off < 1 {
		off = 1
	}
	var tmp [hcLineLen]float64
	for i := 0; i < n; i++ {
		tmp[i] = s.line[i] - mean - (s.line[(i-off+n)%n] - mean)
		peak = math.Max(peak, math.Abs(tmp[i]))
	}
	if peak < 1e-9 {
		peak = 1
	}
	for i := 0; i < n; i++ {
		s.line[i] = tmp[i] / peak
	}
	s.w = n
	s.apX, s.apY, s.lpPrev = 0, 0, 0
}

func (s *ksString) next() float64 {
	x := s.line[(s.w-s.n-1)&hcLineMask]
	lp := s.a*x + (1-s.a)*s.lpPrev
	s.lpPrev = x
	y := s.apC*(lp-s.apY) + s.apX
	s.apX, s.apY = lp, y
	y *= s.gain
	s.line[s.w&hcLineMask] = y
	s.w = (s.w + 1) & hcLineMask
	return x
}

type harpsichordVoice struct {
	g        *harpsichordGen
	seed     uint64
	noise    dsp.Noise
	str      [2]ksString
	on       bool
	released bool
	t        float64 // held decay estimate (amplitude)
	holdCoef float64
	rel      float64
	relCoef  float64
	jack     float64
	jackEnv  float64
	jackLP   float64
	reg      float64
	midi     float64
	vel      float64
}

// lpWeight is the loop low-pass weight for the brightness setting.
func (v *harpsichordVoice) lpWeight() float64 {
	b := v.g.v(hcBright)
	return math.Min(0.5+0.5*b*b*0.98+0.01, 1)
}

func (v *harpsichordVoice) setGains() {
	a := v.lpWeight()
	// Loop gain from the decay time (-40 dB) per trip of the string.
	for i := range v.str {
		s := &v.str[i]
		s.a = a
		trip := float64(s.n) + 1
		s.gain = math.Min(0.9999, math.Pow(v.holdCoef, trip))
	}
}

func (v *harpsichordVoice) NoteOn(midi, vel float64) {
	g := v.g
	v.midi = midi
	v.vel = dsp.Clamp(vel, 0, 1)
	f := dsp.MidiToFreq(midi)
	v.noise = dsp.NewNoise(v.seed)
	v.seed = v.seed*6364136223846793005 + 1442695040888963407
	// Higher notes die faster, as on the real instrument.
	v.holdCoef = dsp.DecayCoef(g.v(hcDecay) * dsp.Clamp(1.5-(midi-48)/60, 0.4, 1.6))
	v.reg = g.v(hcRegister)
	bright := g.v(hcBright) * (0.75 + 0.25*v.vel)
	for i := range v.str {
		s := &v.str[i]
		s.tune(f*float64(int(1)<<i), v.lpWeight())
		s.pluck(&v.noise, bright, g.v(hcPluck))
	}
	v.setGains()
	v.t, v.rel = 1, 1
	v.jack = g.v(hcJack)
	v.jackEnv, v.jackLP = 0, 0
	v.on, v.released = true, false
}

func (v *harpsichordVoice) NoteOff() {
	if v.on && !v.released {
		v.released = true
		v.relCoef = dsp.DecayCoef(v.g.v(hcRelease))
		v.jackEnv = 1
	}
}

func (v *harpsichordVoice) SetPitch(midi float64) {
	f := dsp.MidiToFreq(midi)
	for i := range v.str {
		v.str[i].tune(f*float64(int(1)<<i), v.lpWeight())
	}
	v.setGains()
}

func (v *harpsichordVoice) Active() bool { return v.on }
func (v *harpsichordVoice) Reset() {
	*v = harpsichordVoice{g: v.g, seed: v.seed}
}

var hcJackCoef = dsp.DecayCoef(0.03)

func (v *harpsichordVoice) Process(buf [][2]float32) {
	for i := range buf {
		if !v.on {
			return
		}
		v.t *= v.holdCoef
		if v.released {
			v.rel *= v.relCoef
		}
		if v.t < 1e-4 || v.rel < 1e-4 {
			v.on = false
			return
		}
		s := v.str[0].next() + v.reg*v.str[1].next()
		s *= v.rel
		if v.jackEnv > 1e-4 {
			v.jackLP += 0.12 * (v.noise.Next() - v.jackLP)
			s += v.jackLP * v.jackEnv * v.jack * 0.6
			v.jackEnv *= hcJackCoef
		}
		o := float32(s * hcVoiceGain / (1 + 0.5*v.reg))
		buf[i][0] += o
		buf[i][1] += o
	}
}
