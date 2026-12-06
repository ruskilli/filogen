package engine

import (
	"math"

	"github.com/ruskilli/filogen/theory"
)

// ChordMode selects the chord instrument sound.
type ChordMode int

// Chord instrument modes.
const (
	ChordPad ChordMode = iota
	ChordKeys
)

// String returns the mode name.
func (m ChordMode) String() string {
	if m == ChordKeys {
		return "Keys"
	}
	return "Pad"
}

// ChordParams configures the chord instrument.
type ChordParams struct {
	Mode    ChordMode
	Cutoff  float64 // low-pass cutoff in Hz
	Attack  float64 // seconds
	Release float64 // seconds
	Level   float64 // 0..1
}

// ChordDefaults returns sensible starting parameters for a mode.
func ChordDefaults(m ChordMode) ChordParams {
	if m == ChordPad {
		return ChordParams{Mode: ChordPad, Cutoff: 1600, Attack: 0.3, Release: 0.9, Level: 0.5}
	}
	return ChordParams{Mode: ChordKeys, Cutoff: 3500, Attack: 0.005, Release: 0.4, Level: 0.5}
}

const (
	maxChordVoices = 16
	voiceGain      = 0.28
	tremoloRate    = 4.6
	tremoloDepth   = 0.18
)

var (
	padDetuneDown = math.Exp2(-9.0 / 1200)
	padDetuneUp   = math.Exp2(9.0 / 1200)
	keysModACoef  = decayCoef(1.8)
	keysModBCoef  = decayCoef(0.25)
)

type chordVoice struct {
	active     bool
	freq       float64
	ph         [3]float64
	env        ADSR
	modA, modB float64
	panL, panR float64
	age        uint64
	delay      int // samples before the voice starts (strum)
}

func (v *chordVoice) pad(r float64) float64 {
	dt := v.freq * r / SampleRate
	s := oscSample(Saw, v.ph[0], dt*padDetuneDown) +
		oscSample(Triangle, v.ph[1], dt) +
		oscSample(Saw, v.ph[2], dt*padDetuneUp)
	v.ph[0] = wrap(v.ph[0] + dt*padDetuneDown)
	v.ph[1] = wrap(v.ph[1] + dt)
	v.ph[2] = wrap(v.ph[2] + dt*padDetuneUp)
	return s * 0.33
}

func (v *chordVoice) keys(r float64) float64 {
	p := v.ph[0]
	m := 1.6*v.modA*math.Sin(2*math.Pi*p) + 0.9*v.modB*math.Sin(2*math.Pi*14*p)
	s := math.Sin(2*math.Pi*p + m)
	v.modA *= keysModACoef
	v.modB *= keysModBCoef
	v.ph[0] = wrap(p + v.freq*r/SampleRate)
	return s
}

func wrap(p float64) float64 {
	if p >= 1 {
		return p - 1
	}
	return p
}

// chords is a polyphonic pad/electric-piano instrument.
type chords struct {
	p         ChordParams
	voices    [maxChordVoices]chordVoice
	lpL, lpR  SVF
	tremPhase float64
	counter   uint64
	pitchMul  float64 // live pitch ratio from effects; 0 means 1
	volMul    float64 // live volume from the tracker volume column; 0 means 1
}

func (c *chords) setParams(p ChordParams) {
	c.p = p
	var co adsrCoefs
	if p.Mode == ChordKeys {
		co = newADSRCoefs(p.Attack, 1.5, 0.3, p.Release)
	} else {
		co = newADSRCoefs(p.Attack, 0.6, 0.85, p.Release)
	}
	for i := range c.voices {
		c.voices[i].env.setCoefs(co)
	}
	c.lpL.Set(p.Cutoff, 0.1)
	c.lpR.Set(p.Cutoff, 0.1)
}

// releaseAll puts every sounding voice into its release stage.
func (c *chords) releaseAll() {
	for i := range c.voices {
		c.voices[i].env.NoteOff()
	}
}

// trigger starts every note of v, transposed by semitones. strumMs delays
// each successive note (lowest first) by that many milliseconds.
func (c *chords) trigger(v *theory.Voicing, transpose, strumMs int) {
	n := v.Count
	for i := 0; i < n; i++ {
		pos := 0.0
		if n > 1 {
			pos = -0.5 + float64(i)/float64(n-1)
		}
		angle := (pos + 1) * math.Pi / 4
		vc := c.alloc()
		co := vc.env.c
		*vc = chordVoice{
			active: true,
			freq:   midiToFreq(float64(v.Notes[i] + transpose)),
			modA:   1, modB: 1,
			panL: math.Cos(angle), panR: math.Sin(angle),
			age:   c.counter,
			delay: i * strumMs * SampleRate / 1000,
		}
		vc.env = ADSR{c: co}
		vc.env.NoteOn()
		c.counter++
	}
}

// alloc returns a free voice or steals the oldest one.
func (c *chords) alloc() *chordVoice {
	oldest := &c.voices[0]
	for i := range c.voices {
		v := &c.voices[i]
		if !v.active {
			return v
		}
		if v.age < oldest.age {
			oldest = v
		}
	}
	return oldest
}

func (c *chords) next() (float64, float64) {
	var l, r float64
	ratio := c.pitchMul
	if ratio == 0 {
		ratio = 1
	}
	for i := range c.voices {
		v := &c.voices[i]
		if !v.active {
			continue
		}
		if v.delay > 0 {
			v.delay--
			continue
		}
		amp := v.env.Next()
		if !v.env.Active() {
			v.active = false
			continue
		}
		var s float64
		if c.p.Mode == ChordKeys {
			s = v.keys(ratio)
		} else {
			s = v.pad(ratio)
		}
		s *= amp * voiceGain
		l += s * v.panL
		r += s * v.panR
	}
	l, _, _ = c.lpL.Process(l)
	r, _, _ = c.lpR.Process(r)
	g := c.p.Level
	if c.volMul != 0 {
		g *= c.volMul
	}
	if c.p.Mode == ChordKeys {
		c.tremPhase = wrap(c.tremPhase + tremoloRate/SampleRate)
		g *= 1 - tremoloDepth*0.5*(1+math.Sin(2*math.Pi*c.tremPhase))
	}
	return l * g, r * g
}

// setCutoff overrides the low-pass cutoff until the next setParams.
func (c *chords) setCutoff(hz float64) {
	c.p.Cutoff = hz
	c.lpL.Set(hz, 0.1)
	c.lpR.Set(hz, 0.1)
}
