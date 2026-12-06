package engine

import (
	"math"
	"testing"
)

// renderGains renders n frames in chunks and returns the per-sample master
// fade gain together with the output.
func renderGains(e *Engine, n int) ([]float64, [][2]float32) {
	gains := make([]float64, 0, n)
	var out [][2]float32
	for len(gains) < n {
		k := min(chunkFrames, n-len(gains))
		out = append(out, e.Render(k)...)
		for i := 0; i < k; i++ {
			gains = append(gains, float64(e.fadeBuf[i]))
		}
	}
	return gains, out
}

func TestFadeGainCurve(t *testing.T) {
	if FadeGain(0) != 0 || FadeGain(1) != 1 || FadeGain(-3) != 0 || FadeGain(7) != 1 {
		t.Fatalf("endpoints: %v %v", FadeGain(0), FadeGain(1))
	}
	prev := 0.0
	for i := 1; i <= 1000; i++ {
		g := FadeGain(float64(i) / 1000)
		if g <= prev {
			t.Fatalf("not strictly increasing at %d: %v <= %v", i, g, prev)
		}
		prev = g
	}
	// dB-linear: the midpoint is about -30 dB.
	if db := 20 * math.Log10(FadeGain(0.5)); db < -31 || db > -29 {
		t.Fatalf("midpoint %.1f dB, want about -30", db)
	}
}

func TestFadeInStartsSilentReachesUnity(t *testing.T) {
	e := New()
	e.FadeIn(0.5)
	if m, _ := e.FadeState(); m != FadeUp || !e.IsPlaying() {
		t.Fatalf("state %v playing %v", m, e.IsPlaying())
	}
	gains, out := renderGains(e, int(0.6*SampleRate))
	if gains[0] > 1e-3 || out[0] != ([2]float32{}) && math.Abs(float64(out[0][0])) > 1e-3 {
		t.Fatalf("first gain %v out %v", gains[0], out[0])
	}
	for i := 1; i < len(gains); i++ {
		if gains[i] < gains[i-1] {
			t.Fatalf("gain falls at %d", i)
		}
	}
	at := func(s float64) float64 { return gains[int(s*SampleRate)] }
	if at(0.25) < 0.01 || at(0.25) > 0.2 {
		t.Fatalf("gain at half = %v, want about -30 dB", at(0.25))
	}
	if at(0.51) != 1 || gains[len(gains)-1] != 1 {
		t.Fatalf("unity not reached: %v", at(0.51))
	}
	if m, _ := e.FadeState(); m != FadeNone || !e.IsPlaying() {
		t.Fatalf("after fade-in: %v playing %v", m, e.IsPlaying())
	}
}

func TestFadeOutEndsSilentAndStops(t *testing.T) {
	e := New()
	e.Play()
	renderGains(e, SampleRate/2)
	e.FadeOut(0.5)
	if !e.IsPlaying() {
		t.Fatal("transport must keep playing during the fade-out")
	}
	gains, _ := renderGains(e, int(0.4*SampleRate))
	if !e.IsPlaying() {
		t.Fatal("stopped too early")
	}
	if m, p := e.FadeState(); m != FadeDown || p < 0.5 {
		t.Fatalf("mid fade-out: %v %v", m, p)
	}
	more, _ := renderGains(e, int(0.3*SampleRate))
	gains = append(gains, more...)
	if e.IsPlaying() {
		t.Fatal("transport should have stopped at the end of the fade-out")
	}
	if m, _ := e.FadeState(); m != FadeNone {
		t.Fatalf("mode %v", m)
	}
	if gains[len(gains)-1] != 0 {
		t.Fatalf("last gain %v", gains[len(gains)-1])
	}
	if e.running {
		t.Fatal("transport still running")
	}
	if e.CurrentStep() != -1 {
		t.Fatalf("step %d, want -1 as after Stop", e.CurrentStep())
	}
}

func TestFadeReversalNoDiscontinuity(t *testing.T) {
	e := New()
	e.Play()
	renderGains(e, SampleRate)
	e.FadeOut(1)
	g1, o1 := renderGains(e, SampleRate/2)
	e.FadeIn(1)
	g2, o2 := renderGains(e, SampleRate/2)
	gains := append(g1, g2...)
	out := append(o1, o2...)
	for i := 1; i < len(gains); i++ {
		if d := math.Abs(gains[i] - gains[i-1]); d > 0.002 {
			t.Fatalf("gain step %v at %d", d, i)
		}
	}
	if gains[len(g1)] > gains[len(g1)-1]*1.01+1e-6 {
		t.Fatalf("jump at the reversal: %v -> %v", gains[len(g1)-1], gains[len(g1)])
	}
	for i := 1; i < len(out); i++ {
		if d := math.Abs(float64(out[i][0] - out[i-1][0])); d > 0.2 {
			t.Fatalf("sample step %v at %d", d, i)
		}
	}
	if !e.IsPlaying() {
		t.Fatal("reversal must not stop the transport")
	}
	renderGains(e, SampleRate)
	if m, _ := e.FadeState(); m != FadeNone || !e.IsPlaying() {
		t.Fatalf("after fade-in: %v", m)
	}
}

