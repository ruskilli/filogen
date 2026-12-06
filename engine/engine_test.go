package engine

import (
	"bytes"
	"math"
	"testing"
)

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

func TestDefaultPatternIsAudibleAndBounded(t *testing.T) {
	e := New()
	e.Play()
	out := e.Render(SampleRate * 6)
	peak, rms, finite := stats(out)
	if !finite {
		t.Fatal("output contains NaN/Inf")
	}
	if peak > 1 {
		t.Fatalf("peak %v exceeds 1", peak)
	}
	if rms < 0.02 {
		t.Fatalf("default pattern too quiet: rms %v", rms)
	}
}

func TestStoppedEngineIsSilent(t *testing.T) {
	e := New()
	if peak, _, _ := stats(e.Render(4096)); peak != 0 {
		t.Fatalf("fresh engine not silent: %v", peak)
	}
	e.Play()
	e.Render(SampleRate)
	e.Stop()
	e.Render(SampleRate / 2) // fade
	if peak, _, _ := stats(e.Render(SampleRate)); peak != 0 {
		t.Fatalf("stopped engine not silent: %v", peak)
	}
	if e.CurrentStep() != -1 {
		t.Fatalf("CurrentStep = %d, want -1", e.CurrentStep())
	}
}

func TestFilterStableAtMaxResonance(t *testing.T) {
	n := NewNoise(5)
	for _, fc := range []float64{20, 100, 1000, 8000, 19000, 30000} {
		var f SVF
		f.Set(fc, 1)
		for i := 0; i < 200000; i++ {
			lp, bp, hp := f.Process(n.Next())
			for _, v := range []float64{lp, bp, hp} {
				if math.IsNaN(v) || math.Abs(v) > 100 {
					t.Fatalf("fc=%v unstable at sample %d: %v", fc, i, v)
				}
			}
		}
	}
}

func TestSwingDelaysOddSteps(t *testing.T) {
	fire := func(swing float64) []int {
		var s sequencer
		var at []int
		for i := 0; i < 20000 && len(at) < 4; i++ {
			if _, ok := s.tick(120, swing, Swing16); ok {
				at = append(at, i)
			}
		}
		return at
	}
	straight, swung := fire(0), fire(1) // swing 1 puts the odd step at 0.75 of the pair
	d := straight[1] - straight[0]
	if got := swung[1] - swung[0]; math.Abs(float64(got)-1.5*float64(d)) > 2 {
		t.Fatalf("odd step offset %d, want ~%v", got, 1.5*float64(d))
	}
	// A full pair of steps keeps its length.
	if math.Abs(float64(swung[2]-straight[2])) > 2 {
		t.Fatalf("even steps moved: %d vs %d", swung[2], straight[2])
	}
}

func TestTempoChangesStepDuration(t *testing.T) {
	slow := StepDurationSamples(60, 0, 0, Swing16)
	fast := StepDurationSamples(120, 0, 0, Swing16)
	if math.Abs(slow-2*fast) > 1e-9 {
		t.Fatalf("60 BPM step %v should be twice 120 BPM step %v", slow, fast)
	}
	if want := 0.25 * SampleRate; math.Abs(slow-want) > 1e-9 {
		t.Fatalf("60 BPM 16th = %v samples, want %v", slow, want)
	}
}

func TestReadFillsBufferWithOddSizes(t *testing.T) {
	e := New()
	e.Play()
	for _, size := range []int{1, 7, 8, 13, 1000, 4097} {
		buf := make([]byte, size)
		n, err := e.Read(buf)
		if n != size || err != nil {
			t.Fatalf("Read(%d) = %d, %v", size, n, err)
		}
	}
}

func TestPatternChangesAreApplied(t *testing.T) {
	e := New()
	e.SetPattern(Pattern{}) // empty pattern: no drums, bass or chords
	e.UpdateParams(func(p *Params) { p.FX.Vinyl = 0 })
	e.Play()
	if peak, _, _ := stats(e.Render(SampleRate)); peak > 1e-3 {
		t.Fatalf("empty pattern should be silent, peak %v", peak)
	}
}

func TestWriteWAVHeader(t *testing.T) {
	var b bytes.Buffer
	if err := WriteWAV(&b, [][2]float32{{0.5, -0.5}, {1.5, 0}}, SampleRate); err != nil {
		t.Fatal(err)
	}
	if b.Len() != 44+8 || string(b.Bytes()[:4]) != "RIFF" || string(b.Bytes()[8:12]) != "WAVE" {
		t.Fatalf("bad WAV: len %d", b.Len())
	}
}
