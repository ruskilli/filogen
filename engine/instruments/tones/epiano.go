package tones

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
)

// Epiano: a Rhodes-like FM electric piano.
//
// Each voice is two FM stacks added together:
//   - the tone bar: a sine carrier modulated by a sine at the same frequency
//     (ratio 1) with a slowly decaying index, the warm body;
//   - the tine: a sine carrier modulated at a high ratio (14, folded down for
//     high notes) with a fast-decaying, velocity-sensitive index, the bell
//     attack.
//
// The "wurli" parameter blends in a nasal, reedy character: fewer bells, more
// second and third harmonic with a faster decay and a harder edge. Tremolo and
// auto-pan are shared by all voices (ProcessBus), like the suitcase Rhodes.
// Modulation indexes are limited so that no sideband passes ~16 kHz.
const (
	epDecay = iota
	epRelease
	epBright
	epBell
	epWurli
	epTremolo
	epAutoPan
	epRate
)

const (
	epVoiceGain = 0.30
	epMaxHz     = 16000.0
)

var (
	epBellCoef = dsp.DecayCoef(0.45)
	epBodyCoef = dsp.DecayCoef(2.2)
	epReedCoef = dsp.DecayCoef(0.7)
)

type epianoGen struct {
	base
	trem float64
}

func init() {
	RegisterTone("epiano", func(sr float64) ToneGen {
		g := &epianoGen{}
		g.init("epiano",
			param.ParamSpec{Name: "decay", Label: "Decay", Min: 0.3, Max: 10, Default: 3, Unit: "s", Log: true},
			param.ParamSpec{Name: "release", Label: "Release", Min: 0.02, Max: 3, Default: 0.25, Unit: "s", Log: true},
			param.ParamSpec{Name: "bright", Label: "Brightness", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "bell", Label: "Tine bell", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "wurli", Label: "Wurli character", Min: 0, Max: 1, Default: 0},
			param.ParamSpec{Name: "tremolo", Label: "Tremolo", Min: 0, Max: 1, Default: 0.25},
			param.ParamSpec{Name: "autopan", Label: "Auto-pan", Min: 0, Max: 1, Default: 0},
			param.ParamSpec{Name: "rate", Label: "Trem rate", Min: 0.5, Max: 10, Default: 4.8, Unit: "Hz", Log: true})
		return g
	})
}

func (g *epianoGen) NewVoice() ToneVoice   { return &epianoVoice{g: g} }
func (g *epianoGen) Voicing() VoicingStyle { return KeyboardVoicing(6) }
func (g *epianoGen) LayerDefaults() LayerDefaults {
	return LayerDefaults{Cutoff: 6500, Level: 0.5}
}

// ProcessBus applies tremolo (both channels) and auto-pan (opposite phase).
func (g *epianoGen) ProcessBus(buf [][2]float32) {
	trem, pan, rate := g.v(epTremolo), g.v(epAutoPan), g.v(epRate)
	for i := range buf {
		g.trem = dsp.Wrap(g.trem + rate/dsp.SampleRate)
		s := math.Sin(2 * math.Pi * g.trem)
		m := 1 - trem*0.5*(1+s)
		buf[i][0] *= float32(m * (1 - pan*0.5*(1+s)))
		buf[i][1] *= float32(m * (1 - pan*0.5*(1-s)))
	}
}

type epianoVoice struct {
	g         *epianoGen
	on        bool
	released  bool
	freq, ph  float64
	amp, att  float64
	decCoef   float64
	relCoef   float64
	velGain   float64
	iTine     float64
	iBody     float64
	reed      float64
	tineRatio float64
}

func (v *epianoVoice) NoteOn(midi, vel float64) {
	g := v.g
	v.freq = dsp.MidiToFreq(midi)
	r := 14.0
	for r > 1 && r*v.freq > 5500 {
		r = math.Floor(r / 2)
	}
	v.tineRatio = r
	maxTine := math.Max(0, epMaxHz/(r*v.freq)-1)
	maxBody := math.Max(0, epMaxHz/v.freq-1)
	vel = dsp.Clamp(vel, 0, 1)
	bright, bell, wurli := g.v(epBright), g.v(epBell), g.v(epWurli)
	// High tines ring less, so the bell fades with register.
	reg := dsp.Clamp(1.2-(midi-48)/60, 0.25, 1.2)
	v.iTine = math.Min(maxTine, bell*(0.4+3.2*vel*vel)*(0.5+bright)*reg*(1-0.55*wurli))
	v.iBody = math.Min(maxBody, (0.25+bright*1.4)*(0.35+0.9*vel)*(1+0.4*wurli))
	v.reed = wurli * (0.25 + 0.5*vel)
	v.velGain = 0.6 + 0.4*vel
	v.decCoef = dsp.DecayCoef(g.v(epDecay) * dsp.Clamp(1.6-(midi-36)/48, 0.35, 1.6))
	v.amp, v.att, v.ph = 1, 0, 0
	v.on, v.released = true, false
}

func (v *epianoVoice) NoteOff() {
	if v.on && !v.released {
		v.released = true
		v.relCoef = dsp.DecayCoef(v.g.v(epRelease))
	}
}
func (v *epianoVoice) SetPitch(midi float64) { v.freq = dsp.MidiToFreq(midi) }
func (v *epianoVoice) Active() bool          { return v.on }
func (v *epianoVoice) Reset()                { *v = epianoVoice{g: v.g} }

func (v *epianoVoice) Process(buf [][2]float32) {
	const attInc = 1 / (0.002 * dsp.SampleRate)
	for i := range buf {
		if !v.on {
			return
		}
		if v.att < 1 {
			v.att = math.Min(1, v.att+attInc)
		}
		if v.released {
			v.amp *= v.relCoef
		} else {
			v.amp *= v.decCoef
		}
		if v.amp < 1e-4 {
			v.on = false
			return
		}
		th := 2 * math.Pi * v.ph
		tine := math.Sin(th + v.iTine*math.Sin(v.tineRatio*th))
		body := math.Sin(th + v.iBody*math.Sin(th))
		s := 0.7*body + 0.3*tine
		if v.reed > 1e-4 {
			s += v.reed * (0.5*math.Sin(2*th+v.iBody*math.Sin(2*th)) + 0.3*math.Sin(3*th))
			v.reed *= epReedCoef
		}
		v.iTine *= epBellCoef
		v.iBody = 0.15 + (v.iBody-0.15)*epBodyCoef
		v.ph = dsp.Wrap(v.ph + v.freq/dsp.SampleRate)
		o := float32(s * v.amp * v.att * v.velGain * epVoiceGain)
		buf[i][0] += o
		buf[i][1] += o
	}
}
