package engine

import (
	"fmt"
	"math"
)

// GlideMode selects when the bass glides between notes.
type GlideMode int

const (
	// GlideOff: every note jumps to its pitch.
	GlideOff GlideMode = iota
	// GlideLegato (TB-303 style): a note that starts while the previous one
	// is still held glides from it and does not retrigger the envelopes.
	GlideLegato
	// GlideAlways: every note glides from the previous pitch; the envelopes
	// retrigger as usual.
	GlideAlways
)

var glideNames = [...]string{"Off", "Legato", "Always"}

func (g GlideMode) String() string {
	if g >= 0 && int(g) < len(glideNames) {
		return glideNames[g]
	}
	return fmt.Sprintf("GlideMode(%d)", int(g))
}

// BassParams configures the bass synth.
type BassParams struct {
	Waveform  Waveform
	Cutoff    float64 // base filter cutoff in Hz
	Resonance float64 // 0..1
	EnvAmount float64 // filter envelope depth, 0..1 (up to 4 octaves)
	Decay     float64 // amp and filter decay time in seconds
	Level     float64 // 0..1
	Glide     GlideMode
	// GlideTime is the time a glide takes in seconds (5 ms..1 s). The glide
	// is linear in semitones, so every interval takes the same time.
	GlideTime float64
}

const (
	bassControlRate = 16
	// bassSlewTime is the time constant of the smoothing applied to the
	// tracker pitch effects (1xx, 2xx, 3xx).
	bassSlewTime = 0.02
)

var bassSlewCoef = 1 - math.Exp(-1/(bassSlewTime*SampleRate))

// bass is a monophonic subtractive bass voice.
type bass struct {
	p            BassParams
	osc          Oscillator
	filter       SVF
	ampEnv, fEnv ADSR
	// pitch is the live MIDI pitch (transpose included), moving to tgt: by
	// step semitones per sample (a glide, left samples long) or, when slew,
	// by a one-pole smoothing.
	pitch, tgt float64
	step       float64
	left       int
	slew       bool
	freq       float64
	havePitch  bool // a note has played since the last reset
	held       bool // the last note has not been released
	ctl        int
	vel        float64
}

func (b *bass) setParams(p BassParams) {
	b.p = p
	b.ampEnv.setCoefs(newADSRCoefs(0.004, p.Decay, 0.35, 0.07))
	b.fEnv.setCoefs(newADSRCoefs(0.001, p.Decay, 0, 0.05))
}

// reset forgets the last pitch, so that the next note does not glide from a
// stale one (stop/start).
func (b *bass) reset() { b.havePitch, b.held = false, false }

func (b *bass) moveTo(midi float64) {
	b.tgt = midi
	b.pitch, b.freq = midi, midiToFreq(midi)
	b.left, b.slew = 0, false
}

// noteOn starts a note. allowGlide lets the instrument glide setting apply
// (the channel passes false for a cell with an explicit 3xx).
func (b *bass) noteOn(midi int, vel float64, allowGlide bool) {
	to := float64(midi)
	b.vel = vel
	held := b.held && b.ampEnv.Active()
	glide := allowGlide && b.havePitch && (b.p.Glide == GlideAlways || b.p.Glide == GlideLegato && held)
	if !glide {
		b.moveTo(to)
	} else {
		n := max(1, int(b.p.GlideTime*SampleRate))
		b.tgt, b.left, b.slew = to, n, false
		b.step = (to - b.pitch) / float64(n)
	}
	b.havePitch, b.held = true, true
	if glide && b.p.Glide == GlideLegato {
		return // tied: keep the envelopes running
	}
	b.ampEnv.NoteOn()
	b.fEnv.NoteOn()
}

func (b *bass) noteOff() {
	b.held = false
	b.ampEnv.NoteOff()
	b.fEnv.NoteOff()
}

func (b *bass) next() float64 {
	if !b.ampEnv.Active() {
		return 0
	}
	switch {
	case b.left > 0:
		b.left--
		if b.left == 0 {
			b.pitch = b.tgt
		} else {
			b.pitch += b.step
		}
		b.freq = midiToFreq(b.pitch)
	case b.slew && b.pitch != b.tgt:
		b.pitch += (b.tgt - b.pitch) * bassSlewCoef
		if math.Abs(b.tgt-b.pitch) < 1e-4 {
			b.pitch = b.tgt
		}
		b.freq = midiToFreq(b.pitch)
	}
	amp := b.ampEnv.Next()
	fe := b.fEnv.Next()
	if b.ctl--; b.ctl <= 0 {
		b.ctl = bassControlRate
		b.filter.Set(b.p.Cutoff*math.Exp2(b.p.EnvAmount*4*fe), b.p.Resonance)
	}
	lp, _, _ := b.filter.Process(b.osc.Next(b.p.Waveform, b.freq))
	return lp * amp * b.vel * b.p.Level * (1 - 0.3*b.p.Resonance)
}

// setPitch moves the live pitch to midi (tracker effects); direct skips the
// smoothing. It overrides a glide in progress.
func (b *bass) setPitch(midi float64, direct bool) {
	if direct || !b.havePitch {
		b.moveTo(midi)
		return
	}
	b.tgt, b.left, b.slew = midi, 0, true
}
