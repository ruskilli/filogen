package processors

import (
	"math"
	"sort"
	"testing"

	"github.com/ruskilli/filogen/engine/dsp"
)

func sawNote(freq, amp float64, n int) [][2]float32 {
	b := make([][2]float32, n)
	ph := 0.0
	for i := range b {
		v := float32(amp * (2*ph - 1))
		b[i] = [2]float32{v, v}
		ph += freq / dsp.SampleRate
		ph -= math.Floor(ph)
	}
	return b
}

func manualWah(t *testing.T, pedal float64) *autowah {
	t.Helper()
	e := newTestEffect(t, "autowah")
	e.Set("source", 2)
	e.Set("pedal", pedal)
	a := e.(*autowah)
	a.pos = pedal // skip the smoothing ramp
	return a
}

// avgSpectrum returns the mean power spectrum (dB) of x over 8192-point frames.
func avgSpectrum(buf [][2]float32) []float64 {
	f := dsp.NewFFT(8192)
	out := make([]float64, f.Bins())
	acc := make([]float64, f.Bins())
	frames := 0
	for s := 0; s+8192 <= len(buf); s += 4096 {
		l := make([]float32, 8192)
		for i := range l {
			l[i] = buf[s+i][0]
		}
		f.Spectrum(l, out)
		for k, v := range out {
			acc[k] += math.Pow(10, v/10)
		}
		frames++
	}
	for k := range acc {
		acc[k] = 10 * math.Log10(acc[k]/float64(frames)+1e-30)
	}
	return acc
}

// spectralPeak returns the peak frequency (200 Hz..6 kHz) and its height in dB over
// the median of the spectrum in that range.
func spectralPeak(spec []float64) (hz, over float64) {
	f := dsp.NewFFT(8192)
	best, bk := -400.0, 0
	var rng []float64
	for k := range spec {
		h := f.BinHz(k, dsp.SampleRate)
		if h < 200 || h > 6000 {
			continue
		}
		rng = append(rng, spec[k])
		if spec[k] > best {
			best, bk = spec[k], k
		}
	}
	sort.Float64s(rng)
	return f.BinHz(bk, dsp.SampleRate), best - rng[len(rng)/2]
}

func TestAutowahManualPedalSweepsPeak(t *testing.T) {
	want := map[float64]float64{0: 350, 0.5: math.Sqrt(350 * 2200), 1: 2200}
	for _, pedal := range []float64{0, 0.5, 1} {
		// white noise exposes the filter shape itself
		a := manualWah(t, pedal)
		buf := noiseBlock(dsp.SampleRate, 0.3, 3)
		processBlocks(a, buf)
		hz, over := spectralPeak(avgSpectrum(buf[dsp.SampleRate/4:]))
		t.Logf("noise pedal %.1f: peak %.0f Hz, %.1f dB over median", pedal, hz, over)
		if math.Abs(hz-want[pedal])/want[pedal] > 0.12 {
			t.Errorf("pedal %.1f: peak %.0f Hz, want ~%.0f", pedal, hz, want[pedal])
		}
		if over < 10 {
			t.Errorf("pedal %.1f: peak only %.1f dB over the spectrum, want >= 10", pedal, over)
		}
		// a sustained saw: the harmonics near the resonance are boosted
		// against the dry note, those far away are not
		a = manualWah(t, pedal)
		dry := sawNote(220, 0.4, dsp.SampleRate)
		saw := sawNote(220, 0.4, dsp.SampleRate)
		processBlocks(a, saw)
		ds, ws := avgSpectrum(dry[dsp.SampleRate/4:]), avgSpectrum(saw[dsp.SampleRate/4:])
		f := dsp.NewFFT(8192)
		near, far := -400.0, 400.0
		for k := range ds {
			h := f.BinHz(k, dsp.SampleRate)
			if ds[k] < -60 {
				continue
			}
			g := ws[k] - ds[k]
			if h > 0.85*want[pedal] && h < 1.18*want[pedal] {
				near = math.Max(near, g)
			}
			if h > 2.5*want[pedal] && h < 8000 {
				far = math.Min(far, g)
			}
		}
		t.Logf("saw 220 Hz pedal %.1f: boost near fc %+.1f dB, far above %+.1f dB", pedal, near, far)
		if near < 6 {
			t.Errorf("saw pedal %.1f: only %+.1f dB near the resonance", pedal, near)
		}
	}
}

// recordPos runs buf through a in 64-frame blocks and records the pedal
// position at the end of each block.
func recordPos(a *autowah, buf [][2]float32) []float64 {
	var pos []float64
	for i := 0; i+64 <= len(buf); i += 64 {
		a.Process(buf[i : i+64])
		pos = append(pos, a.pos)
	}
	return pos
}

