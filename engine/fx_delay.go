package engine

import "math"

const (
	dlyTime = iota
	dlyFeedback
	dlyPingPong
	dlyTone
	dlyWow
	dlyMix
)

const (
	dlySlew    = 0.0003 // per-sample glide toward a new time (about 75 ms)
	dlyMaxMs   = 2000.0
	dlyWowRel  = 0.006 // wow excursion as a fraction of the delay time at wow 1
	dlyWowRate = 0.5   // Hz
	dlyFlutter = 5.3   // Hz, a tenth of the wow depth
)

// delay is a stereo feedback echo. Time changes glide (a tape-style pitch
// bend rather than a click). Each repeat passes a low-pass (tone) and a
// soft clip in the feedback loop, so the loop stays bounded at feedback
// 0.95 and the repeats darken. Ping-pong routes the repeats across channels
// (at 1 the input enters the left line only and repeats alternate sides).
// Wow adds a slow, slightly different pitch wobble on each channel.
type delay struct {
	base
	sr       float64
	line     [2]ringDelay
	lp       [2]SVF
	cur      float64 // current (glided) delay, samples
	primed   bool
	wowPh    float64
	flutterP float64
}

func init() {
	RegisterEffect("delay", func(sr float64) Effect {
		d := &delay{sr: sr}
		size := int(dlyMaxMs*1e-3*sr*(1+dlyWowRel*1.1)) + 4
		d.line[0] = newRingDelay(size)
		d.line[1] = newRingDelay(size)
		d.init("delay", Processor,
			ParamSpec{Name: "time", Label: "Time", Min: 10, Max: dlyMaxMs, Default: 375, Unit: "ms", Log: true},
			ParamSpec{Name: "feedback", Label: "Feedback", Min: 0, Max: 0.95, Default: 0.4},
			ParamSpec{Name: "pingpong", Label: "Ping-pong", Min: 0, Max: 1, Default: 0.5},
			ParamSpec{Name: "tone", Label: "Tone", Min: 500, Max: 16000, Default: 3500, Unit: "Hz", Log: true},
			ParamSpec{Name: "wow", Label: "Wow", Min: 0, Max: 1, Default: 0.2},
			mixSpec(0.3))
		return d
	})
}

func (d *delay) Reset() {
	d.line[0].reset()
	d.line[1].reset()
	d.lp[0].Reset()
	d.lp[1].Reset()
	d.primed = false
	d.wowPh, d.flutterP = 0, 0
}

func (d *delay) Process(buf [][2]float32) {
	mix := d.v(dlyMix)
	target := d.v(dlyTime) * 1e-3 * d.sr
	fb := d.v(dlyFeedback)
	pp := d.v(dlyPingPong)
	wow := d.v(dlyWow)
	d.lp[0].SetAt(d.v(dlyTone), 0, d.sr)
	d.lp[1].SetAt(d.v(dlyTone), 0, d.sr)
	if !d.primed {
		d.cur, d.primed = target, true
	}
	wowInc, flutInc := dlyWowRate/d.sr, dlyFlutter/d.sr

	for i := range buf {
		d.cur += (target - d.cur) * dlySlew
		d.wowPh += wowInc
		d.wowPh -= math.Floor(d.wowPh)
		d.flutterP += flutInc
		d.flutterP -= math.Floor(d.flutterP)
		mod := wow * dlyWowRel * d.cur
		dL := d.cur + mod*(lfoSin(d.wowPh)+0.1*lfoSin(d.flutterP))
		dR := d.cur + mod*(lfoSin(d.wowPh+0.13)+0.1*lfoSin(d.flutterP+0.31))

		outL, outR := d.line[0].read(dL), d.line[1].read(dR)
		lpL, _, _ := d.lp[0].Process(outL)
		lpR, _, _ := d.lp[1].Process(outR)
		fbL, fbR := math.Tanh(lpL), math.Tanh(lpR)

		dryL, dryR := float64(buf[i][0]), float64(buf[i][1])
		xL, xR := finite(dryL), finite(dryR)
		mid := 0.5 * (xL + xR)
		d.line[0].write((1-pp)*xL + pp*mid + fb*((1-pp)*fbL+pp*fbR))
		d.line[1].write((1-pp)*xR + fb*((1-pp)*fbR+pp*fbL))

		buf[i][0] = mixInto(dryL, outL, mix)
		buf[i][1] = mixInto(dryR, outR, mix)
	}
}
