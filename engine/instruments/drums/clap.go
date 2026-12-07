package drums

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
)

// clap is a 909-style hand clap: three rapid band-passed noise bursts
// followed by a longer band-passed noise tail.
type clap struct {
	dvBase
	bp, hp dsp.SVF
	burst  dvEnv
	tail   dvEnv

	n         int // samples since trigger
	spacing   int // samples between bursts
	tailAt    int
	burstT60  float64
	tailLevel float64
	level     float64
}

const (
	clapTone = iota
	clapSpread
	clapDecay
	clapLevel
)

func init() {
	RegisterDrumVoice("clap", func(sr float64) DrumVoice { return newClap(sr) })
}

func newClap(sr float64) *clap {
	c := &clap{}
	c.init("clap", sr,
		pspec("tone", "Tone", 0, 1, 0.5, "", false),
		pspec("spread", "Spread", 4, 25, 10, "ms", false),
		pspec("decay", "Decay", 0.08, 0.8, 0.25, "s", true),
		levelSpec(),
	)
	return c
}

func (c *clap) refresh() {
	freq := 900 * math.Pow(2, 1.4*c.v(clapTone)) * c.ratio // 900 Hz .. ~2.4 kHz
	c.bp.SetAt(freq, 0.55, c.sr)
	c.hp.SetAt(400, 0, c.sr)
	c.spacing = max(1, int(c.v(clapSpread)*1e-3*c.sr))
	c.tailAt = 3 * c.spacing
	c.burstT60 = c.v(clapSpread) * 1e-3 * 1.1
	c.burst.setDecay(c.burstT60, c.sr)
	c.tail.setDecay(c.v(clapDecay), c.sr)
	c.level = c.v(clapLevel)
}

// Trigger starts a clap.
func (c *clap) Trigger(velocity, pitchSemis float64) {
	c.begin(velocity, pitchSemis)
	c.refresh()
	c.n = 0
	c.burst.start(0, c.burstT60, c.sr)
	c.tail.kill()
}

// Process adds the clap into buf.
func (c *clap) Process(buf [][2]float32) {
	if !c.active {
		return
	}
	c.refresh()
	gain := c.level * c.vel * 1.7
	for i := range buf {
		if c.n < c.tailAt && c.n%c.spacing == 0 && c.n > 0 {
			c.burst.start(0, c.burstT60, c.sr)
		}
		if c.n == c.tailAt {
			c.tail.start(0, c.v(clapDecay), c.sr)
		}
		c.n++
		_, bp, _ := c.bp.Process(c.noise.Next())
		_, _, hp := c.hp.Process(bp)
		env := c.burst.next()
		if c.n > c.tailAt {
			env = env*0.7 + c.tail.next()*0.8
		}
		addMono(&buf[i], softLimit(hp*env*gain))
		if c.n > c.tailAt && !c.tail.alive() {
			c.active = false
			return
		}
	}
}

// Reset silences the clap.
func (c *clap) Reset() {
	c.resetBase()
	c.bp.Reset()
	c.hp.Reset()
	c.burst.kill()
	c.tail.kill()
}
