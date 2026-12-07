package tones

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
)

// Keys: the original two-operator FM electric piano with a decaying
// modulation index and a shared tremolo.
const (
	keysAttack = iota
	keysRelease
)

const (
	keysVoiceGain = 0.28
	tremoloRate   = 4.6
	tremoloDepth  = 0.18
)

var (
	keysModACoef = dsp.DecayCoef(1.8)
	keysModBCoef = dsp.DecayCoef(0.25)
)

type keysGen struct {
	base
	tremPhase float64
}

func init() {
	RegisterTone("keys", func(sr float64) ToneGen {
		g := &keysGen{}
		g.init("keys",
			param.ParamSpec{Name: "attack", Label: "Attack", Min: 0.001, Max: 3, Default: 0.005, Unit: "s", Log: true},
			param.ParamSpec{Name: "release", Label: "Release", Min: 0.01, Max: 4, Default: 0.4, Unit: "s", Log: true})
		return g
	})
}

func (g *keysGen) NewVoice() ToneVoice   { return &keysVoice{g: g} }
func (g *keysGen) Voicing() VoicingStyle { return KeyboardVoicing(6) }
func (g *keysGen) LayerDefaults() LayerDefaults {
	return LayerDefaults{Cutoff: 3500, Level: 0.5}
}

// ProcessBus applies the shared tremolo.
func (g *keysGen) ProcessBus(buf [][2]float32) {
	for i := range buf {
		g.tremPhase = dsp.Wrap(g.tremPhase + tremoloRate/dsp.SampleRate)
		m := float32(1 - tremoloDepth*0.5*(1+math.Sin(2*math.Pi*g.tremPhase)))
		buf[i][0] *= m
		buf[i][1] *= m
	}
}

type keysVoice struct {
	g          *keysGen
	freq, ph   float64
	modA, modB float64
	env        dsp.ADSR
	cache      adsrCache
}

func (v *keysVoice) NoteOn(midi, _ float64) {
	v.freq = dsp.MidiToFreq(midi)
	v.modA, v.modB = 1, 1
	v.env.SetCoefs(v.cache.get(v.g.v(keysAttack), 1.5, 0.3, v.g.v(keysRelease)))
	v.env.NoteOn()
}
func (v *keysVoice) NoteOff()              { v.env.NoteOff() }
func (v *keysVoice) SetPitch(midi float64) { v.freq = dsp.MidiToFreq(midi) }
func (v *keysVoice) Active() bool          { return v.env.Active() }
func (v *keysVoice) Reset() {
	*v = keysVoice{g: v.g, cache: v.cache}
}

func (v *keysVoice) Process(buf [][2]float32) {
	v.env.SetCoefs(v.cache.get(v.g.v(keysAttack), 1.5, 0.3, v.g.v(keysRelease)))
	for i := range buf {
		amp := v.env.Next()
		if !v.env.Active() {
			return
		}
		p := v.ph
		m := 1.6*v.modA*math.Sin(2*math.Pi*p) + 0.9*v.modB*math.Sin(2*math.Pi*14*p)
		s := math.Sin(2*math.Pi*p + m)
		v.modA *= keysModACoef
		v.modB *= keysModBCoef
		v.ph = dsp.Wrap(p + v.freq/dsp.SampleRate)
		o := float32(s * amp * keysVoiceGain)
		buf[i][0] += o
		buf[i][1] += o
	}
}
