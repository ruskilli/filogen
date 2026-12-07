package processors

import (
	"math"
	"testing"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
)

// Small test helpers shared by the tests of this package.

func sineBlock(freq, amp float64, n int) [][2]float32 {
	b := make([][2]float32, n)
	for i := range b {
		v := float32(amp * math.Sin(2*math.Pi*freq*float64(i)/dsp.SampleRate))
		b[i] = [2]float32{v, v}
	}
	return b
}

func newTestEffect(t *testing.T, typ string) fx.Effect {
	t.Helper()
	e, err := fx.NewEffect(typ)
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := e.(fx.Seeder); ok {
		s.SetSeed(42)
	}
	return e
}

// processBlocks runs buf through e in 256-frame blocks.
func processBlocks(e fx.Effect, buf [][2]float32) {
	for i := 0; i < len(buf); i += 256 {
		e.Process(buf[i:min(i+256, len(buf))])
	}
}

func stats(frames [][2]float32) (peak, rms float64, finite bool) {
	finite = true
	var sum float64
	for _, f := range frames {
		for _, s := range f {
			v := float64(s)
			if math.IsNaN(v) || math.IsInf(v, 0) {
				finite = false
			}
			peak = math.Max(peak, math.Abs(v))
			sum += v * v
		}
	}
	return peak, math.Sqrt(sum / float64(2*len(frames))), finite
}

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.3f, want %.3f ± %.3f", name, got, want, tol)
	}
}
