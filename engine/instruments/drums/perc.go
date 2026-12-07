package drums

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
)

// tom is a pitched tom: a sine body whose pitch drops quickly, plus a little
// band-passed noise attack. Registered as tomlow, tommid and tomhigh.
type tom struct {
	dvBase
	phase    float64
	amp      dvEnv
	bendEnv  dvEnv
	click    dvEnv
	bp       dsp.SVF
	base     float64
	bend     float64
	noiseAmt float64
	level    float64
}

const (
	tomPitch = iota
	tomBend
	tomDecay
	tomNoise
	tomLevel
)

func init() {
	RegisterDrumVoice("tomlow", func(sr float64) DrumVoice { return newTom("tomlow", sr, 90, 0.6) })
	RegisterDrumVoice("tommid", func(sr float64) DrumVoice { return newTom("tommid", sr, 140, 0.45) })
	RegisterDrumVoice("tomhigh", func(sr float64) DrumVoice { return newTom("tomhigh", sr, 210, 0.35) })
}

func newTom(typ string, sr, hz, decay float64) *tom {
	t := &tom{}
	t.init(typ, sr,
		pspec("pitch", "Pitch", 60, 400, hz, "Hz", true),
		pspec("bend", "Bend", 0, 2, 0.6, "", false),
		pspec("decay", "Decay", 0.1, 1.5, decay, "s", true),
		pspec("noise", "Noise", 0, 1, 0.25, "", false),
		levelSpec(),
	)
	return t
}

func (t *tom) refresh() {
	t.base = t.v(tomPitch) * t.ratio
	t.bend = t.v(tomBend)
	t.noiseAmt = t.v(tomNoise)
	t.level = t.v(tomLevel)
	t.amp.setDecay(t.v(tomDecay), t.sr)
	t.bp.SetAt(math.Min(t.base*8+800, 4000), 0.3, t.sr)
}

// Trigger starts a tom hit.
func (t *tom) Trigger(velocity, pitchSemis float64) {
	t.begin(velocity, pitchSemis)
	t.refresh()
	t.phase = 0
	t.amp.start(0, t.v(tomDecay), t.sr)
	t.bendEnv.start(0, 0.09, t.sr)
	t.click.start(0, 0.02, t.sr)
}

// Process adds the tom into buf.
func (t *tom) Process(buf [][2]float32) {
	if !t.active {
		return
	}
	t.refresh()
	gain := t.level * t.vel
	for i := range buf {
		f := t.base * (1 + t.bend*t.bendEnv.next())
		t.phase += math.Min(f, 0.45*t.sr) / t.sr
		if t.phase >= 1 {
			t.phase--
		}
		s := math.Sin(2 * math.Pi * t.phase)
		body := math.Tanh(s*1.4) * 0.8 * t.amp.next()
		_, bp, _ := t.bp.Process(t.noise.Next())
		out := body + bp*t.click.next()*t.noiseAmt*0.6
		addMono(&buf[i], softLimit(out*gain))
		if !t.amp.alive() {
			t.active = false
			return
		}
	}
}

// Reset silences the tom.
func (t *tom) Reset() {
	t.resetBase()
	t.phase = 0
	t.bp.Reset()
	t.amp.kill()
	t.bendEnv.kill()
	t.click.kill()
}

// rim is a rimshot: a short high band-passed click on top of a tuned body
// around 450-600 Hz.
type rim struct {
	dvBase
	ph1, ph2   float64
	inc1, inc2 float64
	body       dvEnv
	click      dvEnv
	bp         dsp.SVF
	level      float64
}

const (
	rimTone = iota
	rimDecay
	rimLevel
)

func init() {
	RegisterDrumVoice("rim", func(sr float64) DrumVoice { return newRim(sr) })
}

func newRim(sr float64) *rim {
	r := &rim{}
	r.init("rim", sr,
		pspec("tone", "Tone", 0, 1, 0.4, "", false),
		pspec("decay", "Decay", 0.03, 0.3, 0.09, "s", true),
		levelSpec(),
	)
	return r
}

func (r *rim) refresh() {
	f := (400 + 200*r.v(rimTone)) * r.ratio
	nyq := 0.45 / r.sr
	r.inc1 = math.Min(f/r.sr, nyq)
	r.inc2 = math.Min(f*1.78/r.sr, nyq)
	r.bp.SetAt(3500*r.ratio, 0.4, r.sr)
	r.body.setDecay(r.v(rimDecay), r.sr)
	r.level = r.v(rimLevel)
}

