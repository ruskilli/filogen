package engine

import "math"

const (
	crushBits = iota
	crushDown
	crushMix
)

// crush is a sample-and-hold bit/sample-rate reducer.
type crush struct {
	base
	phase float64
	held  [2]float64
}

func init() {
	RegisterEffect("crush", func(float64) Effect {
		c := &crush{}
		c.init("crush", Processor,
			ParamSpec{Name: "bits", Label: "Bits", Min: 2, Max: 16, Default: 10},
			ParamSpec{Name: "downsample", Label: "Downsample", Min: 1, Max: 32, Default: 3, Unit: "x", Log: true},
			mixSpec(1))
		return c
	})
}

func (c *crush) Reset() { c.phase, c.held = 0, [2]float64{} }

func (c *crush) Process(buf [][2]float32) {
	mix := c.v(crushMix)
	levels := math.Exp2(c.v(crushBits) - 1)
	inc := 1 / c.v(crushDown)
	for i := range buf {
		c.phase += inc
		if c.phase >= 1 {
			c.phase--
			for ch := 0; ch < 2; ch++ {
				c.held[ch] = math.Round(float64(buf[i][ch])*levels) / levels
			}
		}
		for ch := 0; ch < 2; ch++ {
			buf[i][ch] = mixInto(float64(buf[i][ch]), c.held[ch], mix)
		}
	}
}
