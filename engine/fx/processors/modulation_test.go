package processors

import (
	"math"
	"reflect"
	"testing"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
)

var modulationTypes = []string{"chorus", "delay", "flanger", "phaser", "reverb", "tremolo"}

func monoImpulse(n int) [][2]float32 {
	b := make([][2]float32, n)
	b[0] = [2]float32{1, 1}
	return b
}

func rmsRange(b [][2]float32, from, to int) float64 {
	_, rms, _ := stats(b[from:to])
	return rms
}

func TestModulationEffectsRegistered(t *testing.T) {
	have := map[string]bool{}
	for _, typ := range fx.EffectTypes() {
		have[typ] = true
	}
	for _, typ := range modulationTypes {
		if !have[typ] {
			t.Errorf("%s not registered", typ)
		}
		if e := newTestEffect(t, typ); e.Kind() != fx.Processor {
			t.Errorf("%s should be a processor", typ)
		}
	}
}

func TestModulationEffectsSurviveExtremeAndBadParams(t *testing.T) {
	for _, typ := range modulationTypes {
		for _, corner := range []string{"min", "max", "nan", "inf"} {
			e := newTestEffect(t, typ)
			for _, p := range e.Params() {
				switch corner {
				case "min":
					e.Set(p.Name, p.Min)
				case "max":
					e.Set(p.Name, p.Max)
				case "nan":
					e.Set(p.Name, math.NaN())
				case "inf":
					e.Set(p.Name, math.Inf(1))
					e.Set(p.Name, math.Inf(-1))
				}
			}
			clean := sineBlock(220, 0.9, dsp.SampleRate)
			processBlocks(e, clean)
			peak, _, ok := stats(clean)
			if !ok || peak > 6 {
				t.Errorf("%s corner=%s: finite=%v peak=%v", typ, corner, ok, peak)
			}
		}
	}
}

func TestModulationEffectsSanitizeNonFiniteInput(t *testing.T) {
	for _, typ := range modulationTypes {
		e := newTestEffect(t, typ)
		e.Set("mix", 1)
		src := sineBlock(220, 0.5, 2048)
		src[10] = [2]float32{float32(math.NaN()), float32(math.Inf(1))}
		processBlocks(e, src)
		// wet state must not be poisoned: later clean input stays finite
		clean := sineBlock(220, 0.5, 4096)
		processBlocks(e, clean)
		if _, _, ok := stats(clean); !ok {
			t.Errorf("%s: NaN input poisoned the state", typ)
		}
	}
}

func TestModulationEffectsResetIsDeterministic(t *testing.T) {
	for _, typ := range modulationTypes {
		e := newTestEffect(t, typ)
		first := sineBlock(330, 0.5, 20000)
		processBlocks(e, first)
		e.Reset()
		second := sineBlock(330, 0.5, 20000)
		processBlocks(e, second)
		if !reflect.DeepEqual(first, second) {
			t.Errorf("%s: output differs after Reset", typ)
		}
	}
}

func TestDelayEchoesAtSetTimeAndDecays(t *testing.T) {
	const ms, fb = 100.0, 0.5
	e := newTestEffect(t, "delay")
	e.Set("time", ms)
	e.Set("feedback", fb)
	e.Set("pingpong", 0)
	e.Set("wow", 0)
	e.Set("tone", 16000)
	e.Set("mix", 1)
	n := int(ms * 1e-3 * dsp.SampleRate)
	buf := monoImpulse(5*n + 100)
	processBlocks(e, buf)

	peakNear := func(centre int) float64 {
		var p float64
		for i := centre - 1; i <= centre+1; i++ {
			p = math.Max(p, math.Abs(float64(buf[i][0])))
		}
		return p
	}
	if p := peakNear(n); p < 0.9 {
		t.Fatalf("first echo missing at %d: %v", n, p)
	}
	e1, e2, e3 := peakNear(n), peakNear(2*n), peakNear(3*n)
	if !(e2 < e1 && e3 < e2 && e2 > 0.1) {
		t.Fatalf("echoes should decay with feedback: %v %v %v", e1, e2, e3)
	}
	for i := 1; i < n-2; i++ {
		if buf[i][0] != 0 {
			t.Fatalf("signal before the first echo at %d: %v", i, buf[i][0])
		}
	}
}

func TestDelayPingPongAlternatesSides(t *testing.T) {
	e := newTestEffect(t, "delay")
	e.Set("time", 50)
	e.Set("pingpong", 1)
	e.Set("feedback", 0.6)
	e.Set("wow", 0)
	e.Set("tone", 16000)
	e.Set("mix", 1)
	n := int(50e-3 * dsp.SampleRate)
	buf := monoImpulse(4*n + 10)
	processBlocks(e, buf)
	if math.Abs(float64(buf[n][0])) < 0.5 || math.Abs(float64(buf[n][1])) > 1e-6 {
		t.Fatalf("first echo should be left only: %v", buf[n])
	}
	var right, left float64
	for i := 2*n - 4; i <= 2*n+4; i++ {
		right = math.Max(right, math.Abs(float64(buf[i][1])))
		left = math.Max(left, math.Abs(float64(buf[i][0])))
	}
	if right < 0.1 || left > 1e-6 {
		t.Fatalf("second echo should be right only: L %v R %v", left, right)
	}
}

