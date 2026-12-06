package engine

import "math"

const limiterCeil = 0.98

var limiterRelease = 1 - math.Exp(-1/(0.1*SampleRate))

// limiter is the fixed final master stage: an instant-attack peak limiter
// followed by a hard clip guard. It also zeroes NaN and Inf.
type limiter struct {
	gain float64
	// reduction is the largest 1-gain since takeReduction (analysis tap).
	reduction float64
}

// takeReduction returns and clears the largest gain reduction (0..1) applied.
func (m *limiter) takeReduction() float64 {
	r := m.reduction
	m.reduction = 0
	return r
}

func newLimiter() limiter { return limiter{gain: 1} }

func (m *limiter) process(l, r float64) (float64, float64) {
	if l-l != 0 {
		l = 0
	}
	if r-r != 0 {
		r = 0
	}
	peak := math.Max(math.Abs(l), math.Abs(r))
	target := 1.0
	if peak > limiterCeil {
		target = limiterCeil / peak
	}
	if target < m.gain {
		m.gain = target
	} else {
		m.gain += (target - m.gain) * limiterRelease
	}
	if r := 1 - m.gain; r > m.reduction {
		m.reduction = r
	}
	l = clamp(l*m.gain, -limiterCeil, limiterCeil)
	r = clamp(r*m.gain, -limiterCeil, limiterCeil)
	return l, r
}
