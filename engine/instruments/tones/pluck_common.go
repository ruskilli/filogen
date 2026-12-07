package tones

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
	"github.com/ruskilli/filogen/theory"
)

// Plucked-string tone generators (guitar, ukulele): extended Karplus-Strong.
//
// One voice is one string. The delay line carries a combed, low-passed noise
// burst (the pluck, shaped by the plucking position and the velocity). The
// loop holds a two-tap low-pass whose weight sets how fast the highs die, a
// first-order all-pass for fractional tuning (the delay is solved from the
// exact phase delay of the low-pass at the note's frequency, so pitch is
// accurate to a few cents across the range) and a gain derived from the decay
// time. Loop damping is scaled with pitch so that high notes stay as bright
// as low ones relative to their length. A short high-passed noise burst adds
// the pick/nail transient. On NoteOff the string is damped by an envelope and
// a darker loop (fret-off damping).
//
// The body resonance is a ToneBus: three band-pass modes on the summed output
// of all strings, the way one soundboard colours every string.
//
// Chord voicings come from theory.FretboardVoicer (the notes of a playable
// shape in string order, so the layer's strum plays string by string).
// Retriggering: the song player releases every sounding voice of the channel
// whenever a new chord or note cell arrives (chordLayer.releaseAll), so the
// previous strum is damped by the "release" time (fret-off damping) as the
// next one starts; a long release lets notes ring over, as in fingerpicking.
// The layer allocates a fresh voice per note and does not know which string
// a note belongs to, so within one cell nothing is damped per string; if the
// layer runs out of its 16 voices it steals the oldest (a hard cut).
const (
	pkBody = iota
	pkBright
	pkPluckPos
	pkDecay
	pkDamp
	pkRelease
	pkPick
	pkSteel
)

const (
	pkLineLen  = 2048 // delay line size, power of two
	pkLineMask = pkLineLen - 1
	pkMinFreq  = 25.0
	pkMaxFreq  = 9000.0
)

// pluckMode is one body resonance: centre frequency, Q and gain.
type pluckMode struct{ f, q, g float64 }

// pluckProfile differs between instruments.
type pluckProfile struct {
	name      string
	voicer    func() *theory.FretboardVoicer
	maxVoices int
	refFreq   float64 // pitch at which the loop damping and decay are as set
	modes     [3]pluckMode
	layer     LayerDefaults
	outGain   float64
	specs     [8]param.ParamSpec
}

type pluckGen struct {
	base
	seed   toneSeed
	prof   *pluckProfile
	voicer *theory.FretboardVoicer

	// body bus: biquad band-pass states per mode and channel
	co [3]biquadCoef
	st [3][2]biquadState
}

type biquadCoef struct{ b0, b2, a1, a2 float64 }
type biquadState struct{ x1, x2, y1, y2 float64 }

func registerPluck(p *pluckProfile) {
	RegisterTone(p.name, func(sr float64) ToneGen {
		g := &pluckGen{prof: p, voicer: p.voicer()}
		g.init(p.name, p.specs[:]...)
		for i, m := range p.modes {
			w := 2 * math.Pi * m.f / dsp.SampleRate
			alpha := math.Sin(w) / (2 * m.q)
			a0 := 1 + alpha
			g.co[i] = biquadCoef{b0: alpha / a0, b2: -alpha / a0, a1: -2 * math.Cos(w) / a0, a2: (1 - alpha) / a0}
		}
		return g
	})
}

// pluckSpecs builds the parameter list shared by the plucked gens.
func pluckSpecs(body, bright, pos, decay, damp, rel, pick, steel float64) [8]param.ParamSpec {
	return [8]param.ParamSpec{
		pkBody:     {Name: "body", Label: "Body", Min: 0, Max: 1, Default: body},
		pkBright:   {Name: "brightness", Label: "Brightness", Min: 0, Max: 1, Default: bright},
		pkPluckPos: {Name: "pluckpos", Label: "Pluck pos", Min: 0.05, Max: 0.5, Default: pos},
		pkDecay:    {Name: "decay", Label: "Decay", Min: 0.2, Max: 8, Default: decay, Unit: "s", Log: true},
		pkDamp:     {Name: "damping", Label: "Palm mute", Min: 0, Max: 1, Default: damp},
		pkRelease:  {Name: "release", Label: "Release", Min: 0.02, Max: 1.5, Default: rel, Unit: "s", Log: true},
		pkPick:     {Name: "pick", Label: "Pick noise", Min: 0, Max: 1, Default: pick},
		pkSteel:    {Name: "steel", Label: "Steel", Min: 0, Max: 1, Default: steel},
	}
}

