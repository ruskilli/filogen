package processors

import (
	"math"
	"math/rand"
	"reflect"
	"testing"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
)

var driveTypes = []string{"autowah", "compressor", "distortion", "eq", "fuzz", "overdrive"}

// binMag returns the amplitude of the sinusoid of frequency f in x (a plain
// DFT bin; exact when x holds a whole number of periods).
func binMag(x []float64, f float64) float64 {
	var re, im float64
	for n, v := range x {
		ph := 2 * math.Pi * f * float64(n) / dsp.SampleRate
		re += v * math.Cos(ph)
		im -= v * math.Sin(ph)
	}
	return 2 * math.Hypot(re, im) / float64(len(x))
}

func leftOf(buf [][2]float32, from int) []float64 {
	out := make([]float64, 0, len(buf)-from)
	for _, f := range buf[from:] {
		out = append(out, float64(f[0]))
	}
	return out
}

func rmsDB(x []float64) float64 {
	var s float64
	for _, v := range x {
		s += v * v
	}
	return 10 * math.Log10(s/float64(len(x))+1e-30)
}

func thdOf(x []float64, f0 float64) float64 {
	var h float64
	for k := 2; k <= 12; k++ {
		m := binMag(x, f0*float64(k))
		h += m * m
	}
	return math.Sqrt(h) / binMag(x, f0)
}

func noiseBlock(n int, amp float64, seed int64) [][2]float32 {
	r := rand.New(rand.NewSource(seed))
	b := make([][2]float32, n)
	for i := range b {
		b[i] = [2]float32{float32(amp * (2*r.Float64() - 1)), float32(amp * (2*r.Float64() - 1))}
	}
	return b
}

func TestDriveEffectsRegistered(t *testing.T) {
	have := map[string]bool{}
	for _, typ := range fx.EffectTypes() {
		have[typ] = true
	}
	for _, typ := range driveTypes {
		if !have[typ] {
			t.Errorf("%s not registered", typ)
		}
	}
}

func TestDriveEffectsStayFiniteAndBounded(t *testing.T) {
	for _, typ := range driveTypes {
		for _, mode := range []string{"default", "max", "min", "inf"} {
			e := newTestEffect(t, typ)
			for _, p := range e.Params() {
				switch mode {
				case "max":
					e.Set(p.Name, p.Max)
				case "min":
					e.Set(p.Name, p.Min)
				case "inf":
					e.Set(p.Name, math.Inf(1))
					e.Set(p.Name, math.NaN())
				}
			}
			for name, buf := range map[string][][2]float32{
				"noise": noiseBlock(dsp.SampleRate/2, 1, 7),
				"sine":  sineBlock(220, 1, dsp.SampleRate/2),
			} {
				processBlocks(e, buf)
				peak, _, finite := stats(buf)
				limit := 2.0
				switch typ {
				case "eq":
					limit = 20 // up to +18 dB on three bands is a legitimate boost
				case "compressor", "autowah":
					limit = 4 // makeup gain is part of the signal path
				}
				if !finite || peak > limit {
					t.Errorf("%s %s %s: finite=%v peak=%v", typ, mode, name, finite, peak)
				}
			}
		}
	}
}

func TestDriveEffectsSurviveNonFiniteInput(t *testing.T) {
	for _, typ := range driveTypes {
		e := newTestEffect(t, typ)
		buf := sineBlock(220, 0.5, 512)
		buf[10] = [2]float32{float32(math.NaN()), float32(math.Inf(1))}
		buf[11] = [2]float32{float32(math.Inf(-1)), 0}
		processBlocks(e, buf)
		if _, _, finite := stats(buf[100:]); !finite {
			t.Errorf("%s: non-finite input poisoned the state", typ)
		}
	}
}

func TestDriveEffectsMixZeroIsIdentityAndResetIsDeterministic(t *testing.T) {
	for _, typ := range driveTypes {
		e := newTestEffect(t, typ)
		e.Set("mix", 0)
		src := noiseBlock(4096, 0.5, 3)
		buf := append([][2]float32(nil), src...)
		processBlocks(e, buf)
		if !reflect.DeepEqual(src, buf) {
			t.Errorf("%s: mix=0 changed the signal", typ)
		}

		e.Set("mix", 1)
		e.Reset()
		first := append([][2]float32(nil), src...)
		processBlocks(e, first)
		e.Reset()
		second := append([][2]float32(nil), src...)
		processBlocks(e, second)
		if !reflect.DeepEqual(first, second) {
			t.Errorf("%s: output after Reset differs", typ)
		}
	}
}

