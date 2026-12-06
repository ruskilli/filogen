package engine

import (
	"math"
	"testing"

	"github.com/ruskilli/filogen/theory"
)

func slidePattern() Pattern {
	var p Pattern
	p.Progression = DefaultPattern().Progression
	p.Bass[0] = BassStep{On: true}
	p.Bass[8] = BassStep{On: true, Semitone: 7, Slide: true}
	return p
}

func bassCell(e *Engine, step int) Cell {
	s := e.Song()
	return s.Patterns[gridPatternIndex(s)].Cells[step][ChanBass]
}

func TestGridSlideProjectsToPortamento(t *testing.T) {
	e := New()
	e.SetPattern(slidePattern())
	c := bassCell(e, 8)
	if c.Fx != '3' || c.FxParam == 0 || c.Note != 36+2+7 {
		t.Fatalf("slide cell %+v, want a note with 3xx", c)
	}
	// 7 semitones (224/32 per tick) in about 80 ms: 2 to 4 ticks of 31 ms
	if c.FxParam < 224/5 || c.FxParam > 224/2 {
		t.Fatalf("3%02X, want 3%02X..3%02X", c.FxParam, 224/5, 224/2)
	}
	// the note before the slide is held up to it: no NoteOff 4 rows after it
	if c := bassCell(e, 4); !c.IsEmpty() {
		t.Fatalf("cell before a slide must not be a NoteOff: %+v", c)
	}
	// without the flag the gate ends after 4 rows, as before
	p := slidePattern()
	p.Bass[8].Slide = false
	e.SetPattern(p)
	if c := bassCell(e, 4); c.Note != NoteOff {
		t.Fatalf("no NoteOff after a plain note: %+v", c)
	}
	if c := bassCell(e, 8); c.Fx != 0 {
		t.Fatalf("plain note carries %c%02X", c.Fx, c.FxParam)
	}
}

func TestGridSlideRoundTripsThroughTrackerAndFilo(t *testing.T) {
	e := New()
	p := slidePattern()
	p.Bass[12] = BassStep{On: true, Degree: 5, Slide: true}
	e.SetPattern(p)
	check := func(e *Engine, where string) {
		t.Helper()
		got := e.Pattern().Bass
		if !got[8].Slide || got[8].Semitone != 7 || got[0].Slide {
			t.Fatalf("%s: step 8/0 = %+v / %+v", where, got[8], got[0])
		}
		if !got[12].Slide || got[12].Degree != 5 {
			t.Fatalf("%s: step 12 = %+v", where, got[12])
		}
	}
	check(e, "engine")

	data, err := MarshalFilo(e.Song())
	if err != nil {
		t.Fatal(err)
	}
	s, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	e2 := New()
	if err := e2.SetSong(s); err != nil {
		t.Fatal(err)
	}
	check(e2, ".filo")
	again, _ := MarshalFilo(e2.Song())
	if string(again) != string(data) {
		t.Fatal(".filo is not stable")
	}
}

func TestGridSlideWrapsToPreviousBarsChord(t *testing.T) {
	p := Pattern{}
	p.Progression = [BarsPerLoop]theory.Chord{theory.MustParseChord("C"), theory.MustParseChord("F"), theory.MustParseChord("C"), theory.MustParseChord("C")}
	p.Bass[0] = BassStep{On: true, Slide: true}
	e := New()
	e.SetPattern(p)
	// step 0 of bar 2 (F) slides from bar 1's step 0 (C): 5 semitones; bar 1 from bar 4's C: none
	s := e.Song()
	pat := s.Patterns[gridPatternIndex(s)]
	if a, b := pat.Cells[0][ChanBass].FxParam, pat.Cells[16][ChanBass].FxParam; a == 0 || b == 0 || b <= a {
		t.Fatalf("slide speeds bar1 %d bar2 %d, want bar 2 (5 st) faster than bar 1 (0 st)", a, b)
	}
	if !e.Pattern().Bass[0].Slide {
		t.Fatal("slide lost on read back")
	}
}

func TestGridSlideGlidesInAudio(t *testing.T) {
	e := New()
	p := slidePattern()
	e.SetPattern(p)
	id := e.GridInstrument(ChanBass)
	for k, v := range map[string]float64{"waveform": float64(Sine), "cutoff": 12000, "envAmount": 0, "resonance": 0, "decay": 3, "level": 1} {
		if err := e.SetInstrumentParam(id, k, v); err != nil {
			t.Fatal(err)
		}
	}
	e.UpdateParams(func(q *Params) { q.Swing = 0 })
	e.Play()
	rs := rowSec(e.Song())
	at, m := leftPitch(t, e, secs(9*rs))
	if got := pitchNear(at, m, 8*rs-0.02); math.Abs(got-38) > 0.2 {
		t.Fatalf("pitch before the slide %v, want 38 (D1)", got)
	}
	mid := pitchNear(at, m, 8*rs+0.04)
	if mid < 39 || mid > 44.5 {
		t.Fatalf("pitch in the middle of the slide %v, want between D and A", mid)
	}
	if got := pitchNear(at, m, 9*rs-0.01); math.Abs(got-45) > 0.3 {
		t.Fatalf("pitch after the slide %v, want 45", got)
	}
}