func (g *pluckGen) NewVoice() ToneVoice { return &pluckVoice{g: g, seed: g.seed.next()} }
func (g *pluckGen) Voicing() VoicingStyle {
	return VoicingStyle{Voicer: g.voicer, MaxVoices: g.prof.maxVoices}
}
func (g *pluckGen) LayerDefaults() LayerDefaults {
	return g.prof.layer
}

// ProcessBus adds the soundboard resonances to the summed strings.
func (g *pluckGen) ProcessBus(buf [][2]float32) {
	amt := g.v(pkBody)
	if amt < 1e-3 {
		return
	}
	for i := range buf {
		for ch := 0; ch < 2; ch++ {
			x := float64(buf[i][ch])
			var sum float64
			for m := range g.co {
				c, s := &g.co[m], &g.st[m][ch]
				y := c.b0*x + c.b2*s.x2 - c.a1*s.y1 - c.a2*s.y2
				s.x2, s.x1 = s.x1, x
				s.y2, s.y1 = s.y1, y
				sum += y * g.prof.modes[m].g
			}
			buf[i][ch] = float32(x + amt*sum)
		}
	}
}

// pluckString is one extended Karplus-Strong string.
type pluckString struct {
	line     [pkLineLen]float64
	w        int
	n        int     // integer delay of the line
	apC      float64 // all-pass coefficient
	apX, apY float64
	lpPrev   float64
	a        float64 // loop low-pass weight of the current sample (0.45..1)
	gain     float64 // loop gain
}

// tune sets the loop delay so the string sounds at f with low-pass weight a.
func (s *pluckString) tune(f, a float64) {
	f = dsp.Clamp(f, pkMinFreq, pkMaxFreq)
	w := 2 * math.Pi * f / dsp.SampleRate
	// Phase delay of the loop low-pass a + (1-a) z^-1 at f.
	tauLP := math.Atan2((1-a)*math.Sin(w), a+(1-a)*math.Cos(w)) / w
	rem := dsp.SampleRate/f - tauLP - 1 // the line reads n+1 samples back
	n := math.Floor(rem - 0.5)
	d := rem - n // wanted all-pass delay, 0.5..1.5
	// One correction step: the all-pass delay is only (1-c)/(1+c) at DC.
	c := (1 - d) / (1 + d)
	if tau := allpassPhaseDelay(c, w); tau > 0 {
		d2 := dsp.Clamp(d+(d-tau), 0.3, 1.7)
		c = (1 - d2) / (1 + d2)
	}
	s.n = int(n)
	s.apC = c
}

// allpassPhaseDelay is the phase delay in samples of (c + z^-1)/(1 + c z^-1).
func allpassPhaseDelay(c, w float64) float64 {
	nr, ni := c+math.Cos(w), -math.Sin(w)
	dr, di := 1+c*math.Cos(w), -c*math.Sin(w)
	phase := math.Atan2(ni, nr) - math.Atan2(di, dr)
	return -phase / w
}

// pluck fills the line with a combed, low-passed noise burst of unit peak.
func (s *pluckString) pluck(noise *dsp.Noise, k, pos float64) {
	n := s.n + 1
	if n > pkLineLen-2 {
		n = pkLineLen - 2
	}
	var lp, mean, peak float64
	for i := 0; i < n; i++ {
		lp += k * (noise.Next() - lp)
		s.line[i] = lp
		mean += lp
	}
	mean /= float64(n)
	off := max(1, int(math.Round(pos*float64(n))))
	var tmp [pkLineLen]float64
	for i := 0; i < n; i++ {
		tmp[i] = s.line[i] - s.line[(i-off+n)%n]
		peak = math.Max(peak, math.Abs(tmp[i]))
	}
	if peak < 1e-9 {
		peak = 1
	}
	for i := 0; i < n; i++ {
		s.line[i] = tmp[i] / peak
	}
	_ = mean // the comb already removes DC
	s.w = n
	s.apX, s.apY, s.lpPrev = 0, 0, 0
}

