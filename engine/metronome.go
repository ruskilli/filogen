package engine

import "math"

// MetronomeParams controls the monitor-only click track. The click is mixed
// after the master FX chain and is never part of RenderBars, WAV export or
// filogen-render output.
type MetronomeParams struct {
	On      bool    // click on every quarter note while playing
	Level   float64 // 0..1
	CountIn bool    // one bar of clicks before the pattern starts on Play; audible even when On is false
}

const (
	clickAccentHz = 1600
	clickNormalHz = 1000
	clickSeconds  = 0.025 // keep in sync with the sample count in trigger
)

// click is a single short sine blip voice (no allocation, no DC).
type click struct {
	phase, inc float64
	env, coef  float64
	amp        float64
	pos, n     int
}

const clickAttackSamples = SampleRate / 2000 // 0.5 ms

func (c *click) trigger(accent bool, level float64) {
	hz := float64(clickNormalHz)
	if accent {
		hz = clickAccentHz
	}
	c.inc = 2 * math.Pi * hz / SampleRate
	c.phase = 0
	c.env = 1
	c.coef = decayCoef(clickSeconds / 2) // -40 dB at half length, about -80 dB at the end
	c.amp = 0.8 * level
	c.pos = 0
	c.n = SampleRate * 25 / 1000
}

func (c *click) next() float64 {
	if c.pos >= c.n {
		return 0
	}
	g := 1.0
	if c.pos < clickAttackSamples {
		g = float64(c.pos) / clickAttackSamples // starts at exactly 0
	} else {
		c.env *= c.coef
		g = c.env
	}
	v := math.Sin(c.phase) * g * c.amp
	c.phase += c.inc
	c.pos++
	return v
}
