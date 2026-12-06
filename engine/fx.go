package engine

import "math"

// FXParams configures the master lo-fi chain. Every amount is in [0,1].
type FXParams struct {
	WowFlutter float64 // tape pitch wobble
	Tone       float64 // master low-pass: 0 dark .. 1 open
	Crush      float64 // bit/sample-rate reduction, 0 = clean
	Vinyl      float64 // crackle and hiss
	Saturation float64 // tanh drive
}

const (
	delayLen       = 1024
	delayBase      = 128.0
	limiterCeil    = 0.98
	crackleDensity = 25.0 // events per second at Vinyl = 1
)

var limiterRelease = 1 - math.Exp(-1/(0.1*SampleRate))

type delayLine struct {
	buf [delayLen]float64
	pos int
}

// process writes x and reads back the signal delay samples ago (linear interpolation).
func (d *delayLine) process(x, delay float64) float64 {
	d.buf[d.pos] = x
	rp := float64(d.pos) - delay
	if rp < 0 {
		rp += delayLen
	}
	i := int(rp)
	frac := rp - float64(i)
	a := d.buf[i&(delayLen-1)]
	b := d.buf[(i+1)&(delayLen-1)]
	d.pos = (d.pos + 1) & (delayLen - 1)
	return a + (b-a)*frac
}

// fx is the master effects chain: wow/flutter, bit-crush, tone, saturation,
// vinyl and a final limiter.
type fx struct {
	p                  FXParams
	delay              [2]delayLine
	wowPh, flutPh      float64
	drift, driftTarget float64
	driftCount         int
	tone               [2]SVF
	crushOn            bool
	bitLevels, holdInc float64
	holdPh             float64
	held               [2]float64
	satDrive, satNorm  float64
	crackle            float64
	noise              Noise
	limGain            float64
}

func newFX() *fx {
	return &fx{noise: NewNoise(77), limGain: 1}
}

func (f *fx) configure(p FXParams) {
	f.p = p
	cut := 600 * math.Pow(20000.0/600, p.Tone)
	f.tone[0].Set(cut, 0)
	f.tone[1].Set(cut, 0)
	f.crushOn = p.Crush > 0.001
	f.bitLevels = math.Exp2(16 - 11*p.Crush - 1)
	f.holdInc = 1 / (1 + 14*p.Crush)
	f.satDrive = 0.01 + 4*p.Saturation
	f.satNorm = 1 / math.Tanh(f.satDrive)
}

func (f *fx) wobble() float64 {
	p := f.p.WowFlutter
	f.wowPh = wrap(f.wowPh + 0.55/SampleRate)
	f.flutPh = wrap(f.flutPh + 6.3/SampleRate)
	if f.driftCount--; f.driftCount <= 0 {
		f.driftCount = SampleRate / 2
		f.driftTarget = f.noise.Next()
	}
	f.drift += (f.driftTarget - f.drift) * 1e-4
	return delayBase + p*(60*math.Sin(2*math.Pi*f.wowPh)+2*math.Sin(2*math.Pi*f.flutPh)+25*f.drift)
}

func (f *fx) process(l, r float64) (float64, float64) {
	d := f.wobble()
	in := [2]float64{l, r}
	// right channel reads with a slightly different modulation phase
	in[0] = f.delay[0].process(in[0], d)
	in[1] = f.delay[1].process(in[1], d+f.p.WowFlutter*3*math.Sin(2*math.Pi*f.wowPh*2))

	if f.crushOn {
		f.holdPh += f.holdInc
		if f.holdPh >= 1 {
			f.holdPh--
			for c := range in {
				f.held[c] = math.Round(in[c]*f.bitLevels) / f.bitLevels
			}
		}
		in = f.held
	}

	in[0], _, _ = f.tone[0].Process(in[0])
	in[1], _, _ = f.tone[1].Process(in[1])

	for c := range in {
		in[c] = math.Tanh(in[c]*f.satDrive) * f.satNorm
	}

	if v := f.p.Vinyl; v > 0 {
		if f.noise.Next01() < v*crackleDensity/SampleRate {
			amp := 0.05 + 0.25*f.noise.Next01()
			if f.noise.Next01() < 0.05 {
				amp = 0.5
			}
			f.crackle = amp * v * math.Copysign(1, f.noise.Next())
		}
		f.crackle *= 0.8
		in[0] += f.crackle + f.noise.Next()*0.004*v
		in[1] += f.crackle*0.85 + f.noise.Next()*0.004*v
	}

	return f.limit(in[0], in[1])
}

// limit is an instant-attack peak limiter followed by a hard clip guard.
func (f *fx) limit(l, r float64) (float64, float64) {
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
	if target < f.limGain {
		f.limGain = target
	} else {
		f.limGain += (target - f.limGain) * limiterRelease
	}
	l = clamp(l*f.limGain, -limiterCeil, limiterCeil)
	r = clamp(r*f.limGain, -limiterCeil, limiterCeil)
	return l, r
}
