package engine

import (
	"math"
	"testing"
)

// TestMetronomeClickBypassesFXAndMaster checks the click is mixed after the
// FX chain and ignores the master level: (metronome on - metronome off) must
// be the same click whatever the FX and master settings are.
func TestMetronomeClickBypassesFXAndMaster(t *testing.T) {
	render := func(fx ChainSpec, master float64, metronomeOn bool) [][2]float32 {
		e := New()
		_ = e.SetChain(Master, fx)
		e.SetPattern(Pattern{})
		e.UpdateParams(func(p *Params) {
			p.Tempo, p.Master = 120, master
			p.Metronome = MetronomeParams{On: metronomeOn, Level: 1}
		})
		e.Play()
		return e.Render(SampleRate)
	}
	clickOf := func(fx ChainSpec, master float64) []float64 {
		on := render(fx, master, true)
		off := render(fx, master, false)
		out := make([]float64, len(on))
		for i := range on {
			out[i] = float64(on[i][0]) - float64(off[i][0])
		}
		return out
	}

	dry := ChainSpec(nil)
	heavy := ChainSpec{
		{Type: "tape", Params: map[string]float64{"wow": 1, "flutter": 1, "saturation": 1, "hiss": 1}},
		{Type: "crush", Params: map[string]float64{"bits": 3, "downsample": 20}},
		{Type: "tone", Params: map[string]float64{"cutoff": 300}},
		{Type: "saturation", Params: map[string]float64{"drive": 1}},
		{Type: "vinyl", Params: map[string]float64{"crackle": 1, "hiss": 1, "rumble": 1}},
		{Type: "rain"}, {Type: "wind"},
	}
	ref := clickOf(dry, 1)
	if peakOf(ref) < 0.5 {
		t.Fatalf("click peak %v too small to test", peakOf(ref))
	}
	for _, tc := range []struct {
		name   string
		fx     ChainSpec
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