func TestDelayTimeChangeGlidesWithoutJump(t *testing.T) {
	e := newTestEffect(t, "delay")
	e.Set("wow", 0)
	e.Set("mix", 1)
	buf := sineBlock(200, 0.5, 20000)
	processBlocks(e, buf[:10000])
	e.Set("time", 1500)
	processBlocks(e, buf[10000:])
	var maxStep float64
	for i := 12000; i < len(buf); i++ {
		maxStep = math.Max(maxStep, math.Abs(float64(buf[i][0]-buf[i-1][0])))
	}
	if maxStep > 0.1 {
		t.Fatalf("time change produced a jump of %v", maxStep)
	}
}

func TestReverbTailDecaysToSilence(t *testing.T) {
	e := newTestEffect(t, "reverb")
	e.Set("size", 1)
	e.Set("mix", 1)
	buf := monoImpulse(25 * dsp.SampleRate)
	processBlocks(e, buf)
	early := rmsRange(buf, 0, dsp.SampleRate/2)
	at5 := rmsRange(buf, 5*dsp.SampleRate, 5*dsp.SampleRate+dsp.SampleRate/2)
	if early < 1e-3 {
		t.Fatalf("no reverb tail: early rms %v", early)
	}
	if at5 > early*0.05 {
		t.Fatalf("tail at 5 s (%v) not well below early (%v)", at5, early)
	}
	if late := rmsRange(buf, 24*dsp.SampleRate, 25*dsp.SampleRate); late > early*1e-3 {
		t.Fatalf("tail still audible after 24 s: %v", late)
	}
}

func TestReverbBoundedAtMaxSizeMinDamping(t *testing.T) {
	e := newTestEffect(t, "reverb")
	e.Set("size", 1)
	e.Set("damping", 0)
	e.Set("mix", 1)
	e.Set("lowcut", 20)
	e.Set("width", 1)
	buf := sineBlock(110, 1, 10*dsp.SampleRate)
	processBlocks(e, buf)
	peak, rms, ok := stats(buf)
	if !ok || peak > 6 || rms > 2 {
		t.Fatalf("finite=%v peak=%v rms=%v", ok, peak, rms)
	}
}

func TestReverbWetLevelIsSteadyAcrossSize(t *testing.T) {
	level := func(size float64) float64 {
		e := newTestEffect(t, "reverb")
		e.Set("size", size)
		e.Set("mix", 1)
		n := newNoiseBlock(6 * dsp.SampleRate)
		processBlocks(e, n)
		return rmsRange(n, 3*dsp.SampleRate, 6*dsp.SampleRate)
	}
	small, big := level(0.1), level(1)
	if r := big / small; r > 2.5 || r < 0.4 {
		t.Fatalf("wet level varies too much with size: %v vs %v", small, big)
	}
}

func newNoiseBlock(n int) [][2]float32 {
	nz := dsp.NewNoise(5)
	b := make([][2]float32, n)
	for i := range b {
		v := float32(0.3 * nz.Next())
		b[i] = [2]float32{v, v}
	}
	return b
}

func TestFlangerChorusDepthZeroIsPureDelay(t *testing.T) {
	cases := []struct {
		typ    string
		params map[string]float64
		delay  float64 // samples
	}{
		{"flanger", map[string]float64{"depth": 0, "feedback": 0, "delay": 3}, 3e-3 * dsp.SampleRate},
		{"chorus", map[string]float64{"depth": 0, "voices": 3}, 14e-3 * dsp.SampleRate},
	}
	for _, c := range cases {
		e := newTestEffect(t, c.typ)
		for k, v := range c.params {
			e.Set(k, v)
		}
		e.Set("mix", 1)
		src := newNoiseBlock(8192)
		buf := append([][2]float32(nil), src...)
		processBlocks(e, buf)
		d := int(c.delay)
		frac := float32(c.delay - float64(d))
		for i := d + 3; i < len(buf); i++ {
			want := src[i-d-1][0] + (src[i-d][0]-src[i-d-1][0])*(1-frac)
			if math.Abs(float64(buf[i][0]-want)) > 1e-5 {
				t.Fatalf("%s: sample %d = %v, want %v", c.typ, i, buf[i][0], want)
			}
		}
	}
}

