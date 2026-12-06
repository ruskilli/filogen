package engine

import (
	"math"
	"testing"
)

func patternOfRows(id, rows, channels int) *TrackPattern { return NewTrackPattern(id, rows, channels) }

func TestPatternsOfDifferentLengths(t *testing.T) {
	s := testSong(1, 64)
	s.Patterns = append(s.Patterns, patternOfRows(1, 12, 1), patternOfRows(2, 1, 1))
	s.Order = []int{0, 1, 2}
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.Play()
	total := 64 + 12 + 1
	ps := positions(e, int(rowSamples(80)*float64(total+3)))
	for i := 0; i < total; i++ {
		var wantOrd, wantRow int
		switch {
		case i < 64:
			wantOrd, wantRow = 0, i
		case i < 76:
			wantOrd, wantRow = 1, i-64
		default:
			wantOrd, wantRow = 2, 0
		}
		if ps[i].ord != wantOrd || ps[i].row != wantRow {
			t.Fatalf("step %d at (%d,%d), want (%d,%d)", i, ps[i].ord, ps[i].row, wantOrd, wantRow)
		}
		if i > 0 && math.Abs(float64(ps[i].at-ps[i-1].at)-rowSamples(80)) > 2 {
			t.Fatalf("row %d lasted %d samples", i, ps[i].at-ps[i-1].at)
		}
	}
	if ps[total].ord != 0 || ps[total].row != 0 {
		t.Fatalf("did not loop after the 1-row pattern: %+v", ps[total])
	}
	if got := len(e.RenderSong(1)); math.Abs(float64(got)-float64(total)*rowSamples(80)) > 3 {
		t.Fatalf("song length %d, want %.0f", got, float64(total)*rowSamples(80))
	}
}

func TestOnePatternWithOneRowAndSwing(t *testing.T) {
	s := testSong(1, 1)
	s.Swing = 1
	put(s, 0, 0, Cell{Note: 60, Instr: tKick, Vol: VolNone})
	out := render(t, s, SampleRate)
	if _, _, finite := stats(out); !finite || chPeak(out, 20000, 30000, 0) < 0.01 {
		t.Fatal("1-row pattern does not loop")
	}
}

func Test256RowPattern(t *testing.T) {
	s := testSong(2, 256)
	put(s, 255, 0, Cell{Note: 60, Instr: tKick, Vol: VolNone})
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.Play()
	ps := positions(e, int(rowSamples(80)*257))
	if ps[255].row != 255 || ps[256].row != 0 || ps[256].ord != 0 {
		t.Fatalf("256-row pattern: %+v %+v", ps[255], ps[256])
	}
	if err := New().SetSong(testSong(1, 257)); err == nil {
		t.Fatal("257 rows must be rejected")
	}
	if err := New().SetSong(testSong(1, 0)); err == nil {
		t.Fatal("0 rows must be rejected")
	}
}

func TestPatternBreakBeyondShortPatternWraps(t *testing.T) {
	s := testSong(1, 16)
	s.Patterns = append(s.Patterns, patternOfRows(1, 3, 1))
	s.Order = []int{0, 1}
	put(s, 0, 0, fxCell('D', 200)) // row 200 does not exist in the 3-row pattern
	e := New()
	_ = e.SetSong(s)
	e.Play()
	ps := positions(e, int(rowSamples(80)*5))
	if ps[1].ord != 1 || ps[1].row != 0 {
		t.Fatalf("break past the end should start the next pattern at row 0: %+v", ps)
	}
}

func TestMetronomeBeatPhaseIsContinuousAcrossPatterns(t *testing.T) {
	s := testSong(1, 6)
	s.Patterns = append(s.Patterns, patternOfRows(1, 5, 1))
	s.Order = []int{0, 1}
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.UpdateParams(func(p *Params) { p.Metronome = MetronomeParams{On: true, Level: 1} })
	e.Play()
	out := e.Render(int(rowSamples(80)*11) - 100)
	at, _ := onsets(out)
	// beats every 4 rows counted globally: rows 0, 4, 8 (the third is row 2 of the second pattern)
	if len(at) != 3 {
		t.Fatalf("%d clicks, want 3", len(at))
	}
	for k, a := range at {
		if want := float64(k*4) * rowSamples(80); math.Abs(float64(a)-want) > 40 {
			t.Fatalf("click %d at %d, want %.0f", k, a, want)
		}
	}
}

func TestGridViewHandlesShortPatterns(t *testing.T) {
	for _, rows := range []int{1, 3, 12, 20} {
		e := New()
		if err := e.UpdateSong(func(s *Song) {
			s.Patterns[0] = NewTrackPattern(0, rows, len(s.Channels))
		}); err != nil {
			t.Fatal(err)
		}
		p := DefaultPattern()
		e.SetPattern(p)
		got := e.Pattern()
		for step := 0; step < rows && step < StepsPerBar; step++ {
			if got.Kick[step] != p.Kick[step] || got.Snare[step] != p.Snare[step] {
				t.Fatalf("%d rows: step %d differs", rows, step)
			}
		}
		e.UpdatePattern(func(q *Pattern) { q.Kick[0] = !q.Kick[0] })
		e.Play()
		if _, _, finite := stats(e.Render(20000)); !finite {
			t.Fatal("non-finite")
		}
	}
}
