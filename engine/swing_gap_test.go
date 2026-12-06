package engine

import (
	"math"
	"testing"
)

// gapSwingOffset computes the start of step k (counted from bar start, in
// samples) directly from the documented formula, independently of
// StepOffsetSamples.
func gapSwingOffset(bpm, swing float64, grid SwingGrid, step int) float64 {
	p := 0.5 + 0.25*swing
	s := 60 / bpm / 4 * SampleRate // one 16th note
	if grid == Swing16 {
		pair, k := step/2, step%2
		return (float64(pair) + float64(k)*p) * 2 * s
	}
	beat, k := step/4, step%4
	var w float64 // fraction of the beat
	switch k {
	case 1:
		w = 0.5 * p
	case 2:
		w = p
	case 3:
		w = p + 0.5*(1-p)
	}
	return (float64(beat) + w) * 4 * s
}

func TestSwingOffsetsAtFourKnobPositionsForEveryStep(t *testing.T) {
	for _, bpm := range []float64{60, 97, 110} {
		for _, swing := range []float64{0, 1.0 / 3, 2.0 / 3, 1} {
			for _, grid := range []SwingGrid{Swing16, Swing8} {
				for step := 0; step < 3*StepsPerBar; step++ {
					got := StepOffsetSamples(bpm, step, swing, grid)
					want := gapSwingOffset(bpm, swing, grid, step)
					if math.Abs(got-want) > 1e-6 {
						t.Fatalf("bpm %v swing %v %v step %d: offset %v, want %v", bpm, swing, grid, step, got, want)
					}
				}
			}
		}
	}
}

func TestSwingExtremesMatchNamedFeels(t *testing.T) {
	bpm := 120.0
	s := 60 / bpm / 4 * SampleRate
	// swing 2/3 on 16ths: the odd 16th lands at 2/3 of the pair (triplet feel)
	if got := StepOffsetSamples(bpm, 1, 2.0/3, Swing16); math.Abs(got-(2.0/3)*2*s) > 1e-6 {
		t.Errorf("triplet 16th offset %v", got)
	}
	// swing 1 on 8ths: the 8th at beat position 2 lands at 3/4 of the beat (3:1 feel)
	if got := StepOffsetSamples(bpm, 2, 1, Swing8); math.Abs(got-3*s) > 1e-6 {
		t.Errorf("3:1 8th offset %v", got)
	}
}

func TestSwingBarAndBeatInvariantForEveryGridAndKnob(t *testing.T) {
	bpm := 83.0
	bar := StepsPerBar * 60 / bpm / 4 * SampleRate
	for _, grid := range []SwingGrid{Swing16, Swing8} {
		for _, swing := range []float64{0, 0.2, 1.0 / 3, 0.5, 2.0 / 3, 0.9, 1} {
			for start := 0; start < StepsPerBar*BarsPerLoop; start += 4 {
				if got := StepOffsetSamples(bpm, start, swing, grid); math.Abs(got-float64(start)*bar/StepsPerBar) > 1e-6 {
					t.Fatalf("%v swing %v: beat step %d at %v", grid, swing, start, got)
				}
			}
			end := StepOffsetSamples(bpm, StepsPerBar, swing, grid)
			if math.Abs(end-bar) > 1e-6 {
				t.Fatalf("%v swing %v: bar is %v samples, want %v", grid, swing, end, bar)
			}
		}
	}
}

func TestSwingKnobIsClampedAndGridIsValidated(t *testing.T) {
	tests := []struct {
		name  string
		swing float64
		want  float64
	}{
		{"NaN", math.NaN(), 0},
		{"-Inf", math.Inf(-1), 0},
		{"+Inf", math.Inf(1), SwingMax},
		{"negative", -0.5, 0},
		{"above max", 3, SwingMax},
		{"in range", 0.42, 0.42},
	}
	for _, tc := range tests {
		e := New()
		e.UpdateParams(func(p *Params) { p.Swing = tc.swing })
		if got := e.Params().Swing; got != tc.want {
			t.Errorf("%s: swing %v, want %v", tc.name, got, tc.want)
		}
	}

	e := New()
	e.SetParams(Params{Tempo: 90, Swing: 0.5, SwingGrid: SwingGrid(42)})
	if got := e.Params().SwingGrid; got != Swing16 {
		t.Errorf("unknown grid stored as %v, want %v", got, Swing16)
	}
}

func TestNaNSwingPlaysStraight(t *testing.T) {
	e := New()
	_ = e.SetChain(Master, nil)
	e.SetPattern(Pattern{})
	e.UpdateParams(func(p *Params) {
		p.Tempo, p.Swing = 100, math.NaN()
		p.Metronome = MetronomeParams{On: true, Level: 1}
	})
	e.Play()
	out := e.Render(2 * SampleRate)
	if _, _, finite := stats(out); !finite {
		t.Fatal("NaN swing produced non-finite audio")
	}
	beat := 60.0 / 100 * SampleRate
	at, _ := onsets(out)
	for k, a := range at {
		if math.Abs(float64(a)-float64(k)*beat) > 60 {
			t.Fatalf("click %d at %d, want about %.0f (straight)", k, a, float64(k)*beat)
		}
	}
}
