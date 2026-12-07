package dsp

import (
	"math"
	"testing"
)

func runFloat(n int, next func() float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = next()
	}
	return out
}

func peakOf(xs []float64) float64 {
	var p float64
	for _, x := range xs {
		p = math.Max(p, math.Abs(x))
	}
	return p
}

func requireFinite(t *testing.T, name string, xs []float64) {
	t.Helper()
	for i, x := range xs {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			t.Fatalf("%s: sample %d is %v", name, i, x)
		}
	}
}

func secs(s float64) int { return int(s * SampleRate) }

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.3f, want %.3f ± %.3f", name, got, want, tol)
	}
}
func TestADSRAttackReachesPeakThenDecaysToSustain(t *testing.T) {
	var env ADSR
	env.SetCoefs(NewADSRCoefs(0.01, 0.1, 0.5, 0.2))
	env.NoteOn()
	attack := runFloat(secs(0.02), env.Next)
	peakAt := -1
	for i, v := range attack {
		if peakAt < 0 {
			if i > 0 && v < attack[i-1] {
				t.Fatalf("attack not monotonic at sample %d", i)
			}
			if v >= 1 {
				peakAt = i
			}
		}
	}
	if peakAt < 0 {
		t.Fatal("attack never reached peak 1")
	}
	if want := secs(0.01); peakAt < want-2 || peakAt > want+2 {
		t.Fatalf("peak at sample %d, want about %d", peakAt, want)
	}
	sustained := runFloat(secs(0.5), env.Next)
	if got := sustained[len(sustained)-1]; math.Abs(got-0.5) > 1e-3 {
		t.Fatalf("sustain level %v, want 0.5", got)
	}
}

func TestADSRReleaseReachesZero(t *testing.T) {
	var env ADSR
	env.SetCoefs(NewADSRCoefs(0.001, 0.05, 0.5, 0.2))
	env.NoteOn()
	runFloat(secs(0.3), env.Next)
	env.NoteOff()
	rel := runFloat(secs(1), env.Next)
	requireFinite(t, "release", rel)
	if rel[0] < 0.45 {
		t.Fatalf("release starts at %v, expected a smooth start near 0.5", rel[0])
	}
	zeroAt := -1
	for i, v := range rel {
		if i > 0 && v > rel[i-1] {
			t.Fatalf("release rises at sample %d", i)
		}
		if v == 0 && zeroAt < 0 {
			zeroAt = i
		}
	}
	if zeroAt < 0 || zeroAt > secs(0.5) {
		t.Fatalf("release reached zero at sample %d, want within 0.5 s", zeroAt)
	}
	if env.Active() {
		t.Fatal("envelope still active after release")
	}
}

func TestADSRRetriggerDoesNotClickToZero(t *testing.T) {
	var env ADSR
	env.SetCoefs(NewADSRCoefs(0.01, 0.2, 0.5, 0.3))

	// Retrigger while in the decay stage.
	env.NoteOn()
	last := runFloat(secs(0.05), env.Next)
	prev := last[len(last)-1]
	env.NoteOn()
	window := runFloat(secs(0.05), env.Next)
	if window[0] < prev-1e-9 {
		t.Fatalf("retrigger dropped from %v to %v", prev, window[0])
	}
	if min := minOf(window); min < 0.4 {
		t.Fatalf("retrigger in decay fell to %v", min)
	}
	assertNoJumps(t, "decay retrigger", append([]float64{prev}, window...))

	// Retrigger while in the release stage.
	env.NoteOff()
	released := runFloat(secs(0.05), env.Next)
	if !env.Active() {
		t.Fatal("envelope should still be sounding during release")
	}
	prev = released[len(released)-1]
	env.NoteOn()
	window = runFloat(secs(0.05), env.Next)
	if window[0] < prev-1e-9 {
		t.Fatalf("retrigger in release dropped from %v to %v", prev, window[0])
	}
	assertNoJumps(t, "release retrigger", append([]float64{prev}, window...))
}

func minOf(xs []float64) float64 {
	m := math.Inf(1)
	for _, x := range xs {
		m = math.Min(m, x)
	}
	return m
}

// assertNoJumps checks that no sample-to-sample step is larger than the
// attack ramp can produce (about 0.01 per sample at a 10 ms attack).
func assertNoJumps(t *testing.T, name string, xs []float64) {
	t.Helper()
	for i := 1; i < len(xs); i++ {
		if d := math.Abs(xs[i] - xs[i-1]); d > 0.01 {
			t.Fatalf("%s: jump of %v at sample %d", name, d, i)
		}
	}
}