func TestPhaserDepthZeroIsFlatMagnitude(t *testing.T) {
	e := newTestEffect(t, "phaser")
	e.Set("depth", 0)
	e.Set("feedback", 0)
	e.Set("mix", 1)
	for _, f := range []float64{150, 700, 3000} {
		e.Reset()
		buf := sineBlock(f, 0.5, dsp.SampleRate/2)
		processBlocks(e, buf)
		_, rms, _ := stats(buf[dsp.SampleRate/4:])
		if want := 0.5 / math.Sqrt2; math.Abs(rms-want) > 0.01 {
			t.Errorf("%v Hz: rms %v, want %v", f, rms, want)
		}
	}
}

func TestPhaserMixCreatesNotchesThatMove(t *testing.T) {
	e := newTestEffect(t, "phaser")
	e.Set("mix", 0.5)
	buf := sineBlock(700, 0.5, 2*dsp.SampleRate)
	processBlocks(e, buf)
	lo, hi := math.Inf(1), 0.0
	for s := 0; s < 20; s++ {
		r := rmsRange(buf, dsp.SampleRate/2+s*2000, dsp.SampleRate/2+s*2000+1500)
		lo, hi = math.Min(lo, r), math.Max(hi, r)
	}
	if hi < lo*1.3 {
		t.Fatalf("sweep should modulate level of a tone: %v..%v", lo, hi)
	}
}

func TestTremoloDepthOneReachesSilenceAndShapeSquares(t *testing.T) {
	e := newTestEffect(t, "tremolo")
	e.Set("rate", 5)
	e.Set("depth", 1)
	buf := make([][2]float32, dsp.SampleRate)
	for i := range buf {
		buf[i] = [2]float32{1, 1}
	}
	processBlocks(e, buf)
	lo, hi := 2.0, -1.0
	for _, f := range buf {
		lo, hi = math.Min(lo, float64(f[0])), math.Max(hi, float64(f[0]))
	}
	if lo > 0.01 || hi < 0.99 {
		t.Fatalf("sine depth 1 gain range %v..%v", lo, hi)
	}

	e.Reset()
	e.Set("shape", 1)
	buf = make([][2]float32, dsp.SampleRate)
	for i := range buf {
		buf[i] = [2]float32{1, 1}
	}
	processBlocks(e, buf)
	extreme := 0
	for _, f := range buf {
		if f[0] < 0.05 || f[0] > 0.95 {
			extreme++
		}
	}
	if extreme < len(buf)*8/10 {
		t.Fatalf("square shape should sit at the extremes, only %d of %d samples do", extreme, len(buf))
	}
}

func TestTremoloStereoAutoPans(t *testing.T) {
	e := newTestEffect(t, "tremolo")
	e.Set("depth", 1)
	e.Set("stereo", 1)
	buf := make([][2]float32, dsp.SampleRate)
	for i := range buf {
		buf[i] = [2]float32{1, 1}
	}
	processBlocks(e, buf)
	for _, f := range buf[1000:] {
		if sum := f[0] + f[1]; math.Abs(float64(sum)-1) > 1e-3 {
			t.Fatalf("auto-pan gains should sum to 1, got %v", sum)
		}
	}
}

func TestStereoEffectsWidenMonoInput(t *testing.T) {
	cases := map[string]map[string]float64{
		"chorus":  {"spread": 1, "depth": 1, "mix": 1},
		"flanger": {"stereo": 1, "depth": 1, "mix": 1},
		"phaser":  {"stereo": 1, "depth": 1, "mix": 1},
		"tremolo": {"stereo": 1, "depth": 1},
		"reverb":  {"width": 1, "mix": 1},
		"delay":   {"pingpong": 1, "mix": 1, "feedback": 0.6, "time": 60},
	}
	for typ, params := range cases {
		e := newTestEffect(t, typ)
		for k, v := range params {
			e.Set(k, v)
		}
		buf := sineBlock(440, 0.5, dsp.SampleRate)
		processBlocks(e, buf)
		var diff float64
		for _, f := range buf[dsp.SampleRate/2:] {
			diff += math.Abs(float64(f[0] - f[1]))
		}
		if diff/float64(dsp.SampleRate/2) < 1e-3 {
			t.Errorf("%s: mono input stayed mono (mean |L-R| = %v)", typ, diff/float64(dsp.SampleRate/2))
		}
	}
}

func TestReverbWidthZeroIsMono(t *testing.T) {
	e := newTestEffect(t, "reverb")
	e.Set("width", 0)
	e.Set("mix", 1)
	buf := monoImpulse(dsp.SampleRate)
	processBlocks(e, buf)
	for i, f := range buf {
		if f[0] != f[1] {
			t.Fatalf("width 0 should be mono, frame %d: %v", i, f)
		}
	}
}

func TestModulationEffectsDoNotAllocate(t *testing.T) {
	for _, typ := range modulationTypes {
		e := newTestEffect(t, typ)
		buf := sineBlock(220, 0.5, 512)
		if a := testing.AllocsPerRun(20, func() { e.Process(buf) }); a != 0 {
			t.Errorf("%s allocates %v per block", typ, a)
		}
	}
}
