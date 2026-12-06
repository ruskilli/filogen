package engine

import "math"

// BassParams configures the bass synth.
type BassParams struct {
	Waveform  Waveform
	Cutoff    float64 // base filter cutoff in Hz
	Resonance float64 // 0..1
	EnvAmount float64 // filter envelope depth, 0..1 (up to 4 octaves)
	Decay     float64 // amp and filter decay time in seconds
	Level     float64 // 0..1
	Glide     float64 // glide time constant in seconds
}

const bassControlRate = 16

// bass is a monophonic subtractive bass voice.
type bass struct {
	p            BassParams
	osc          Oscillator
	filter       SVF
	ampEnv, fEnv ADSR
	freq, target float64
	glideCoef    float64
	ctl          int
	vel          float64
}

func (b *bass) setParams(p BassParams) {
	b.p = p
	b.ampEnv.setCoefs(newADSRCoefs(0.004, p.Decay, 0.35, 0.07))
	b.fEnv.setCoefs(newADSRCoefs(0.001, p.Decay, 0, 0.05))
	g := math.Max(p.Glide, 0.0005)
	b.glideCoef = 1 - math.Exp(-1/(g*SampleRate))
}

func (b *bass) noteOn(midi int, vel float64) {
	b.target = midiToFreq(float64(midi))
	if !b.ampEnv.Active() || b.freq == 0 {
		b.freq = b.target
	}
	b.vel = vel
	b.ampEnv.NoteOn()
	b.fEnv.NoteOn()
}

func (b *bass) noteOff() {
	b.ampEnv.NoteOff()
	b.fEnv.NoteOff()
}

func (b *bass) next() float64 {
	if !b.ampEnv.Active() {
		return 0
	}
	b.freq += (b.target - b.freq) * b.glideCoef
	amp := b.ampEnv.Next()
	fe := b.fEnv.Next()
	if b.ctl--; b.ctl <= 0 {
		b.ctl = bassControlRate
		b.filter.Set(b.p.Cutoff*math.Exp2(b.p.EnvAmount*4*fe), b.p.Resonance)
	}
	lp, _, _ := b.filter.Process(b.osc.Next(b.p.Waveform, b.freq))
	return lp * amp * b.vel * b.p.Level * (1 - 0.3*b.p.Resonance)
}

// setPitch moves the live pitch to midi; direct skips the glide.
func (b *bass) setPitch(midi float64, direct bool) {
	b.target = midiToFreq(midi)
	if direct {
		b.freq = b.target
	}
}