func TestSVFLowpassAttenuatesHighFrequency(t *testing.T) {
	rmsThroughLowpass := func(freq float64) float64 {
		var f SVF
		f.Set(1000, 0.1)
		const n = SampleRate
		var sum float64
		count := 0
		for i := 0; i < n; i++ {
			x := math.Sin(2 * math.Pi * freq * float64(i) / SampleRate)
			lp, _, _ := f.Process(x)
			if i >= n/2 {
				sum += lp * lp
				count++
			}
		}
		return math.Sqrt(sum / float64(count))
	}
	low := rmsThroughLowpass(100)
	high := rmsThroughLowpass(8000)
	if low < 0.5 {
		t.Fatalf("100 Hz passband rms %v, want about 0.7", low)
	}
	if high > 0.1*low {
		t.Fatalf("8 kHz rms %v not attenuated enough vs 100 Hz rms %v", high, low)
	}
}

func TestSVFStaysBoundedAtCutoffAndResonanceExtremes(t *testing.T) {
	cutoffs := []float64{-1, 0, 20, 19000, 0.45 * SampleRate, 1e9, math.NaN(), math.Inf(1)}
	resonances := []float64{0, 1, 5, math.NaN(), math.Inf(1)}
	inputs := map[string]func(i int) float64{
		"sine20":    func(i int) float64 { return math.Sin(2 * math.Pi * 20 * float64(i) / SampleRate) },
		"sine1k":    func(i int) float64 { return math.Sin(2 * math.Pi * 1000 * float64(i) / SampleRate) },
		"sine19k":   func(i int) float64 { return math.Sin(2 * math.Pi * 19000 * float64(i) / SampleRate) },
		"dc":        func(int) float64 { return 1 },
		"nan-input": func(int) float64 { return math.NaN() },
	}
	for _, fc := range cutoffs {
		for _, res := range resonances {
			for name, in := range inputs {
				var f SVF
				f.Set(fc, res)
				for i := 0; i < 20000; i++ {
					lp, bp, hp := f.Process(in(i))
					for _, v := range []float64{lp, bp, hp} {
						if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 50 {
							t.Fatalf("fc=%v res=%v input=%s: unstable at sample %d: %v", fc, res, name, i, v)
						}
					}
				}
			}
		}
	}
}

func TestFFTSineAtBinCentre(t *testing.T) {
	const n = 4096
	f := NewFFT(n)
	for _, bin := range []int{5, 100, 743, 2000} {
		for _, amp := range []float64{1, 0.25} {
			in := make([]float32, n)
			for i := range in {
				in[i] = float32(amp * math.Sin(2*math.Pi*float64(bin)*float64(i)/n))
			}
			out := make([]float64, f.Bins())
			f.Spectrum(in, out)
			peak := 0
			for k, v := range out {
				if v > out[peak] {
					peak = k
				}
			}
			if peak != bin {
				t.Fatalf("bin %d: peak at %d", bin, peak)
			}
			near(t, "level", out[peak], 20*math.Log10(amp), 0.5)
			if out[bin+10] > -80 {
				t.Fatalf("bin %d: leakage %.1f dB 10 bins away", bin, out[bin+10])
			}
		}
	}
}

func TestFFTParsevalAndNoAllocs(t *testing.T) {
	const n = 2048
	f := NewFFT(n)
	noise := NewNoise(7)
	in := make([]float32, n)
	var energy float64
	for i := range in {
		in[i] = float32(noise.Next() * 0.3)
		energy += float64(in[i]) * float64(in[i])
	}
	out := make([]float64, f.Bins())
	f.Spectrum(in, out)
	// For noise, sum(a^2) over the bins ≈ 2*sum(w^2)/sum(w)^2 * sum(x^2).
	var spec, sw, sw2 float64
	for _, db := range out {
		a := math.Pow(10, db/20)
		spec += a * a
	}
	for _, w := range f.win {
		sw += w
		sw2 += w * w
	}
	got, want := spec, 2*sw2/(sw*sw)*energy
	if r := got / want; r < 0.6 || r > 1.6 {
		t.Fatalf("Parseval ratio %.2f", r)
	}
	if a := testing.AllocsPerRun(10, func() { f.Spectrum(in, out) }); a != 0 {
		t.Fatalf("Spectrum allocates %v", a)
	}
}
