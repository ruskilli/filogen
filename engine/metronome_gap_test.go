package engine

import (
	"math"
	"testing"
)

// TestMetronomeClickBypassesFXAndMaster checks the click is mixed after the
// FX chain and ignores the master level: (metronome on - metronome off) must
// be the same click whatever the FX and master settings are.
func TestMetronomeClickBypassesFXAndMaster(t *testing.T) {
	render := func(fx FXParams, master float64, metronomeOn bool) [][2]float32 {
		e := New()
		e.SetPattern(Pattern{})
		e.UpdateParams(func(p *Params) {
			p.Tempo, p.FX, p.Master = 120, fx, master
			p.Metronome = MetronomeParams{On: metronomeOn, Level: 1}
		})
		e.Play()
		return e.Render(SampleRate)
	}
	clickOf := func(fx FXParams, master float64) []float64 {
		on := render(fx, master, true)
		off := render(fx, master, false)
		out := make([]float64, len(on))
		for i := range on {
			out[i] = float64(on[i][0]) - float64(off[i][0])
		}
		return out
	}

	dry := FXParams{Tone: 1}
	heavy := FXParams{WowFlutter: 1, Tone: 0.1, Crush: 1, Vinyl: 1, Saturation: 1}
	ref := clickOf(dry, 1)
	if peakOf(ref) < 0.5 {
		t.Fatalf("click peak %v too small to test", peakOf(ref))
	}
	for _, tc := range []struct {
		name   string
		fx     FXParams
		master float64
	}{
		{"heavy FX", heavy, 1},
		{"master 0.1", dry, 0.1},
		{"heavy FX, master 0", heavy, 0},
	} {
		got := clickOf(tc.fx, tc.master)
		for i := range ref {
			if math.Abs(got[i]-ref[i]) > 1e-6 {
				t.Fatalf("%s: click differs at frame %d: %v vs %v", tc.name, i, got[i], ref[i])
			}
		}
	}
}