func (s *pluckString) next() float64 {
	x := s.line[(s.w-s.n-1)&pkLineMask]
	lp := s.a*x + (1-s.a)*s.lpPrev
	s.lpPrev = x
	y := s.apC*(lp-s.apY) + s.apX
	s.apX, s.apY = lp, y
	s.line[s.w&pkLineMask] = y * s.gain
	s.w = (s.w + 1) & pkLineMask
	return x
}

type pluckVoice struct {
	g        *pluckGen
	seed     uint64
	noise    dsp.Noise
	str      pluckString
	on       bool
	released bool
	t        float64 // decay estimate (amplitude)
	holdCoef float64
	rel      float64
	relCoef  float64
	loss0    float64 // loop loss at the reference pitch
	amp      float64
	pick     float64
	pickEnv  float64
	pickLP   float64
}

// loopWeight is the loop low-pass weight for pitch f: the loss per trip
// scales with the period so highs of every note die at a similar rate.
func (v *pluckVoice) loopWeight(f float64) float64 {
	loss := v.loss0 * math.Pow(v.g.prof.refFreq/f, 0.7)
	return 1 - dsp.Clamp(loss, 0.004, 0.55)
}

func (v *pluckVoice) setLoop(midi float64) {
	f := dsp.Clamp(dsp.MidiToFreq(midi), pkMinFreq, pkMaxFreq)
	a := v.loopWeight(f)
	if v.released {
		a = math.Min(a, 0.6)
	}
	v.str.a = a
	v.str.tune(f, a)
	trip := float64(v.str.n) + 1
	v.str.gain = math.Min(0.99995, math.Pow(v.holdCoef, trip))
}

var pkPickCoef = dsp.DecayCoef(0.012)

func (v *pluckVoice) NoteOn(midi, vel float64) {
	g := v.g
	vel = dsp.Clamp(vel, 0, 1)
	f := dsp.Clamp(dsp.MidiToFreq(midi), pkMinFreq, pkMaxFreq)
	v.noise = dsp.NewNoise(v.seed)
	v.seed = v.seed*6364136223846793005 + 1442695040888963407

	steel := g.v(pkSteel)
	damp := g.v(pkDamp)
	bright := dsp.Clamp(g.v(pkBright)*(0.55+0.45*vel)+0.25*steel, 0, 1)
	v.loss0 = 0.03 + 0.45*(1-bright) + 0.3*damp
	// Decay time: higher notes die sooner, palm muting and nylon shorten it.
	t := g.v(pkDecay) * (1 + 0.6*steel) * (1 - 0.88*damp)
	t *= dsp.Clamp(math.Sqrt(g.prof.refFreq/f), 0.35, 1.6)
	v.holdCoef = dsp.DecayCoef(t)

	v.released = false
	v.str.a = v.loopWeight(f)
	v.str.tune(f, v.str.a)
	k := dsp.Clamp(0.1+0.85*bright*bright, 0.05, 0.98)
	v.str.pluck(&v.noise, k, g.v(pkPluckPos))
	v.setLoop(midi)

	v.amp = g.prof.outGain * (0.7 + 0.3*vel)
	v.pick = g.v(pkPick) * (0.3 + 0.7*vel)
	v.pickEnv, v.pickLP = 1, 0
	v.t, v.rel = 1, 1
	v.on = true
}

func (v *pluckVoice) NoteOff() {
	if v.on && !v.released {
		v.released = true
		v.relCoef = dsp.DecayCoef(v.g.v(pkRelease))
		v.str.a = math.Min(v.str.a, 0.6)
	}
}

func (v *pluckVoice) SetPitch(midi float64) {
	if v.on {
		v.setLoop(midi)
	}
}

func (v *pluckVoice) Active() bool { return v.on }
func (v *pluckVoice) Reset()       { *v = pluckVoice{g: v.g, seed: v.seed} }

func (v *pluckVoice) Process(buf [][2]float32) {
	for i := range buf {
		if !v.on {
			return
		}
		v.t *= v.holdCoef
		if v.released {
			v.rel *= v.relCoef
		}
		if v.t < 1e-4 || v.rel < 1e-4 {
			v.on = false
			return
		}
		s := v.str.next() * v.amp
		if v.pickEnv > 1e-4 {
			n := v.noise.Next()
			v.pickLP += 0.25 * (n - v.pickLP)
			s += (n - v.pickLP) * v.pickEnv * v.pick * 0.12
			v.pickEnv *= pkPickCoef
		}
		o := float32(s * v.rel)
		buf[i][0] += o
		buf[i][1] += o
	}
}
