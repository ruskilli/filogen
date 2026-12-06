package engine

import (
	"testing"

	"github.com/ruskilli/filogen/theory"
)

func TestDegreeSemitones(t *testing.T) {
	cases := []struct {
		sym        string
		d3, d5, d7 int
	}{
		{"Cmaj7", 4, 7, 11},
		{"Cm7", 3, 7, 10},
		{"C7", 4, 7, 10},
		{"Cm7b5", 3, 6, 10},
		{"Cdim7", 3, 6, 9},
		{"Caug", 4, 8, 12},
		{"Csus2", 2, 7, 12},
		{"Csus4", 4, 7, 12},
		{"C6/9", 4, 7, 9},
		{"C", 4, 7, 12},
		{"Cm", 3, 7, 12},
		{"Cmaj7/E", 4, 7, 11}, // from the root, not the slash bass
		{"Am7/G", 3, 7, 10},
	}
	for _, c := range cases {
		ch := theory.MustParseChord(c.sym)
		for deg, want := range map[int]int{3: c.d3, 5: c.d5, 7: c.d7} {
			if got := ch.DegreeSemitones(deg); got != want {
				t.Errorf("%s degree %d = %d, want %d", c.sym, deg, got, want)
			}
		}
	}
}

func TestBassDegreeFollowsChordChange(t *testing.T) {
	e := New()
	p := DefaultPattern()
	for i := range p.Bass {
		p.Bass[i] = BassStep{}
	}
	p.Progression[0] = theory.MustParseChord("Dm7")
	p.Bass[0] = BassStep{On: true, Degree: 3}
	p.Bass[4] = BassStep{On: true, Semitone: 3} // fixed b3
	p.Bass[8] = BassStep{On: true, Degree: 7, Semitone: -12}
	e.SetPattern(p)

	noteAt := func(step int) int {
		s := e.Song()
		return int(s.Patterns[gridPatternIndex(s)].Cells[step][ChanBass].Note)
	}
	if got, want := noteAt(0), 36+2+3; got != want { // F above D
		t.Fatalf("3rd of Dm7 = %d, want %d", got, want)
	}
	if got := e.Pattern().Bass[0]; got != (BassStep{On: true, Degree: 3}) {
		t.Fatalf("marker lost on read back: %+v", got)
	}

	e.UpdatePattern(func(p *Pattern) { p.Progression[0] = theory.MustParseChord("Fmaj7") })
	if got, want := noteAt(0), 36+5+4; got != want { // A above F
		t.Fatalf("3rd of Fmaj7 = %d, want %d", got, want)
	}
	if got, want := noteAt(4), 36+5+3; got != want {
		t.Fatalf("fixed b3 should follow the root: %d, want %d", got, want)
	}
	if got, want := noteAt(8), 36+5+11-12; got != want {
		t.Fatalf("7th down = %d, want %d", got, want)
	}
	if got := e.Pattern().Bass[0]; got != (BassStep{On: true, Degree: 3}) {
		t.Fatalf("marker after chord change: %+v", got)
	}
	if got := e.Pattern().Bass[4]; got != (BassStep{On: true, Semitone: 3}) {
		t.Fatalf("fixed step changed: %+v", got)
	}
}

func TestBassDegreeFallsBackWhenTrackerEdited(t *testing.T) {
	e := New()
	p := DefaultPattern()
	p.Progression[0] = theory.MustParseChord("C")
	p.Bass[0] = BassStep{On: true, Degree: 3}
	e.SetPattern(p)
	_ = e.UpdateSong(func(s *Song) {
		s.Patterns[gridPatternIndex(s)].Cells[0][ChanBass].Note += 2 // no longer the third
	})
	if got := e.Pattern().Bass[0]; got.Degree != 0 || got.Semitone != 6 {
		t.Fatalf("expected fixed interval fallback, got %+v", got)
	}
}