func TestAutowahEnvelopeSweepsUpOnAttackAndFallsBack(t *testing.T) {
	a := newTestEffect(t, "autowah").(*autowah)
	buf := make([][2]float32, 2*dsp.SampleRate)
	copy(buf[dsp.SampleRate/2:], sawNote(220, 0.3, dsp.SampleRate/2)) // note from 0.5 s to 1.0 s
	pos := recordPos(a, buf)
	at := func(sec float64) float64 { return pos[int(sec*float64(dsp.SampleRate)/64)] }
	t.Logf("pos: before %.2f, +30ms %.2f, end %.2f, +1.0s after %.2f", at(0.45), at(0.53), at(0.99), at(1.99))
	if at(0.45) > 0.05 {
		t.Errorf("pedal should rest at 0 before the note, got %.2f", at(0.45))
	}
	if at(0.53) < 0.6 {
		t.Errorf("pedal %.2f 30 ms after the attack, want a fast rise", at(0.53))
	}
	if at(1.99) > 0.1 {
		t.Errorf("pedal %.2f long after the note, want it back down", at(1.99))
	}
	// release is a gradual fall, not a jump
	if mid := at(1.1); mid < 0.1 || mid > at(1.0) {
		t.Errorf("pedal %.2f 100 ms after note end (%.2f at end): fall should be gradual", mid, at(1.0))
	}
	// reversed direction starts high and dips on the note
	mid := dsp.SampleRate * 3 / 10 / 64
	b := newTestEffect(t, "autowah").(*autowah)
	b.Set("direction", 1)
	buf = make([][2]float32, dsp.SampleRate)
	copy(buf[dsp.SampleRate/2:], sawNote(220, 0.3, dsp.SampleRate/2))
	pos = recordPos(b, buf)
	if pos[len(pos)-1] > 0.4 || pos[mid] < 0.9 {
		t.Errorf("direction down: rest %.2f, on note %.2f", pos[mid], pos[len(pos)-1])
	}
}

func TestAutowahEnvelopeCoversRangeOnTypicalLevels(t *testing.T) {
	for _, amp := range []float64{0.05, 0.15, 0.4} {
		a := newTestEffect(t, "autowah").(*autowah)
		buf := sawNote(220, amp, dsp.SampleRate/2)
		pos := recordPos(a, buf)
		t.Logf("saw amp %.2f settles at pedal %.2f", amp, pos[len(pos)-1])
	}
	quiet := newTestEffect(t, "autowah").(*autowah)
	loud := newTestEffect(t, "autowah").(*autowah)
	q := recordPos(quiet, sawNote(220, 0.02, dsp.SampleRate/2))
	l := recordPos(loud, sawNote(220, 0.4, dsp.SampleRate/2))
	if l[len(l)-1]-q[len(q)-1] < 0.6 {
		t.Errorf("quiet %.2f vs loud %.2f: sweep too narrow", q[len(q)-1], l[len(l)-1])
	}
}

func TestAutowahLFOIsPeriodicAtRate(t *testing.T) {
	a := newTestEffect(t, "autowah").(*autowah)
	a.Set("source", 1)
	a.Set("rate", 2)
	pos := recordPos(a, sawNote(110, 0.3, 5*dsp.SampleRate))
	var ups []float64
	lo, hi := 1.0, 0.0
	for i := 1; i < len(pos); i++ {
		lo, hi = math.Min(lo, pos[i]), math.Max(hi, pos[i])
		if pos[i-1] < 0.5 && pos[i] >= 0.5 {
			ups = append(ups, float64(i)*64/dsp.SampleRate)
		}
	}
	if lo > 0.05 || hi < 0.95 {
		t.Errorf("LFO travel %.2f..%.2f, want the full range", lo, hi)
	}
	if len(ups) < 9 || len(ups) > 11 {
		t.Fatalf("%d cycles in 5 s at 2 Hz", len(ups))
	}
	for i := 1; i < len(ups); i++ {
		if d := ups[i] - ups[i-1]; math.Abs(d-0.5) > 0.01 {
			t.Errorf("cycle %d lasts %.3f s, want 0.5", i, d)
		}
	}
}

func TestAutowahBoundedAtMaxResonance(t *testing.T) {
	for _, src := range []float64{0, 1, 2} {
		for _, mode := range []float64{0, 1} {
			for _, pedal := range []float64{0, 0.3, 1} {
				for name, buf := range map[string][][2]float32{
					"noise": noiseBlock(dsp.SampleRate/2, 1, 9),
					"saw":   sawNote(110, 1, dsp.SampleRate/2),
					"sine":  sineBlock(1000, 1, dsp.SampleRate/2),
				} {
					a := newTestEffect(t, "autowah")
					a.Set("resonance", 1)
					a.Set("source", src)
					a.Set("mode", mode)
					a.Set("pedal", pedal)
					a.Set("sensitivity", 1)
					processBlocks(a, buf)
					peak, _, finite := stats(buf)
					if !finite || peak > 4 {
						t.Errorf("src %v mode %v pedal %v %s: peak %.2f finite %v", src, mode, pedal, name, peak, finite)
					}
				}
			}
		}
	}
}

func TestAutowahProcessDoesNotAllocate(t *testing.T) {
	a := newTestEffect(t, "autowah")
	buf := sawNote(220, 0.3, 512)
	if n := testing.AllocsPerRun(20, func() { a.Process(buf) }); n != 0 {
		t.Errorf("%v allocs per Process", n)
	}
}

func TestAutowahSourceIsEnumAndOldValuesLoad(t *testing.T) {
	e := newTestEffect(t, "autowah")
	for _, p := range e.Params() {
		if p.Name == "source" && (len(p.Choices) != 3 || p.Max != 2 || p.Min != 0) {
			t.Errorf("source spec %+v", p)
		}
	}
	// a pre-rework preset: no source/pedal/rate/direction, old ranges
	for name, v := range map[string]float64{"sensitivity": 0.7, "minfreq": 100, "maxfreq": 1500, "resonance": 0.6, "level": 6, "mode": 0.5} {
		e.Set(name, v)
		if got := e.Get(name); got != v {
			t.Errorf("%s = %v, want %v", name, got, v)
		}
	}
	buf := sawNote(110, 0.3, dsp.SampleRate/4)
	processBlocks(e, buf)
	if _, _, finite := stats(buf); !finite {
		t.Error("non-finite output with old preset")
	}
}
