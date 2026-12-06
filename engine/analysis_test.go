package engine

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"
)

// testGain is a processor that multiplies the signal, to force an over.
type testGain struct{ base }

func newTestGain(gain float64) *testGain {
	g := &testGain{}
	g.init("testgain", Processor,
		ParamSpec{Name: "gain", Label: "Gain", Min: 0, Max: 100, Default: gain},
		mixSpec(1))
	return g
}

func (g *testGain) Reset() {}
func (g *testGain) Process(buf [][2]float32) {
	k := float32(g.v(0))
	for i := range buf {
		buf[i][0] *= k
		buf[i][1] *= k
	}
}

func anaSine(n int, amp float64) [][2]float32 {
	b := make([][2]float32, n)
	for i := range b {
		v := float32(amp * math.Sin(2*math.Pi*float64(i)/64))
		b[i] = [2]float32{v, v}
	}
	return b
}

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.3f, want %.3f ± %.3f", name, got, want, tol)
	}
}

func TestBusMeterFullScaleSine(t *testing.T) {
	e := New()
	e.an.observeBus(0, anaSine(256, 1))
	m := e.Meters()
	if len(m.Buses) != 5 || m.Buses[0].Name != "kick" || m.Buses[4].Name != "keys" {
		t.Fatalf("buses = %+v", m.Buses)
	}
	d := m.Buses[0]
	near(t, "rms L", d.L.RMSDB, -3.01, 0.05)
	near(t, "rms R", d.R.RMSDB, -3.01, 0.05)
	near(t, "peak", d.L.PeakDB, 0, 0.01)
	near(t, "hold", d.L.HoldDB, 0, 0.01)
	if m.Buses[1].L.RMSDB != SilenceDB {
		t.Fatalf("untouched bus not silent: %v", m.Buses[1].L.RMSDB)
	}
}

func overdrivenEngine(gain float64) *Engine {
	e := New()
	// Installed directly: a registered test effect would show up in the UI lists.
	tab := map[int]*Chain{0: {slots: []chainSlot{{eff: newTestGain(gain)}}}}
	e.chainTab.Store(&tab)
	e.UpdateParams(func(p *Params) { p.Master = 1 })
	return e
}

func TestClipLatchAndLimiter(t *testing.T) {
	e := overdrivenEngine(50)
	e.Play()
	out := e.Render(SampleRate)
	if peak, _, _ := stats(out); peak > limiterCeil+1e-6 {
		t.Fatalf("post-limiter peak %v exceeds ceiling", peak)
	}
	if !e.MasterClipped() {
		t.Fatal("clip latch not set by an over")
	}
	m := e.Meters()
	if !m.Clipped || m.ClipCount == 0 || m.ClipPeakDB <= 0 {
		t.Fatalf("snapshot = clipped %v count %d peak %.1f", m.Clipped, m.ClipCount, m.ClipPeakDB)
	}
	if m.MasterPre.L.PeakDB <= 0 {
		t.Fatalf("pre-limiter peak %.1f dB should be over", m.MasterPre.L.PeakDB)
	}
	if m.MasterPost.L.PeakDB > 20*math.Log10(limiterCeil)+0.01 {
		t.Fatalf("post peak %.2f dB above limiter ceiling", m.MasterPost.L.PeakDB)
	}
	if m.GainReductionDB >= -1 {
		t.Fatalf("gain reduction %.2f dB, want a clearly working limiter", m.GainReductionDB)
	}
	e.ResetClip()
	if e.MasterClipped() || e.Meters().Clipped {
		t.Fatal("ResetClip did not clear the latch")
	}
}

func TestCleanSignalDoesNotLatch(t *testing.T) {
	e := New()
	e.Play()
	e.Render(SampleRate * 2)
	if e.MasterClipped() {
		t.Fatal("default song should not clip")
	}
	m := e.Meters()
	if m.MasterPre.L.RMSDB <= SilenceDB || len(m.Buses) != 5 {
		t.Fatalf("no levels measured: %+v", m.MasterPre)
	}
}

func TestMeterReleaseAndSilence(t *testing.T) {
	e := New()
	e.an.observePre(anaSine(256, 0.5))
	if m := e.Meters(); m.MasterPre.L.PeakDB < -7 {
		t.Fatalf("peak %.1f", m.MasterPre.L.PeakDB)
	}
	e.an.observeIdle(make([][2]float32, 256))
	// RMS of the last block is now 0; the bar must decay, not drop to silence at once.
	if m := e.Meters(); m.MasterPre.L.RMSDB == SilenceDB && m.MasterPre.L.HoldDB == SilenceDB {
		t.Fatal("hold tick vanished immediately")
	}
}

func TestScopeReturnsRecentInOrder(t *testing.T) {
	e := New()
	var seq float32
	for blk := 0; blk < 100; blk++ { // 25600 frames, wraps the ring several times
		b := make([][2]float32, 256)
		for i := range b {
			seq++
			b[i] = [2]float32{seq, -seq}
		}
		e.an.observePost(b, 0)
	}
	dst := make([][2]float32, 2048)
	if n := e.Scope(dst); n != 2048 {
		t.Fatalf("Scope = %d", n)
	}
	for i, f := range dst {
		want := seq - float32(2048-1-i)
		if f[0] != want || f[1] != -want {
			t.Fatalf("frame %d = %v, want %v", i, f, want)
		}
	}
	short := New()
	if n := short.Scope(dst); n != 0 {
		t.Fatalf("empty ring returned %d", n)
	}
}

func TestAnalysisRaceFree(t *testing.T) {
	e := overdrivenEngine(3)
	e.Play()
	var stop atomic.Bool
	var wg sync.WaitGroup
	for r := 0; r < 2; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dst := make([][2]float32, 4096)
			for !stop.Load() {
				e.Meters()
				e.Scope(dst)
				e.MasterClipped()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			e.ResetClip()
		}
	}()
	e.Render(SampleRate * 2)
	stop.Store(true)
	wg.Wait()
}

func TestAnalysisNoAllocs(t *testing.T) {
	e := overdrivenEngine(3)
	e.Play()
	e.Render(chunkFrames) // warm up
	out := make([][2]float32, chunkFrames)
	if a := testing.AllocsPerRun(50, func() { e.renderChunk(out) }); a != 0 {
		t.Fatalf("renderChunk allocates %v times per block", a)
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
