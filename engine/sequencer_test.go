package engine

import (
	"math"
	"testing"
)

// fireTimes returns the sample index at which each of the first n steps fires.
func fireTimes(bpm, swing float64, grid SwingGrid, n int) []int {
	var s sequencer
	var at []int
	for i := 0; len(at) < n; i++ {
		if _, ok := s.tick(bpm, swing, grid); ok {
			at = append(at, i)
		}
	}
	return at
}

func sixteenthSamples(bpm float64) float64 { return 60 / bpm / 4 * SampleRate }

func TestStepTimingFollowsTempo(t *testing.T) {
	for _, bpm := range []float64{60, 80, 110, 120, 200} {
		fires := fireTimes(bpm, 0, Swing16, 64)
		d := sixteenthSamples(bpm)
		for k, at := range fires {
			if want := float64(k) * d; math.Abs(float64(at)-want) > 1 {
				t.Fatalf("%v BPM step %d fired at %d, want %.2f", bpm, k, at, want)
			}
		}
	}
}

// swingCases are the knob values the mapping is checked at, with the
// expected off-beat fraction of the pair.
var swingCases = []struct{ swing, p float64 }{{0, 0.5}, {2.0 / 3, 2.0 / 3}, {1, 0.75}, {0.6, 0.65}}

func TestSwing16PlacesOddStepsAtPairFraction(t *testing.T) {
	const bpm = 80
	d := sixteenthSamples(bpm)
	for _, c := range swingCases {
		fires := fireTimes(bpm, c.swing, Swing16, 32)
		for k, at := range fires {
			want := float64(k/2)*2*d + float64(k%2)*c.p*2*d
			if math.Abs(float64(at)-want) > 1.5 {
				t.Fatalf("swing %v: step %d fired at %d, want %.2f", c.swing, k, at, want)
			}
		}
	}
}

func TestSwing8PlacesStepsByBeatWarp(t *testing.T) {
	const bpm = 80
	d := sixteenthSamples(bpm)
	for _, c := range swingCases {
		// fractions of the beat for steps 0..3
		frac := [4]float64{0, c.p / 2, c.p, c.p + (1-c.p)/2}
		fires := fireTimes(bpm, c.swing, Swing8, 32)
		for k, at := range fires {
			want := (float64(k/4) + frac[k%4]) * 4 * d
			if math.Abs(float64(at)-want) > 1.5 {
				t.Fatalf("swing %v: step %d fired at %d, want %.2f", c.swing, k, at, want)
			}
		}
	}
}

func TestSwingKeepsBarAndBeatLength(t *testing.T) {
	const bpm = 80
	d := sixteenthSamples(bpm)
	for _, grid := range []SwingGrid{Swing16, Swing8} {
		for _, c := range swingCases {
			for start := 0; start < StepsPerBar; start++ {
				var sum float64
				for k := 0; k < StepsPerBar; k++ {
					sum += StepDurationSamples(bpm, start+k, c.swing, grid)
				}
				if math.Abs(sum-StepsPerBar*d) > 1e-6 {
					t.Fatalf("%v swing %v from step %d: bar lasts %v samples, want %v", grid, c.swing, start, sum, StepsPerBar*d)
				}
			}
			fires := fireTimes(bpm, c.swing, grid, 4*StepsPerBar+1)
			for beat := 0; beat <= 4*StepsPerBar/4; beat++ {
				want := float64(beat*4) * d
				if got := float64(fires[beat*4]); math.Abs(got-want) > 1.5 {
					t.Fatalf("%v swing %v: beat %d starts at %v, want %.2f", grid, c.swing, beat, got, want)
				}
			}
		}
	}
}

func TestStepOffsetSamplesMatchesDocumentedValues(t *testing.T) {
	d := sixteenthSamples(120)
	near := func(got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-6 {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	near(StepOffsetSamples(120, 1, 0, Swing16), d)
	near(StepOffsetSamples(120, 1, 2.0/3, Swing16), 4.0/3*d)
	near(StepOffsetSamples(120, 1, 1, Swing16), 1.5*d)
	near(StepOffsetSamples(120, 2, 1, Swing8), 3*d)     // 0.75 of the beat
	near(StepOffsetSamples(120, 1, 1, Swing8), 1.5*d)   // p/2 of the beat
	near(StepOffsetSamples(120, 3, 1, Swing8), 3.5*d)   // p+(1-p)/2 of the beat
	near(StepOffsetSamples(120, 16, 0.7, Swing8), 16*d) // bar start untouched
}

func TestSequencerIndexWrapsAfterLoop(t *testing.T) {
	var s sequencer
	var got []int
	for i := 0; len(got) < 2*StepsPerBar*BarsPerLoop+1; i++ {
		if idx, ok := s.tick(200, 0, Swing16); ok {
			got = append(got, idx)
		}
	}
	for k, idx := range got {
		if want := k % (StepsPerBar * BarsPerLoop); idx != want {
			t.Fatalf("event %d fired index %d, want %d", k, idx, want)
		}
	}
}

func TestTempoChangeKeepsStepSequence(t *testing.T) {
	for _, grid := range []SwingGrid{Swing16, Swing8} {
		checkTempoChange(t, grid)
	}
}

func checkTempoChange(t *testing.T, grid SwingGrid) {
	var s sequencer
	var idxs []int
	var last int
	for i := 0; i < 4*SampleRate; i++ {
		bpm := 60.0
		if i >= 2*SampleRate {
			bpm = 200
		}
		if idx, ok := s.tick(bpm, 0.7, grid); ok {
			idxs = append(idxs, idx)
			if len(idxs) > 1 && idx != (last+1)%(StepsPerBar*BarsPerLoop) {
				t.Fatalf("tempo change skipped or repeated a step: %d after %d", idx, last)
			}
			last = idx
		}
	}
	if len(idxs) < 30 {
		t.Fatalf("only %d steps fired in 4 s", len(idxs))
	}
}

type stepEvent struct{ sample, step, bar int }

// collectStepEvents renders the engine one sample at a time and records
// every change of CurrentStep, so timing is observed through the public
// status getters rather than the sequencer directly.
func collectStepEvents(e *Engine, n int) []stepEvent {
	var one [1][2]float32
	var evs []stepEvent
	last := e.CurrentStep()
	for i := 0; len(evs) < n; i++ {
		e.renderChunk(one[:])
		if s := e.CurrentStep(); s != last {
			evs = append(evs, stepEvent{i, s, e.CurrentBar()})
			last = s
		}
	}
	return evs
}

func TestEngineStepAndBarAdvanceAndWrap(t *testing.T) {
	for _, tc := range []struct {
		bpm    float64
		events int
	}{{60, 17}, {110, 4*StepsPerBar*BarsPerLoop + 1}} {
		e := New()
		e.UpdateParams(func(p *Params) { p.Tempo = tc.bpm; p.Swing = 0 })
		e.Play()
		evs := collectStepEvents(e, tc.events)
		d := sixteenthSamples(tc.bpm)
		for k, ev := range evs {
			if ev.step != k%StepsPerBar {
				t.Fatalf("%v BPM event %d: step %d, want %d", tc.bpm, k, ev.step, k%StepsPerBar)
			}
			if want := (k / StepsPerBar) % BarsPerLoop; ev.bar != want {
				t.Fatalf("%v BPM event %d: bar %d, want %d", tc.bpm, k, ev.bar, want)
			}
			if math.Abs(float64(ev.sample)-float64(k)*d) > 1.5 {
				t.Fatalf("%v BPM event %d at sample %d, want about %.1f", tc.bpm, k, ev.sample, float64(k)*d)
			}
		}
	}
}
