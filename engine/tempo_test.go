package engine

import (
	"math"
	"testing"
)

func TestTempoRangeIsOneSourceOfTruth(t *testing.T) {
	if TempoMin != 45 || TempoMax != 300 {
		t.Fatalf("range %v..%v", float64(TempoMin), float64(TempoMax))
	}
	for _, c := range []struct{ in, want float64 }{{1, TempoMin}, {44, TempoMin}, {45, 45}, {300, 300}, {301, TempoMax}, {1e6, TempoMax}} {
		p := Params{Tempo: c.in}
		p.sanitize()
		if p.Tempo != c.want {
			t.Errorf("Params tempo %v -> %v, want %v", c.in, p.Tempo, c.want)
		}
		s := DefaultSong()
		s.BPM = c.in
		s.normalize()
		if s.BPM != c.want {
			t.Errorf("song bpm %v -> %v, want %v", c.in, s.BPM, c.want)
		}
	}
	s := DefaultSong()
	for _, bpm := range []float64{44, 301} {
		s.BPM = bpm
		if s.Validate() == nil {
			t.Errorf("bpm %v should not validate", bpm)
		}
	}
	for _, bpm := range []float64{45, 300} {
		s.BPM = bpm
		if err := s.Validate(); err != nil {
			t.Errorf("bpm %v: %v", bpm, err)
		}
	}
}

func TestRenderAtTempoLimits(t *testing.T) {
	for _, bpm := range []float64{TempoMin, TempoMax} {
		e := New()
		e.UpdateParams(func(p *Params) { p.Tempo, p.Swing = bpm, 0.6 })
		want := int(float64(StepsPerBar) * 60 / bpm / 4 * SampleRate)
		out := e.RenderBars(1)
		if len(out) != want {
			t.Fatalf("%v BPM: %d frames, want %d", bpm, len(out), want)
		}
		if peak := peakStereo(out); peak == 0 || math.IsNaN(peak) || peak > 1.5 {
			t.Fatalf("%v BPM: peak %v", bpm, peak)
		}
		m := e.RenderMetronomeBars(1)
		if len(m) != 2*want || peakStereo(m) == 0 {
			t.Fatalf("%v BPM: metronome %d frames (want %d), peak %v", bpm, len(m), 2*want, peakStereo(m))
		}
		// Swung steps stay positive and inside the bar.
		for step := 0; step < StepsPerBar; step++ {
			if d := StepDurationSamples(bpm, step, 0.6, Swing16); d <= 0 || d > float64(want) {
				t.Fatalf("%v BPM step %d duration %v", bpm, step, d)
			}
		}
	}
}

func peakStereo(x [][2]float32) float64 {
	var p float64
	for _, f := range x {
		p = math.Max(p, math.Max(math.Abs(float64(f[0])), math.Abs(float64(f[1]))))
	}
	return p
}
