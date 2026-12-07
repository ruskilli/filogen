package textures

import (
	"math"
	"reflect"
	"testing"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
)

func renderStream(t *testing.T, seed uint64, seconds float64, params map[string]float64) (*stream, [][2]float32) {
	t.Helper()
	e := newTestEffect(t, "stream")
	e.(fx.Seeder).SetSeed(seed)
	e.Set("mix", 1)
	for k, v := range params {
		e.Set(k, v)
	}
	buf := make([][2]float32, int(seconds*dsp.SampleRate))
	processBlocks(e, buf)
	return e.(*stream), buf
}

// brightness is a spectral-centroid proxy: the mean absolute first difference
// relative to the mean absolute level (higher = brighter).
func brightness(buf [][2]float32) float64 {
	var diff, lvl float64
	for i := 1; i < len(buf); i++ {
		diff += math.Abs(float64(buf[i][0] - buf[i-1][0]))
		lvl += math.Abs(float64(buf[i][0]))
	}
	return diff / lvl
}

func TestStreamIsRegisteredTexture(t *testing.T) {
	e := newTestEffect(t, "stream")
	if e.Kind() != fx.Texture || e.Type() != "stream" {
		t.Fatalf("stream: kind %v type %q", e.Kind(), e.Type())
	}
	found := false
	for _, typ := range fx.EffectTypes() {
		found = found || typ == "stream"
	}
	if !found {
		t.Fatal("stream missing from EffectTypes")
	}
}

func TestStreamExtremeParamsAreFiniteAndBounded(t *testing.T) {
	for _, v := range []float64{0, 1, math.NaN(), math.Inf(1), -5} {
		e := newTestEffect(t, "stream")
		for _, p := range e.Params() {
			e.Set(p.Name, v)
		}
		e.Set("mix", 1)
		e.Set("flow", 1)
		e.Set("babble", 1)
		buf := sineBlock(220, 0.9, dsp.SampleRate)
		processBlocks(e, buf)
		peak, _, finite := stats(buf)
		if !finite || peak > 4 {
			t.Errorf("value %v: finite=%v peak=%v", v, finite, peak)
		}
	}
}

func TestStreamMixZeroAddsNothing(t *testing.T) {
	e := newTestEffect(t, "stream")
	e.Set("mix", 0)
	buf := sineBlock(330, 0.4, 4096)
	want := append([][2]float32(nil), buf...)
	processBlocks(e, buf)
	if !reflect.DeepEqual(buf, want) {
		t.Fatal("mix 0 changed the signal")
	}
}

func TestStreamDeterministicPerSeed(t *testing.T) {
	_, a := renderStream(t, 1, 2, nil)
	_, b := renderStream(t, 1, 2, nil)
	_, c := renderStream(t, 2, 2, nil)
	if !reflect.DeepEqual(a, b) {
		t.Error("same seed gave different output")
	}
	if reflect.DeepEqual(a, c) {
		t.Error("different seeds gave identical output")
	}
	peak, rms, finite := stats(a)
	if !finite || rms < 0.01 || peak > 1 {
		t.Errorf("rms %v peak %v finite %v", rms, peak, finite)
	}
}

func TestStreamStereoAndNoDrift(t *testing.T) {
	_, buf := renderStream(t, 7, 30, nil)
	var ll, rr, lr, sum float64
	for _, f := range buf {
		l, r := float64(f[0]), float64(f[1])
		ll += l * l
		rr += r * r
		lr += l * r
		sum += l + r
	}
	if corr := lr / math.Sqrt(ll*rr); math.Abs(corr) > 0.6 {
		t.Errorf("channels too correlated (%v)", corr)
	}
	if dc := sum / float64(2*len(buf)); math.Abs(dc) > 0.002 {
		t.Errorf("DC offset %v", dc)
	}
	_, early, _ := stats(buf[:5*dsp.SampleRate])
	_, late, _ := stats(buf[25*dsp.SampleRate:])
	if late > early*2 || early > late*2 {
		t.Errorf("level drifts: %v -> %v", early, late)
	}
}

func TestStreamDistanceDarkensSound(t *testing.T) {
	_, near := renderStream(t, 3, 4, map[string]float64{"distance": 0})
	_, far := renderStream(t, 3, 4, map[string]float64{"distance": 1})
	if bn, bf := brightness(near), brightness(far); bf > bn*0.7 {
		t.Errorf("distance did not darken: near %v far %v", bn, bf)
	}
}

func TestStreamFlowRaisesBubbleCount(t *testing.T) {
	count := func(flow float64) uint64 {
		s, _ := renderStream(t, 5, 10, map[string]float64{"flow": flow})
		return s.spawned
	}
	low, mid, high := count(0.1), count(0.5), count(1)
	if !(low < mid && mid < high) {
		t.Errorf("bubble counts not increasing with flow: %d %d %d", low, mid, high)
	}
}

func TestStreamProcessDoesNotAllocate(t *testing.T) {
	e := newTestEffect(t, "stream")
	e.Set("mix", 1)
	buf := make([][2]float32, 256)
	if n := testing.AllocsPerRun(50, func() { e.Process(buf) }); n != 0 {
		t.Errorf("Process allocates %v times", n)
	}
}
