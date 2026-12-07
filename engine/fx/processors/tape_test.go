package processors

import (
	"math"
	"math/rand/v2"
	"testing"
)

// gapNoise returns n frames of full-scale stereo white noise from a fixed seed.
func gapNoise(n int, seed uint64) [][2]float32 {
	rng := rand.New(rand.NewPCG(seed, seed^0xabcdef))
	out := make([][2]float32, n)
	for i := range out {
		out[i] = [2]float32{float32(2*rng.Float64() - 1), float32(2*rng.Float64() - 1)}
	}
	return out
}

func gapClone(b [][2]float32) [][2]float32 { return append([][2]float32(nil), b...) }

// The tape effect with wow, flutter, saturation, tone and hiss all off and
// mix 1 is a pure 128-sample delay (its documented latency).
func TestTapeWithColourOffIsPureDelayOfBaseLatency(t *testing.T) {
	e := newTestEffect(t, "tape")
	for name, v := range map[string]float64{"wow": 0, "flutter": 0, "saturation": 0, "tone": 1, "hiss": 0, "mix": 1} {
		e.Set(name, v)
	}
	in := gapNoise(4096, 21)
	buf := gapClone(in)
	processBlocks(e, buf)
	const latency = int(delayBase)
	for i := latency; i < len(in); i++ {
		for c := range 2 {
			if d := math.Abs(float64(buf[i][c]) - float64(in[i-latency][c])); d > 1e-6 {
				t.Fatalf("frame %d ch %d: got %v, want input from %d samples earlier %v", i, c, buf[i][c], latency, in[i-latency][c])
			}
		}
	}
}