// Trigger starts a rimshot.
func (r *rim) Trigger(velocity, pitchSemis float64) {
	r.begin(velocity, pitchSemis)
	r.refresh()
	r.ph1, r.ph2 = 0, 0
	r.body.start(0, r.v(rimDecay), r.sr)
	r.click.start(0, 0.006, r.sr)
}

// Process adds the rimshot into buf.
func (r *rim) Process(buf [][2]float32) {
	if !r.active {
		return
	}
	r.refresh()
	gain := r.level * r.vel * 1.4
	for i := range buf {
		r.ph1 += r.inc1
		r.ph2 += r.inc2
		if r.ph1 >= 1 {
			r.ph1--
		}
		if r.ph2 >= 1 {
			r.ph2--
		}
		body := (math.Sin(2*math.Pi*r.ph1) + 0.35*math.Sin(2*math.Pi*r.ph2)) * r.body.next() * 0.55
		_, bp, _ := r.bp.Process(r.noise.Next())
		out := body + bp*r.click.next()*0.9
		addMono(&buf[i], softLimit(out*gain))
		if !r.body.alive() && !r.click.alive() {
			r.active = false
			return
		}
	}
}

// Reset silences the rimshot.
func (r *rim) Reset() {
	r.resetBase()
	r.ph1, r.ph2 = 0, 0
	r.bp.Reset()
	r.body.kill()
	r.click.kill()
}

// shaker is band-passed noise with a soft attack and short decay. With
// twostroke above 0.5 it plays a quiet "out" stroke then a louder "in" stroke.
type shaker struct {
	dvBase
	bp       dsp.SVF
	hp       dsp.SVF
	first    dvEnv
	second   dvEnv
	n        int
	secondAt int
	two      bool
	level    float64
}

const (
	shTone = iota
	shDecay
	shTwo
	shLevel
)

func init() {
	RegisterDrumVoice("shaker", func(sr float64) DrumVoice { return newShaker(sr) })
}

func newShaker(sr float64) *shaker {
	s := &shaker{}
	s.init("shaker", sr,
		pspec("tone", "Tone", 0, 1, 0.5, "", false),
		pspec("decay", "Decay", 0.03, 0.4, 0.09, "s", true),
		pspec("twostroke", "Two stroke", 0, 1, 0, "", false),
		levelSpec(),
	)
	s.secondAt = int(0.055 * sr)
	return s
}

func (s *shaker) refresh() {
	s.bp.SetAt(4500*math.Pow(2, s.v(shTone))*s.ratio, 0.35, s.sr)
	s.hp.SetAt(3000, 0, s.sr)
	s.two = s.v(shTwo) > 0.5
	s.second.setDecay(s.v(shDecay), s.sr)
	if s.two {
		s.first.setDecay(0.045, s.sr)
	} else {
		s.first.setDecay(s.v(shDecay), s.sr)
	}
	s.level = s.v(shLevel)
}

// Trigger starts a shake.
func (s *shaker) Trigger(velocity, pitchSemis float64) {
	s.begin(velocity, pitchSemis)
	s.refresh()
	s.n = 0
	s.second.kill()
	s.first.start(0.006, s.v(shDecay), s.sr)
	if s.two {
		s.first.start(0.008, 0.045, s.sr)
	}
}

// Process adds the shaker into buf.
func (s *shaker) Process(buf [][2]float32) {
	if !s.active {
		return
	}
	s.refresh()
	gain := s.level * s.vel * 1.2
	for i := range buf {
		if s.two && s.n == s.secondAt {
			s.second.start(0.006, s.v(shDecay), s.sr)
		}
		s.n++
		_, bp, _ := s.bp.Process(s.noise.Next())
		_, _, hp := s.hp.Process(bp)
		env := s.first.next()
		if s.two {
			env = env*0.5 + s.second.next()
		}
		addMono(&buf[i], softLimit(hp*env*gain))
		if !s.first.alive() && !s.second.alive() && (!s.two || s.n > s.secondAt) {
			s.active = false
			return
		}
	}
}

// Reset silences the shaker.
func (s *shaker) Reset() {
	s.resetBase()
	s.bp.Reset()
	s.hp.Reset()
	s.first.kill()
	s.second.kill()
}
