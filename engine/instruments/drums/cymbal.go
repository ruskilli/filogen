package drums

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
)

// openHat is an 808-style open hi-hat: the six-square metallic source through
// a band-pass and a high-pass, with a longer decay. It can be choked.
type openHat struct {
	dvBase
	metal    metalSource
	bp, hp   dsp.SVF
	fast     dvEnv
	body     dvEnv
	level    float64
	choking  bool
	chokeG   float64
	chokeDec float64
}

const (
	ohTone = iota
	ohDecay
	ohLevel
)

func init() {
	RegisterDrumVoice("openhat", func(sr float64) DrumVoice { return newOpenHat(sr) })
}

func newOpenHat(sr float64) *openHat {
	h := &openHat{}
	h.init("openhat", sr,
		pspec("tone", "Tone", 0, 1, 0.5, "", false),
		pspec("decay", "Decay", 0.1, 1.2, 0.35, "s", true),
		levelSpec(),
	)
	h.chokeDec = 1 / (0.004 * sr)
	return h
}

func (h *openHat) refresh() {
	h.metal.setFreq(h.ratio, h.sr)
	h.bp.SetAt(6000*math.Pow(2, h.v(ohTone))*h.ratio, 0.3, h.sr)
	h.hp.SetAt(5000, 0, h.sr)
	h.body.setDecay(h.v(ohDecay), h.sr)
	h.level = h.v(ohLevel)
}

// Trigger starts an open hat (and cancels a running choke).
func (h *openHat) Trigger(velocity, pitchSemis float64) {
	h.begin(velocity, pitchSemis)
	h.refresh()
	h.choking, h.chokeG = false, 1
	h.fast.start(0, 0.04, h.sr)
	h.body.start(0, h.v(ohDecay), h.sr)
}

// Choke fades the hat out in about 4 ms.
func (h *openHat) Choke() {
	if h.active {
		h.choking = true
	}
}

// Process adds the hat into buf.
func (h *openHat) Process(buf [][2]float32) {
	if !h.active {
		return
	}
	h.refresh()
	gain := h.level * h.vel * 2.4
	for i := range buf {
		_, bp, _ := h.bp.Process(h.metal.next())
		_, _, hp := h.hp.Process(bp)
		env := 0.5*h.fast.next() + 0.5*h.body.next()
		if h.choking {
			h.chokeG -= h.chokeDec
			if h.chokeG <= 0 {
				h.active = false
				return
			}
			env *= h.chokeG
		}
		addMono(&buf[i], softLimit(hp*env*gain))
		if !h.body.alive() {
			h.active = false
			return
		}
	}
}

// Reset silences the hat.
func (h *openHat) Reset() {
	h.resetBase()
	h.metal.reset()
	h.bp.Reset()
	h.hp.Reset()
	h.fast.kill()
	h.body.kill()
	h.choking, h.chokeG = false, 1
}

// cymbal is a crash or splash: metallic source plus noise through a broad
// band, with a transient, a long body and an optional slow attack swell.
type cymbal struct {
	dvBase
	metal    metalSource
	hp, lp   dsp.SVF
	fast     dvEnv
	body     dvEnv
	level    float64
	noiseMix float64
}

const (
	cyTone = iota
	cyDecay
	cyBright
	cySwell
	cyLevel
)

func init() {
	RegisterDrumVoice("crash", func(sr float64) DrumVoice { return newCymbal("crash", sr, 1.8, 0.02) })
	RegisterDrumVoice("splash", func(sr float64) DrumVoice { return newCymbal("splash", sr, 0.55, 0.004) })
}

func newCymbal(typ string, sr, decay, swell float64) *cymbal {
	c := &cymbal{}
	c.init(typ, sr,
		pspec("tone", "Tone", 0, 1, 0.5, "", false),
		pspec("decay", "Decay", 0.15, 3, decay, "s", true),
		pspec("brightness", "Brightness", 0, 1, 0.5, "", false),
		pspec("swell", "Swell", 0, 0.25, swell, "s", false),
		levelSpec(),
	)
	return c
}

func (c *cymbal) refresh() {
	c.metal.setFreq(c.ratio*1.15, c.sr)
	b := c.v(cyBright)
	c.hp.SetAt((2500+4000*b)*c.ratio, 0, c.sr)
	c.lp.SetAt((5500+7500*c.v(cyTone))*c.ratio, 0.1, c.sr)
	c.noiseMix = 0.35 + 0.4*b
	c.body.setDecay(c.v(cyDecay), c.sr)
	c.level = c.v(cyLevel)
}

// Trigger starts a hit.
func (c *cymbal) Trigger(velocity, pitchSemis float64) {
	c.begin(velocity, pitchSemis)
	c.refresh()
	c.fast.start(0, 0.12, c.sr)
	c.body.start(c.v(cySwell), c.v(cyDecay), c.sr)
}