func TestDriveProcessDoesNotAllocate(t *testing.T) {
	for _, typ := range driveTypes {
		e := newTestEffect(t, typ)
		buf := noiseBlock(256, 0.5, 1)
		if n := testing.AllocsPerRun(20, func() { e.Process(buf) }); n != 0 {
			t.Errorf("%s: %v allocations per block", typ, n)
		}
	}
}

func TestOverdriveAndDistortionAddHarmonicsWithGain(t *testing.T) {
	for _, typ := range []string{"overdrive", "distortion", "fuzz"} {
		var prev float64 = -1
		for _, gain := range []float64{0.05, 0.4, 0.9} {
			e := newTestEffect(t, typ)
			e.Set("gain", gain)
			buf := sineBlock(220, 0.3, 2*dsp.SampleRate)
			processBlocks(e, buf)
			thd := thdOf(leftOf(buf, dsp.SampleRate), 220)
			if typ != "fuzz" && thd <= prev {
				t.Errorf("%s: THD %.3f at gain %.2f did not rise above %.3f", typ, thd, gain, prev)
			}
			prev = thd
		}
		if typ != "fuzz" && prev < 0.1 {
			t.Errorf("%s: THD at full gain only %.3f", typ, prev)
		}
	}
}

func TestDriveGainStagingKeepsLoudnessNearInput(t *testing.T) {
	for _, typ := range []string{"overdrive", "distortion", "fuzz"} {
		for _, gain := range []float64{0.1, 0.5, 1} {
			e := newTestEffect(t, typ)
			e.Set("gain", gain)
			buf := sineBlock(440, 0.3, dsp.SampleRate)
			ref := rmsDB(leftOf(buf, 20000))
			processBlocks(e, buf)
			got := rmsDB(leftOf(buf, 20000))
			if math.Abs(got-ref) > 6 {
				t.Errorf("%s gain %.1f: level %+.1f dB vs input", typ, gain, got-ref)
			}
		}
	}
}

// aliasLevel is the summed level of the folded-back harmonics of a 5 kHz
// sine, in dB relative to its fundamental.
func aliasLevel(x []float64) float64 {
	const f0 = 5000
	fund := binMag(x, f0)
	var p float64
	for h := 5; h <= 20; h++ {
		f := float64(h) * f0
		fold := math.Abs(f - dsp.SampleRate*math.Round(f/dsp.SampleRate))
		if math.Mod(fold+25, f0) < 50 { // lands on a true harmonic
			continue
		}
		m := binMag(x, fold)
		p += m * m
	}
	return 10 * math.Log10(p/(fund*fund)+1e-30)
}

func TestDriveAliasingStaysLow(t *testing.T) {
	for _, tc := range []struct {
		typ  string
		gain float64
	}{{"overdrive", 0.5}, {"distortion", 0.4}, {"fuzz", 0.3}} {
		e := newTestEffect(t, tc.typ)
		e.Set("gain", tc.gain)
		e.Set("tone", 12000)
		buf := sineBlock(5000, 0.3, 2*dsp.SampleRate)
		processBlocks(e, buf)
		if got := aliasLevel(leftOf(buf, dsp.SampleRate)); got > -30 {
			t.Errorf("%s: aliased components only %.1f dB below the fundamental", tc.typ, got)
		}
	}
}

func TestOversamplerPassesTheBandUnchanged(t *testing.T) {
	for _, factor := range []int{2, 4} {
		o := oversampler{factor: factor}
		var u [4]float64
		out := make([]float64, dsp.SampleRate)
		for i := range out {
			o.up(0.5*math.Sin(2*math.Pi*3000*float64(i)/dsp.SampleRate), &u)
			out[i] = o.down(&u)
		}
		if m := binMag(out[20000:], 3000); math.Abs(m-0.5) > 0.01 {
			t.Errorf("factor %d: 3 kHz amplitude %.4f, want 0.5", factor, m)
		}
	}
}

