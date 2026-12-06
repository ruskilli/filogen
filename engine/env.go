package engine

import "math"

type envStage int

const (
	envIdle envStage = iota
	envAttack
	envDecay
	envRelease
)

// adsrCoefs holds precomputed ADSR coefficients.
type adsrCoefs struct {
	attackInc   float64
	decayCoef   float64
	sustain     float64
	releaseCoef float64
}

// newADSRCoefs builds coefficients. Attack is a linear ramp time; decay and
// release times are the time to fall by 40 dB. Sustain is a level in [0,1].
func newADSRCoefs(attack, decay, sustain, release float64) adsrCoefs {
	if attack < 0.0005 {
		attack = 0.0005
	}
	return adsrCoefs{
		attackInc:   1 / (attack * SampleRate),
		decayCoef:   decayCoef(decay),
		sustain:     clamp(sustain, 0, 1),
		releaseCoef: decayCoef(release),
	}
}

// ADSR is an attack/decay/sustain/release envelope generator.
// Attack is linear; decay and release are exponential.
type ADSR struct {
	c     adsrCoefs
	level float64
	stage envStage
}

// setCoefs replaces the coefficients without disturbing the running level.
func (e *ADSR) setCoefs(c adsrCoefs) { e.c = c }

// NoteOn starts (or retriggers from the current level) the attack stage.
func (e *ADSR) NoteOn() { e.stage = envAttack }

// NoteOff moves a running envelope into its release stage.
func (e *ADSR) NoteOff() {
	if e.stage != envIdle {
		e.stage = envRelease
	}
}

// Active reports whether the envelope is still producing output.
func (e *ADSR) Active() bool { return e.stage != envIdle }

// Next advances the envelope one sample and returns its level.
func (e *ADSR) Next() float64 {
	switch e.stage {
	case envAttack:
		e.level += e.c.attackInc
		if e.level >= 1 {
			e.level = 1
			e.stage = envDecay
		}
	case envDecay:
		e.level = e.c.sustain + (e.level-e.c.sustain)*e.c.decayCoef
		if e.c.sustain == 0 && e.level < 1e-4 {
			e.level = 0
			e.stage = envIdle
		}
	case envRelease:
		e.level *= e.c.releaseCoef
		if e.level < 1e-4 {
			e.level = 0
			e.stage = envIdle
		}
	}
	if math.IsNaN(e.level) {
		e.level, e.stage = 0, envIdle
	}
	return e.level
}
