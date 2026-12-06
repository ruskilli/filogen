package engine

import (
	"math"
	"testing"
)

// metroEngine returns a playing engine with an empty pattern (silent
// instruments), no master FX and the given metronome settings.
func metroEngine(m MetronomeParams) *Engine {
	e := New()
	_ = e.SetChain(Master, nil)
	e.SetPattern(Pattern{})
	e.UpdateParams(func(p *Params) {
		p.Tempo, p.Swing, p.Metronome = 120, 1, m
	})
	return e
}

// onsets returns the first sample index of every burst of non-silence, and
// the peak of each burst's first 25 ms.
func onsets(out [][2]float32) (at []int, peak []float64) {
	quiet := 0
	for i, f := range out {
		v := math.Abs(float64(f[0]))
		if v > 1e-4 {
			if quiet >= 1000 || len(at) == 0 {
				at = append(at, i)
				peak = append(peak, 0)
			}
			quiet = 0
			peak[len(peak)-1] = math.Max(peak[len(peak)-1], v)
		} else {
			quiet++
		}
	}
	return at, peak
}

// zeroCrossings counts sign changes in the first 25 ms after start.
func zeroCrossings(out [][2]float32, start int) int {
	n := 0
	for i := start + 1; i < start+SampleRate/40 && i < len(out); i++ {
		if (out[i-1][0] < 0) != (out[i][0] < 0) {
			n++
		}
	}
	return n
}

func TestMetronomeClicksOnEveryBeatWithAccentOnBeatOne(t *testing.T) {
	e := metroEngine(MetronomeParams{On: true, Level: 1})
	e.Play()
	beat := float64(SampleRate) * 60 / 120
	out := e.Render(int(2*4*beat) - 10)
	at, _ := onsets(out)
	if len(at) != 8 {
		t.Fatalf("got %d clicks in 2 bars, want 8", len(at))
	}
	for k, a := range at {
		// the first sample of a sine blip is 0 and the attack is gradual, so allow a few ms
		if math.Abs(float64(a)-float64(k)*beat) > 60 {
			t.Fatalf("click %d starts at %d, want about %.0f", k, a, float64(k)*beat)
		}
	}
	accent, normal := zeroCrossings(out, at[0]), zeroCrossings(out, at[1])
	if accent <= normal {
		t.Fatalf("accent should be higher pitched: %d vs %d zero crossings", accent, normal)
	}
	if zeroCrossings(out, at[4]) != accent || zeroCrossings(out, at[2]) != normal {
		t.Fatal("accent must be on beat 1 of every bar only")
	}
}

func TestMetronomeBeatsStayOnGridWithSwing(t *testing.T) {
	for _, g := range []SwingGrid{Swing16, Swing8} {
		e := metroEngine(MetronomeParams{On: true, Level: 1})
		e.UpdateParams(func(p *Params) { p.SwingGrid = g })
		e.Play()
		beat := float64(SampleRate) * 60 / 120
		at, _ := onsets(e.Render(int(4*beat) - 10))
		for k, a := range at {
			if math.Abs(float64(a)-float64(k)*beat) > 60 {
				t.Fatalf("%v: click %d at %d, want about %.0f", g, k, a, float64(k)*beat)
			}
		}
	}
}

func TestMetronomeOffIsSilentAndLevelScalesClick(t *testing.T) {
	e := metroEngine(MetronomeParams{Level: 1})
	e.Play()
	if peak, _, _ := stats(e.Render(SampleRate)); peak > 1e-6 {
		t.Fatalf("metronome off should be silent, peak %v", peak)
	}
	loud := metroEngine(MetronomeParams{On: true, Level: 1})
	soft := metroEngine(MetronomeParams{On: true, Level: 0.25})
	loud.Play()
	soft.Play()
	pl, _, _ := stats(loud.Render(SampleRate / 4))
	ps, _, _ := stats(soft.Render(SampleRate / 4))
	if math.Abs(ps/pl-0.25) > 0.01 {
		t.Fatalf("level 0.25 gives peak ratio %v, want 0.25", ps/pl)
	}
}

func TestMetronomeClickHasNoDCOrClipping(t *testing.T) {
	e := metroEngine(MetronomeParams{On: true, Level: 1})
	e.Play()
	out := e.Render(4 * SampleRate)
	peak, _, finite := stats(out)
	if !finite || peak > 1 {
		t.Fatalf("click output finite=%v peak=%v", finite, peak)
	}
	var sum float64
	for _, f := range out {
		sum += float64(f[0])
	}
	if math.Abs(sum/float64(len(out))) > 1e-3 {
		t.Fatalf("click has DC offset %v", sum/float64(len(out)))
	}
}

func TestRenderBarsExcludesMetronome(t *testing.T) {
	e := New()
	want := e.RenderBars(2)
	e.UpdateParams(func(p *Params) { p.Metronome = MetronomeParams{On: true, Level: 1, CountIn: true} })
	got := e.RenderBars(2)
	if len(got) != len(want) {
		t.Fatalf("length %d vs %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("metronome leaked into RenderBars at frame %d", i)
		}
	}
}

func TestCountInDelaysPatternByExactlyOneBar(t *testing.T) {
	const bpm = 120.0
	bar := int(float64(StepsPerBar) * 60 / bpm / 4 * SampleRate)
	mk := func(countIn bool) *Engine {
		e := New()
		e.UpdateParams(func(p *Params) { p.Tempo, p.Swing = bpm, 0; p.Metronome.CountIn = countIn })
		e.Play()
		return e
	}
	plain := collectStepEvents(mk(false), 3)
	e := mk(true)
	counted := collectStepEvents(e, 3)
	for k := range plain {
		if counted[k].sample-plain[k].sample != bar || counted[k].step != plain[k].step {
			t.Fatalf("event %d: count-in %+v vs plain %+v, want delay of %d", k, counted[k], plain[k], bar)
		}
	}
	e2 := mk(true)
	if !e2.counting.Load() && e2.CurrentStep() != -1 {
		t.Fatal("unexpected state before start")
	}
	e2.Render(bar / 2)
	if !e2.IsCountingIn() || e2.CurrentStep() != -1 {
		t.Fatalf("mid count-in: counting=%v step=%d", e2.IsCountingIn(), e2.CurrentStep())
	}
	e2.Render(bar)
	if e2.IsCountingIn() {
		t.Fatal("count-in should have ended")
	}
}

func TestCountInClicksWithMetronomeOffAndStopCancels(t *testing.T) {
	e := metroEngine(MetronomeParams{Level: 1, CountIn: true})
	e.Play()
	bar := SampleRate * 2
	at, _ := onsets(e.Render(bar))
	if len(at) != 4 {
		t.Fatalf("count-in produced %d clicks, want 4", len(at))
	}
	e.Stop()
	e.Render(SampleRate)
	e.Play()
	e.Render(100)
	if !e.IsCountingIn() {
		t.Fatal("count-in should restart on Play")
	}
}

func TestRenderMetronomeBarsHasCountInPlusBars(t *testing.T) {
	e := New()
	out := e.RenderMetronomeBars(2)
	beat := float64(SampleRate) * 60 / e.Params().Tempo
	at, peak := onsets(out)
	if len(at) != 12 {
		t.Fatalf("got %d clicks, want 12 (count-in bar + 2 bars)", len(at))
	}
	for k, a := range at {
		if math.Abs(float64(a)-float64(k)*beat) > 60 {
			t.Fatalf("click %d at %d, want about %.0f", k, a, float64(k)*beat)
		}
		if peak[k] < 0.1 {
			t.Fatalf("click %d too quiet: %v", k, peak[k])
		}
	}
}