func TestCompressorReducesByRatio(t *testing.T) {
	for _, tc := range []struct{ thr, ratio, amp float64 }{{-30, 4, 0.5}, {-24, 8, 0.7}, {-20, 2, 0.4}} {
		e := newTestEffect(t, "compressor")
		e.Set("threshold", tc.thr)
		e.Set("ratio", tc.ratio)
		e.Set("knee", 0)
		e.Set("attack", 1)
		e.Set("release", 100)
		buf := sineBlock(330, tc.amp, 2*dsp.SampleRate)
		processBlocks(e, buf)
		in := 20 * math.Log10(tc.amp)
		got := 20*math.Log10(binMag(leftOf(buf, dsp.SampleRate), 330)) - in
		want := -(1 - 1/tc.ratio) * (in - tc.thr)
		if math.Abs(got-want) > 1.5 {
			t.Errorf("thr %v ratio %v: reduction %.2f dB, want %.2f", tc.thr, tc.ratio, got, want)
		}
	}
}

func TestCompressorLeavesQuietSignalsAlone(t *testing.T) {
	e := newTestEffect(t, "compressor")
	e.Set("threshold", -20)
	buf := sineBlock(330, 0.02, dsp.SampleRate) // -34 dB, well below the knee
	processBlocks(e, buf)
	if got := 20 * math.Log10(binMag(leftOf(buf, 20000), 330)/0.02); math.Abs(got) > 0.1 {
		t.Errorf("quiet signal changed by %.3f dB", got)
	}
}

func TestCompressorParallelMixKeepsPartOfTheDynamics(t *testing.T) {
	gain := func(mix float64) float64 {
		e := newTestEffect(t, "compressor")
		e.Set("threshold", -30)
		e.Set("ratio", 10)
		e.Set("mix", mix)
		buf := sineBlock(330, 0.5, dsp.SampleRate)
		processBlocks(e, buf)
		return binMag(leftOf(buf, 20000), 330) / 0.5
	}
	if full, half := gain(1), gain(0.5); !(full < half && half < 1) {
		t.Errorf("gains full=%.3f half=%.3f, want full < half < 1", full, half)
	}
}

func TestEQIsTransparentAtZeroGainAndShapesBands(t *testing.T) {
	gainAt := func(set func(fx.Effect), freq float64) float64 {
		e := newTestEffect(t, "eq")
		set(e)
		buf := sineBlock(freq, 0.25, dsp.SampleRate)
		processBlocks(e, buf)
		return 20 * math.Log10(binMag(leftOf(buf, dsp.SampleRate/2), freq)/0.25)
	}
	flat := func(fx.Effect) {}
	for _, f := range []float64{60, 1000, 5000} {
		if g := gainAt(flat, f); math.Abs(g) > 0.01 {
			t.Errorf("flat eq changes %v Hz by %.3f dB", f, g)
		}
	}
	lowShelf := func(e fx.Effect) { e.Set("lowfreq", 150); e.Set("lowgain", 12) }
	if g := gainAt(lowShelf, 60); math.Abs(g-12) > 1 {
		t.Errorf("+12 dB low shelf: 60 Hz %+.2f dB", g)
	}
	if g := gainAt(lowShelf, 5000); math.Abs(g) > 0.5 {
		t.Errorf("+12 dB low shelf: 5 kHz %+.2f dB", g)
	}
	highShelf := func(e fx.Effect) { e.Set("highgain", -12) }
	if g := gainAt(highShelf, 15000); g > -10 || g < -13 {
		t.Errorf("-12 dB high shelf: 15 kHz %+.2f dB", g)
	}
	mid := func(e fx.Effect) { e.Set("midgain", 9) }
	if g := gainAt(mid, 1000); math.Abs(g-9) > 0.2 {
		t.Errorf("+9 dB mid: 1 kHz %+.2f dB", g)
	}
	if g := gainAt(mid, 60); math.Abs(g) > 1 {
		t.Errorf("+9 dB mid: 60 Hz %+.2f dB", g)
	}
}

func TestAutowahBrightensWithInputLevel(t *testing.T) {
	centroid := func(amp float64) float64 {
		e := newTestEffect(t, "autowah")
		e.Set("resonance", 0.8)
		buf := noiseBlock(2*dsp.SampleRate, amp, 5)
		processBlocks(e, buf)
		x := leftOf(buf, dsp.SampleRate)
		var num, den float64
		for k := 0; k < 48; k++ {
			f := 100 * math.Pow(8000.0/100, float64(k)/47)
			m := binMag(x[:dsp.SampleRate/2], f)
			num += f * m * m
			den += m * m
		}
		return num / den
	}
	quiet, loud := centroid(0.02), centroid(0.6)
	if loud < 1.5*quiet {
		t.Errorf("spectral centroid quiet=%.0f Hz loud=%.0f Hz, want a clear rise", quiet, loud)
	}
}
