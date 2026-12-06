package engine

import "math"

// DrumParams holds the per-drum output levels in [0,1].
type DrumParams struct {
	KickLevel  float64
	SnareLevel float64
	HatLevel   float64
}

// kick is an 808-style sine kick with a fast falling pitch and a small click.
type kick struct {
	active           bool
	phase            float64
	pitchEnv, ampEnv float64
	clickEnv, vel    float64
	noise            Noise
}

var (
	kickPitchCoef = decayCoef(0.14) // ~30 ms time constant (40 dB in 140 ms)
	kickAmpCoef   = decayCoef(0.9)
	kickClickCoef = decayCoef(0.01)
)

func (k *kick) trigger(vel float64) {
	k.active = true
	k.phase = 0
	k.pitchEnv, k.ampEnv, k.clickEnv = 1, 1, 1
	k.vel = vel
}

func (k *kick) next() float64 {
	if !k.active {
		return 0
	}
	freq := 45 + 105*k.pitchEnv
	k.phase += freq / SampleRate
	if k.phase >= 1 {
		k.phase--
	}
	out := math.Sin(2*math.Pi*k.phase)*k.ampEnv + k.noise.Next()*k.clickEnv*0.3
	k.pitchEnv *= kickPitchCoef
	k.ampEnv *= kickAmpCoef
	k.clickEnv *= kickClickCoef
	if k.ampEnv < 5e-4 {
		k.active = false
	}
	return out * k.vel
}

// snare is band-passed noise plus a short ~180 Hz tonal body.
type snare struct {
	active            bool
	phase             float64
	noiseEnv, bodyEnv float64
	vel               float64
	noise             Noise
	bp                SVF
}

var (
	snareNoiseCoef = decayCoef(0.25)
	snareBodyCoef  = decayCoef(0.12)
)

func (s *snare) trigger(vel float64) {
	s.active = true
	s.phase = 0
	s.noiseEnv, s.bodyEnv = 1, 1
	s.vel = vel
}

func (s *snare) next() float64 {
	if !s.active {
		return 0
	}
	_, bp, _ := s.bp.Process(s.noise.Next())
	freq := 160 + 30*s.bodyEnv
	s.phase += freq / SampleRate
	if s.phase >= 1 {
		s.phase--
	}
	out := bp*s.noiseEnv*0.6 + math.Sin(2*math.Pi*s.phase)*s.bodyEnv*0.5
	s.noiseEnv *= snareNoiseCoef
	s.bodyEnv *= snareBodyCoef
	if s.noiseEnv < 5e-4 {
		s.active = false
	}
	return out * s.vel
}

// hat is a closed hi-hat: high-passed noise with a very short decay.
type hat struct {
	active bool
	env    float64
	vel    float64
	noise  Noise
	hp     SVF
}

var hatCoef = decayCoef(0.07)

func (h *hat) trigger(vel float64) {
	h.active = true
	h.env = 1
	h.vel = vel
}

func (h *hat) next() float64 {
	if !h.active {
		return 0
	}
	_, _, hp := h.hp.Process(h.noise.Next())
	out := hp * h.env * 0.35
	h.env *= hatCoef
	if h.env < 5e-4 {
		h.active = false
	}
	return out * h.vel
}

// drums bundles the drum voices.
type drums struct {
	kick  kick
	snare snare
	hat   hat
}

func newDrums() *drums {
	d := &drums{}
	d.kick.noise = NewNoise(11)
	d.snare.noise = NewNoise(22)
	d.snare.bp.Set(1900, 0.5)
	d.hat.noise = NewNoise(33)
	d.hat.hp.Set(7000, 0.2)
	return d
}

func (d *drums) next(p DrumParams) (l, r float64) {
	k := d.kick.next() * p.KickLevel * 0.9
	s := d.snare.next() * p.SnareLevel * 0.8
	h := d.hat.next() * p.HatLevel
	return k + s + h*0.75, k + s + h
}
