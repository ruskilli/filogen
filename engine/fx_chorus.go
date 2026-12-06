package engine

import "math"

const (
	choRate = iota
	choDepth
	choVoices
	choSpread
	choMix
)

const (
	choBaseMs   = 14.0 // centre delay of every voice at depth 0
	choOffsetMs = 3.0  // static offset between outer voices, scaled by depth
	choSweepMs  = 4.0  // LFO excursion at depth 1
	choMaxVoice = 3
)

// chorus runs 1-3 modulated delay voices per channel and averages them. The
// voices' LFOs are spread evenly in phase, and the right channel's LFOs run
// ahead of the left by up to half a cycle (spread), widening a mono source.
// At depth 0 all voices sit at the same 14 ms delay, so mix 1 is a pure
// delayed passthrough.
type chorus struct {
	base
	sr    float64
	delay [2]ringDelay
	phase float64
}

func init() {
	RegisterEffect("chorus", func(sr float64) Effect {
		c := &chorus{sr: sr}
		maxSamples := int((choBaseMs + choOffsetMs + choSweepMs + 2) * 1e-3 * sr)
		c.delay[0] = newRingDelay(maxSamples)
		c.delay[1] = newRingDelay(maxSamples)
		c.init("chorus", Processor,
			ParamSpec{Name: "rate", Label: "Rate", Min: 0.05, Max: 5, Default: 0.6, Unit: "Hz", Log: true},
			ParamSpec{Name: "depth", Label: "Depth", Min: 0, Max: 1, Default: 0.5},
			ParamSpec{Name: "voices", Label: "Voices", Min: 1, Max: choMaxVoice, Default: 2},
			ParamSpec{Name: "spread", Label: "Stereo spread", Min: 0, Max: 1, Default: 0.6},
			mixSpec(0.5))
		return c
	})
}

func (c *chorus) Reset() {
	c.delay[0].reset()
	c.delay[1].reset()
	c.phase = 0
}

func (c *chorus) Process(buf [][2]float32) {
	mix := c.v(choMix)
	rate, depth, spread := c.v(choRate), c.v(choDepth), c.v(choSpread)
	n := int(math.Round(c.v(choVoices)))
	n = max(1, min(choMaxVoice, n))
	inc := rate / c.sr
	msToSamples := 1e-3 * c.sr
	var off [choMaxVoice]float64 // static delay offset per voice, samples
	var vph [choMaxVoice]float64 // LFO phase offset per voice, cycles
	for k := 0; k < n; k++ {
		vph[k] = float64(k) / float64(n)
		if n > 1 {
			off[k] = (float64(k)/float64(n-1) - 0.5) * 2 * choOffsetMs * depth * msToSamples
		}
	}
	centre := choBaseMs * msToSamples
	sweep := choSweepMs * depth * msToSamples
	rightLead := 0.5 * spread
	norm := 1 / float64(n)

	for i := range buf {
		c.phase += inc
		c.phase -= math.Floor(c.phase)
		for ch := 0; ch < 2; ch++ {
			x := finite(float64(buf[i][ch]))
			ph := c.phase
			if ch == 1 {
				ph += rightLead
			}
			var wet float64
			for k := 0; k < n; k++ {
				d := centre + off[k] + sweep*lfoSin(ph+vph[k])
				wet += c.delay[ch].read(d)
			}
			c.delay[ch].write(x)
			buf[i][ch] = mixInto(float64(buf[i][ch]), wet*norm, mix)
		}
	}
}
