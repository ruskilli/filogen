package processors

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
)

// Shared building blocks of the drive effects (overdrive, distortion, fuzz):
// a half-band oversampler, a DC blocker and an automatic makeup estimate.

const halfbandTaps = 64

// halfbandCoef is a linear-phase Kaiser low-pass (cutoff 0.221 of the rate it
// runs at, about 60 dB stop-band) that serves as both the interpolation and the
// decimation filter of one 2x stage. Its coefficients sum to 1.
var halfbandCoef [halfbandTaps]float64

func init() {
	const fc, beta = 0.221, 5.65
	mid := float64(halfbandTaps-1) / 2
	var sum float64
	for j := range halfbandCoef {
		d := float64(j) - mid
		sinc := 2 * fc
		if d != 0 {
			sinc = math.Sin(2*math.Pi*fc*d) / (math.Pi * d)
		}
		r := d / mid
		w := besselI0(beta*math.Sqrt(1-r*r)) / besselI0(beta)
		halfbandCoef[j] = sinc * w
		sum += halfbandCoef[j]
	}
	for j := range halfbandCoef {
		halfbandCoef[j] /= sum
	}
}

func besselI0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; k < 40; k++ {
		term *= (x / (2 * float64(k))) * (x / (2 * float64(k)))
		sum += term
	}
	return sum
}

// halfband is one 2x polyphase interpolator plus decimator stage.
type halfband struct {
	up [halfbandTaps / 2]float64
	dn [halfbandTaps]float64
}

// interp turns one input sample into two output samples at twice the rate.
func (h *halfband) interp(x float64) (even, odd float64) {
	copy(h.up[1:], h.up[:len(h.up)-1])
	h.up[0] = x
	for k, v := range h.up {
		even += halfbandCoef[2*k] * v
		odd += halfbandCoef[2*k+1] * v
	}
	return 2 * even, 2 * odd
}

// decim low-passes and drops every second sample: a then b in, one out.
func (h *halfband) decim(a, b float64) float64 {
	copy(h.dn[2:], h.dn[:len(h.dn)-2])
	h.dn[0], h.dn[1] = b, a
	var sum float64
	for j, v := range h.dn {
		sum += halfbandCoef[j] * v
	}
	return sum
}

// oversampler runs a nonlinearity at 2x or 4x (two cascaded stages). Call up,
// apply the nonlinearity to out[:factor], then call down.
type oversampler struct {
	factor int
	s1, s2 halfband
}

func (o *oversampler) up(x float64, out *[4]float64) {
	a, b := o.s1.interp(x)
	if o.factor == 2 {
		out[0], out[1] = a, b
		return
	}
	out[0], out[1] = o.s2.interp(a)
	out[2], out[3] = o.s2.interp(b)
}

func (o *oversampler) down(in *[4]float64) float64 {
	if o.factor == 2 {
		return o.s1.decim(in[0], in[1])
	}
	a := o.s2.decim(in[0], in[1])
	b := o.s2.decim(in[2], in[3])
	return o.s1.decim(a, b)
}

func (o *oversampler) reset() { *o = oversampler{factor: o.factor} }

// dcBlock is a one-pole DC blocker (about 20 Hz at 44.1 kHz).
type dcBlock struct{ x1, y1 float64 }

func (d *dcBlock) process(x float64) float64 {
	y := x - d.x1 + 0.998*d.y1
	d.x1, d.y1 = x, y
	return y
}

// dbToLin converts decibels to a linear gain.
func dbToLin(db float64) float64 { return math.Pow(10, db/20) }

// sanitize maps NaN and Inf to 0.
func sanitize(x float64) float64 {
	if x-x != 0 {
		return 0
	}
	return x
}

// autoMakeup returns the gain that brings the RMS of the nonlinearity f, fed
// with a 0.3-peak sine, back to that sine's RMS, so raising the drive does not
// raise the loudness. It is bounded to [0.05, 1].
func autoMakeup(f func(float64) float64) float64 {
	const a, n = 0.3, 32
	var sum, sq float64
	for i := 0; i < n; i++ {
		y := f(a * math.Sin(2*math.Pi*float64(i)/n))
		sum += y
		sq += y * y
	}
	mean := sum / n
	rms := math.Sqrt(math.Max(sq/n-mean*mean, 0))
	if rms < 1e-6 {
		return 1
	}
	return dsp.Clamp(a/math.Sqrt2/rms, 0.05, 1)
}