func TestStopCancelsFade(t *testing.T) {
	e := New()
	e.Play()
	renderGains(e, SampleRate/4)
	e.FadeOut(5)
	renderGains(e, SampleRate/2)
	e.Stop()
	if m, _ := e.FadeState(); m != FadeNone || e.IsPlaying() {
		t.Fatalf("after Stop: %v playing %v", m, e.IsPlaying())
	}
	g, _ := renderGains(e, SampleRate)
	for i := 1; i < len(g); i++ {
		if g[i] != g[0] {
			t.Fatalf("fade kept moving after Stop at %d", i)
		}
	}
	if e.running {
		t.Fatal("transport should have stopped")
	}
	// Plain Play after that comes back to unity without a fade.
	e.Play()
	g, _ = renderGains(e, SampleRate/10)
	if g[len(g)-1] != 1 {
		t.Fatalf("Play did not restore unity: %v", g[len(g)-1])
	}
	if m, _ := e.FadeState(); m != FadeNone {
		t.Fatalf("mode %v", m)
	}
}

func TestPlayDuringFadeOutRestores(t *testing.T) {
	e := New()
	e.Play()
	renderGains(e, SampleRate/4)
	e.FadeOut(2)
	renderGains(e, SampleRate/2)
	e.Play()
	g, _ := renderGains(e, SampleRate/10)
	for i := 1; i < len(g); i++ {
		if math.Abs(g[i]-g[i-1]) > 0.02 {
			t.Fatalf("restore step %v", g[i]-g[i-1])
		}
	}
	if g[len(g)-1] != 1 || !e.IsPlaying() {
		t.Fatalf("gain %v playing %v", g[len(g)-1], e.IsPlaying())
	}
}

func TestSecondFadeOutStopsImmediately(t *testing.T) {
	e := New()
	e.Play()
	renderGains(e, SampleRate/4)
	e.FadeOut(10)
	e.FadeOut(10)
	if e.IsPlaying() || e.IsFading() {
		t.Fatalf("playing %v fading %v", e.IsPlaying(), e.IsFading())
	}
	e2 := New()
	e2.FadeOut(1) // stopped: no-op
	if e2.IsFading() || e2.IsPlaying() {
		t.Fatal("FadeOut while stopped must do nothing")
	}
}

func TestMetronomeNotFaded(t *testing.T) {
	e := New()
	e.UpdateParams(func(p *Params) { p.Metronome.On = true; p.Metronome.Level = 1 })
	e.FadeIn(10)
	_, out := renderGains(e, SampleRate/4)
	peak := 0.0
	for _, f := range out {
		peak = math.Max(peak, math.Abs(float64(f[0])))
	}
	if peak < 0.1 {
		t.Fatalf("click was faded away: peak %v", peak)
	}
}

func TestRenderBarsOptsFadesAndTail(t *testing.T) {
	e := New()
	plain := e.RenderBars(2)
	got := e.RenderBarsOpts(2, RenderOptions{FadeIn: 0.5, FadeOut: 1, Tail: 1.5})
	if want := len(plain) + int(1.5*SampleRate); len(got) != want {
		t.Fatalf("length %d, want %d", len(got), want)
	}
	if got[0] != ([2]float32{}) {
		t.Fatalf("first sample %v", got[0])
	}
	if got[len(got)-1] != ([2]float32{}) {
		t.Fatalf("last sample %v", got[len(got)-1])
	}
	peak := func(f [][2]float32) float64 {
		m := 0.0
		for _, s := range f {
			m = math.Max(m, math.Abs(float64(s[0])))
		}
		return m
	}
	if p := peak(got[:200]); p > 0.01 {
		t.Fatalf("start not silent: %v", p)
	}
	if p := peak(got[len(got)-200:]); p > 1e-3 {
		t.Fatalf("end not silent: %v", p)
	}
	if peak(got[SampleRate:2*SampleRate]) < 0.05 {
		t.Fatal("middle is silent")
	}
	// Defaults change nothing.
	same := e.RenderBarsOpts(2, RenderOptions{})
	if len(same) != len(plain) {
		t.Fatalf("default length %d vs %d", len(same), len(plain))
	}
	for i := range plain {
		if same[i] != plain[i] {
			t.Fatalf("default options differ at %d", i)
		}
	}
}

func TestTailRingsOut(t *testing.T) {
	e := New()
	n := len(e.RenderBars(1))
	got := e.RenderBarsOpts(1, RenderOptions{Tail: 2})
	tail := got[n : n+SampleRate/2] // the first half second after the last bar
	peak := 0.0
	for _, s := range tail {
		peak = math.Max(peak, math.Abs(float64(s[0])))
	}
	if peak < 1e-4 {
		t.Fatalf("tail is silent (peak %v): reverb/releases were cut", peak)
	}
}
