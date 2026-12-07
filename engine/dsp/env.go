package dsp

import "math"

// Stage is the phase an ADSR envelope is in.
type Stage int

// Envelope stages.
const (
	StageIdle Stage = iota
	StageAttack
	StageDecay
	StageRelease
)

// ADSRCoefs holds precomputed ADSR coefficients.
type ADSRCoefs struct {
	attackInc   float64
	decayCoef   float64
	sustain     float64
	releaseCoef float64
}

// NewADSRCoefs builds coefficients. Attack is a linear ramp time; decay and
// release times are the time to fall by 40 dB. Sustain is a level in [0,1].
func NewADSRCoefs(attack, decay, sustain, release float64) ADSRCoefs {
	if attack < 0.0005 {
		attack = 0.0005
	}
	return ADSRCoefs{
		attackInc:   1 / (attack * SampleRate),
		decayCoef:   DecayCoef(decay),
		sustain:     Clamp(sustain, 0, 1),
		releaseCoef: DecayCoef(release),
	}
}

// ADSR is an attack/decay/sustain/release envelope generator.
// Attack is linear; decay and release are exponential.
type ADSR struct {
	c     ADSRCoefs
	level float64
	stage Stage
}

// SetCoefs replaces the coefficients without disturbing the running level.
func (e *ADSR) SetCoefs(c ADSRCoefs) { e.c = c }

// NoteOn starts (or retriggers from the current level) the attack stage.
func (e *ADSR) NoteOn() { e.stage = StageAttack }

// NoteOff moves a running envelope into its release stage.
func (e *ADSR) NoteOff() {
	if e.stage != StageIdle {
		e.stage = StageRelease
	}
}

// Stage returns the phase the envelope is in.
func (e *ADSR) Stage() Stage { return e.stage }

// Level returns the current envelope level without advancing it.
func (e *ADSR) Level() float64 { return e.level }

// Active reports whether the envelope is still producing output.
func (e *ADSR) Active() bool { return e.stage != StageIdle }

// Next advances the envelope one sample and returns its level.
func (e *ADSR) Next() float64 {
	switch e.stage {
	case StageAttack:
		e.level += e.c.attackInc
		if e.level >= 1 {
			e.level = 1
			e.stage = StageDecay
		}
	case StageDecay:
		e.level = e.c.sustain + (e.level-e.c.sustain)*e.c.decayCoef
		if e.c.sustain == 0 && e.level < 1e-4 {
			e.level = 0
			e.stage = StageIdle
		}
	case StageRelease:
		e.level *= e.c.releaseCoef
		if e.level < 1e-4 {
			e.level = 0
			e.stage = StageIdle
		}
	}
	if math.IsNaN(e.level) {
		e.level, e.stage = 0, StageIdle
	}
	return e.level
}
