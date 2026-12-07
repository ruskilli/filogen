package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	coThreshold = iota
	coRatio
	coAttack
	coRelease
	coKnee
	coMakeup
	coDetector
	coMix
)

// compressor is a stereo-linked feed-forward compressor. The detector blends
// a peak follower with an RMS follower (both read a sine's peak level, so they
// agree on steady tones); the gain computer has a soft knee and the gain
// reduction is smoothed in dB with separate attack and release.
type compressor struct {
	base
	sr     float64
	peak   float64 // peak follower, linear
	meanSq float64 // mean square follower
	gr     float64 // smoothed gain reduction in dB, <= 0
}

func init() {
	fx.RegisterEffect("compressor", func(sr float64) fx.Effect {
		c := &compressor{sr: sr}
		c.init("compressor", fx.Processor,
			param.ParamSpec{Name: "threshold", Label: "Threshold", Min: -60, Max: 0, Default: -18, Unit: "dB"},
			param.ParamSpec{Name: "ratio", Label: "Ratio", Min: 1, Max: 20, Default: 4, Log: true},
			param.ParamSpec{Name: "attack", Label: "Attack", Min: 0.1, Max: 100, Default: 10, Unit: "ms", Log: true},
			param.ParamSpec{Name: "release", Label: "Release", Min: 10, Max: 1000, Default: 120, Unit: "ms", Log: true},
			param.ParamSpec{Name: "knee", Label: "Knee", Min: 0, Max: 24, Default: 6, Unit: "dB"},
			param.ParamSpec{Name: "makeup", Label: "Makeup", Min: 0, Max: 10, Default: 0, Unit: "dB"},
			param.ParamSpec{Name: "rms", Label: "RMS blend", Min: 0, Max: 1, Default: 0.5},
			fx.MixSpec(1))
		return c
	})
}

func (c *compressor) Reset() { c.peak, c.meanSq, c.gr = 0, 0, 0 }

// compReduction returns the gain change in dB (<= 0) for an input level in dB.
func compReduction(level, thr, ratio, knee float64) float64 {
	over := level - thr
	slope := 1/ratio - 1
	switch {
	case 2*over < -knee:
		return 0
	case 2*over <= knee:
		d := over + knee/2
		return slope * d * d / (2 * knee)
	}
	return slope * over
}

func (c *compressor) Process(buf [][2]float32) {
	mix := c.v(coMix)
	thr, ratio, knee := c.v(coThreshold), c.v(coRatio), c.v(coKnee)
	atk := math.Exp(-1 / (c.v(coAttack) * 0.001 * c.sr))
	rel := math.Exp(-1 / (c.v(coRelease) * 0.001 * c.sr))
	makeup := c.v(coMakeup)
	blend := c.v(coDetector)
	peakDecay := math.Exp(-1 / (0.03 * c.sr))
	rmsCoef := math.Exp(-1 / (0.03 * c.sr))
	for i := range buf {
		l := sanitize(float64(buf[i][0]))
		r := sanitize(float64(buf[i][1]))
		p := math.Max(math.Abs(l), math.Abs(r))
		c.peak = math.Max(p, c.peak*peakDecay)
		c.meanSq = rmsCoef*c.meanSq + (1-rmsCoef)*p*p
		det := (1-blend)*c.peak + blend*math.Sqrt2*math.Sqrt(c.meanSq)
		level := 20 * math.Log10(math.Max(det, 1e-9))
		target := compReduction(level, thr, ratio, knee)
		if target < c.gr {
			c.gr = atk*c.gr + (1-atk)*target
		} else {
			c.gr = rel*c.gr + (1-rel)*target
		}
		g := dbToLin(c.gr + makeup)
		buf[i][0] = fx.MixInto(float64(buf[i][0]), l*g, mix)
		buf[i][1] = fx.MixInto(float64(buf[i][1]), r*g, mix)
	}
}