// Process adds the cymbal into buf.
func (c *cymbal) Process(buf [][2]float32) {
	if !c.active {
		return
	}
	c.refresh()
	gain := c.level * c.vel * 1.9
	for i := range buf {
		src := c.metal.next()*0.6 + c.noise.Next()*c.noiseMix*0.6
		_, _, hp := c.hp.Process(src)
		lp, _, _ := c.lp.Process(hp)
		env := 0.45*c.fast.next() + 0.55*c.body.next()
		addMono(&buf[i], softLimit(lp*env*gain))
		if !c.body.alive() {
			c.active = false
			return
		}
	}
}

// Reset silences the cymbal.
func (c *cymbal) Reset() {
	c.resetBase()
	c.metal.reset()
	c.hp.Reset()
	c.lp.Reset()
	c.fast.kill()
	c.body.kill()
}

// ride is a ride cymbal: a quiet metallic wash, a pinged bell made of two
// sine partials around 3.2 kHz, and slowly modulated noise shimmer.
type ride struct {
	dvBase
	metal         metalSource
	bp, hp, shBP  dsp.SVF
	wash, ping    dvEnv
	shimmer       dvEnv
	ph1, ph2, lfo float64
	level, bell   float64
	inc1, inc2    float64
	lfoInc        float64
}

const (
	rdTone = iota
	rdBell
	rdDecay
	rdLevel
)

func init() {
	RegisterDrumVoice("ride", func(sr float64) DrumVoice { return newRide(sr) })
}

func newRide(sr float64) *ride {
	r := &ride{}
	r.init("ride", sr,
		pspec("tone", "Tone", 0, 1, 0.5, "", false),
		pspec("bell", "Bell", 0, 1, 0.5, "", false),
		pspec("decay", "Decay", 0.3, 2.5, 1.2, "s", true),
		levelSpec(),
	)
	r.lfoInc = 5.5 / sr
	return r
}

func (r *ride) refresh() {
	r.metal.setFreq(r.ratio*1.3, r.sr)
	r.bp.SetAt(5500*math.Pow(2, r.v(rdTone))*r.ratio, 0.25, r.sr)
	r.hp.SetAt(3500, 0, r.sr)
	r.shBP.SetAt(9000*r.ratio, 0.4, r.sr)
	d := r.v(rdDecay)
	r.wash.setDecay(d, r.sr)
	r.shimmer.setDecay(d*0.8, r.sr)
	r.ping.setDecay(0.3+0.2*d, r.sr)
	r.bell = r.v(rdBell)
	r.level = r.v(rdLevel)
	nyq := 0.45 / r.sr
	r.inc1 = math.Min(3200*r.ratio/r.sr, nyq)
	r.inc2 = math.Min(3200*1.505*r.ratio/r.sr, nyq)
}

// Trigger starts a ride hit.
func (r *ride) Trigger(velocity, pitchSemis float64) {
	r.begin(velocity, pitchSemis)
	r.refresh()
	r.wash.start(0.0005, r.v(rdDecay), r.sr)
	r.shimmer.start(0.003, r.v(rdDecay)*0.8, r.sr)
	r.ping.start(0, 0.3+0.2*r.v(rdDecay), r.sr)
}

// Process adds the ride into buf.
func (r *ride) Process(buf [][2]float32) {
	if !r.active {
		return
	}
	r.refresh()
	gain := r.level * r.vel * 0.85
	for i := range buf {
		_, bp, _ := r.bp.Process(r.metal.next())
		_, _, hp := r.hp.Process(bp)
		_, sh, _ := r.shBP.Process(r.noise.Next())
		r.lfo += r.lfoInc
		if r.lfo >= 1 {
			r.lfo--
		}
		am := 0.75 + 0.25*math.Sin(2*math.Pi*r.lfo)
		r.ph1 += r.inc1
		r.ph2 += r.inc2
		if r.ph1 >= 1 {
			r.ph1--
		}
		if r.ph2 >= 1 {
			r.ph2--
		}
		ping := r.ping.next()
		bell := (math.Sin(2*math.Pi*r.ph1) + 0.6*math.Sin(2*math.Pi*r.ph2)) * ping * r.bell * 0.28
		out := hp*r.wash.next()*1.1 + sh*am*r.shimmer.next()*0.5 + bell
		addMono(&buf[i], softLimit(out*gain))
		if !r.wash.alive() {
			r.active = false
			return
		}
	}
}

// Reset silences the ride.
func (r *ride) Reset() {
	r.resetBase()
	r.metal.reset()
	r.bp.Reset()
	r.hp.Reset()
	r.shBP.Reset()
	r.wash.kill()
	r.ping.kill()
	r.shimmer.kill()
	r.ph1, r.ph2, r.lfo = 0, 0, 0
}
