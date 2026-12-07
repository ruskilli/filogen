package tones

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
)

// Pad: two detuned saws and a triangle with a slow envelope.
const (
	padAttack = iota
	padRelease
)

const padVoiceGain = 0.28

var (
	padDetuneDown = math.Exp2(-9.0 / 1200)
	padDetuneUp   = math.Exp2(9.0 / 1200)
)

type padGen struct {
	base
}

func init() {
	RegisterTone("pad", func(sr float64) ToneGen {
		g := &padGen{}
		g.init("pad",
			param.ParamSpec{Name: "attack", Label: "Attack", Min: 0.001, Max: 3, Default: 0.3, Unit: "s", Log: true},
			param.ParamSpec{Name: "release", Label: "Release", Min: 0.01, Max: 4, Default: 0.9, Unit: "s", Log: true})
		return g
	})
}

func (g *padGen) NewVoice() ToneVoice   { return &padVoice{g: g} }
func (g *padGen) Voicing() VoicingStyle { return KeyboardVoicing(6) }
func (g *padGen) LayerDefaults() LayerDefaults {
	return LayerDefaults{Cutoff: 1600, Level: 0.5}
}

type padVoice struct {
	g     *padGen
	freq  float64
	ph    [3]float64
	env   dsp.ADSR
	cache adsrCache
}

func (v *padVoice) NoteOn(midi, _ float64) {
	v.freq = dsp.MidiToFreq(midi)
	v.env.SetCoefs(v.cache.get(v.g.v(padAttack), 0.6, 0.85, v.g.v(padRelease)))
	v.env.NoteOn()
}
func (v *padVoice) NoteOff()              { v.env.NoteOff() }
func (v *padVoice) SetPitch(midi float64) { v.freq = dsp.MidiToFreq(midi) }
func (v *padVoice) Active() bool          { return v.env.Active() }
func (v *padVoice) Reset() {
	*v = padVoice{g: v.g, cache: v.cache}
}

func (v *padVoice) Process(buf [][2]float32) {
	v.env.SetCoefs(v.cache.get(v.g.v(padAttack), 0.6, 0.85, v.g.v(padRelease)))
	for i := range buf {
		amp := v.env.Next()
		if !v.env.Active() {
			return
		}
		dt := v.freq / dsp.SampleRate
		s := dsp.OscSample(dsp.Saw, v.ph[0], dt*padDetuneDown) +
			dsp.OscSample(dsp.Triangle, v.ph[1], dt) +
			dsp.OscSample(dsp.Saw, v.ph[2], dt*padDetuneUp)
		v.ph[0] = dsp.Wrap(v.ph[0] + dt*padDetuneDown)
		v.ph[1] = dsp.Wrap(v.ph[1] + dt)
		v.ph[2] = dsp.Wrap(v.ph[2] + dt*padDetuneUp)
		o := float32(s * 0.33 * amp * padVoiceGain)
		buf[i][0] += o
		buf[i][1] += o
	}
}
