package engine

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ruskilli/filogen/theory"
)

// perBarPattern is "Cmaj7 | Dm7 G7 | Em7 | Am7": two chord steps, G7 on beat 3
// of bar 2 only.
func perBarPattern() Pattern {
	var p Pattern
	p.Progression = [BarsPerLoop]theory.Chord{mc("Cmaj7"), mc("Dm7"), mc("Em7"), mc("Am7")}
	p.ChordSteps[0] = ChordStep{On: true, Length: 8}
	p.ChordSteps[8] = ChordStep{On: true, Length: 8}
	p.SetStepChord(1, 8, mc("G7"))
	return p
}

func TestStepChordSoundsOnlyInItsBar(t *testing.T) {
	p := perBarPattern()
	for bar, want := range []string{"Cmaj7", "Dm7", "Em7", "Am7"} {
		if got := p.ChordAt(bar, 8).Symbol; bar != 1 && got != want {
			t.Errorf("bar %d step 8 sounds %s, want %s", bar+1, got, want)
		}
	}
	if got := p.ChordAt(1, 8).Symbol; got != "G7" {
		t.Fatalf("bar 2 step 8 sounds %s, want G7", got)
	}
	if got := p.ChordAt(1, 7).Symbol; got != "Dm7" {
		t.Fatalf("bar 2 step 7 sounds %s, want Dm7", got)
	}
	e := New()
	e.SetPattern(p)
	rows := chordRows(e.Song())
	want := map[int]string{0: "Cmaj7", 8: "Cmaj7", 16: "Dm7", 24: "G7", 32: "Em7", 40: "Em7", 48: "Am7", 56: "Am7"}
	if len(rows) != len(want) {
		t.Fatalf("chord cells %v, want %v", rows, want)
	}
	for r, sym := range want {
		if rows[r] != sym {
			t.Fatalf("row %d = %q, want %q (all %v)", r, rows[r], sym, rows)
		}
	}
	// Reading it back keeps G7 in bar 2 and nowhere else.
	got := e.Pattern()
	for bar := 0; bar < BarsPerLoop; bar++ {
		for step := 0; step < StepsPerBar; step++ {
			c := got.StepChords[bar][step].Symbol
			if (bar == 1 && step == 8) != (c != "") || (c != "" && c != "G7") {
				t.Fatalf("StepChords[%d][%d] = %q", bar, step, c)
			}
		}
	}
	if got.Progression != p.Progression {
		t.Fatalf("progression %v", got.Progression)
	}
}

func TestBassDegreesFollowEachBarsChord(t *testing.T) {
	p := perBarPattern()
	p.Bass[0] = BassStep{On: true, Degree: 3}
	p.Bass[4] = BassStep{On: true, Degree: 5}
	p.Bass[8] = BassStep{On: true, Degree: 7}
	p.Bass[12] = BassStep{On: true, Degree: 3}
	e := New()
	e.SetPattern(p)
	s := e.Song()
	// Third, fifth or seventh above the root of the chord sounding there.
	for bar := 0; bar < BarsPerLoop; bar++ {
		for _, step := range []int{0, 4, 8, 12} {
			c := p.ChordAt(bar, step)
			want := 36 + theory.PitchClass(c.Root) + c.DegreeSemitones(p.Bass[step].Degree)
			if got := bassNote(s, bar*StepsPerBar+step); got != want {
				t.Errorf("bar %d step %d (%s): bass %d, want %d", bar+1, step, c.Symbol, got, want)
			}
		}
	}
	// Spot checks against known intervals: the 3rd of Dm7 is F, of G7 is B.
	if got := bassNote(s, 16); got != 36+5 {
		t.Errorf("3rd of Dm7 = %d, want F", got)
	}
	if got := bassNote(s, 24); got != 36+7+10 {
		t.Errorf("7th of G7 = %d, want F", got)
	}
	if bassNote(s, 8) != 36+0+11 {
		t.Errorf("7th of Cmaj7 = %d, want B", bassNote(s, 8))
	}
	// Reading back restores the degree markers.
	if got := e.Pattern().Bass; got != p.Bass {
		t.Fatalf("bass after read-back:\n got %+v\nwant %+v", got, p.Bass)
	}
}

func TestGridTrackerGridRoundTripPerBarStepChords(t *testing.T) {
	p := perBarPattern()
	p.ChordSteps[0].Length, p.ChordSteps[8].Length = 4, 4
	p.ChordSteps[4] = ChordStep{On: true, Length: 3, Strum: 6}
	p.ChordSteps[12] = ChordStep{On: true, Length: 4}
	p.SetStepChord(0, 4, mc("Bm7b5"))
	p.SetStepChord(2, 4, mc("A7"))
	p.SetStepChord(3, 12, mc("E7"))
	p.SetStepChord(2, 0, mc("Gmaj7")) // own chord of step 1 in bar 3 only
	p.SetStepChord(3, 8, mc("D7"))
	p.Bass[0] = BassStep{On: true, Degree: 3}
	p.Bass[5] = BassStep{On: true, Semitone: 4}
	e := New()
	e.SetPattern(p)
	got := e.Pattern()
	for i, w := range p.ChordSteps {
		if g := got.ChordSteps[i]; w.On && g != w {
			t.Fatalf("chord step %d: got %+v, want %+v", i, g, w)
		} else if !w.On && g.On {
			t.Fatalf("chord step %d appeared: %+v", i, g)
		}
	}
	if got.StepChords != p.StepChords {
		t.Fatalf("grid -> tracker -> grid changed the chords:\n got %v\nwant %v", got.StepChords, p.StepChords)
	}
	if got.Progression != p.Progression || got.Bass != p.Bass {
		t.Fatalf("progression/bass changed: %v %+v", got.Progression, got.Bass)
	}
	// Writing what was read yields the same cells.
	e2 := New()
	e2.SetPattern(got)
	if a, b := chordRows(e.Song()), chordRows(e2.Song()); len(a) != len(b) {
		t.Fatalf("second write differs: %v vs %v", a, b)
	}
}

func TestStepChordEditedInTheTrackerPerBar(t *testing.T) {
	e := New()
	e.SetPattern(perBarPattern())
	id := e.Song().Patterns[0].ID
	// Bar 3's beat 3 becomes Fmaj7 through the tracker.
	if err := e.EditCell(id, 40, ChanChords, ChordCell(mc("Fmaj7"), 5)); err != nil {
		t.Fatal(err)
	}
	got := e.Pattern()
	if got.StepChords[2][8].Symbol != "Fmaj7" || got.StepChords[1][8].Symbol != "G7" || got.StepChords[0][8].Symbol != "" {
		t.Fatalf("step chords after tracker edit: %v", got.StepChords)
	}
	// Editing the first row of bar 4 changes the bar's chord.
	if err := e.EditCell(id, 48, ChanChords, ChordCell(mc("Fm7"), 5)); err != nil {
		t.Fatal(err)
	}
	if got := e.Pattern().Progression[3].Symbol; got != "Fm7" {
		t.Fatalf("bar 4 chord %q after tracker edit", got)
	}
}

func TestFiloKeepsBarChordsBehindStepOneChords(t *testing.T) {
	p := perBarPattern()
	p.SetStepChord(1, 0, mc("Bm7b5")) // bar 2 starts on its own chord, not Dm7
	p.SetStepChord(3, 0, mc("C6"))
	e := New()
	e.SetPattern(p)
	data, err := MarshalFilo(e.Song())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"barChords": [`) || !strings.Contains(string(data), `"Dm7"`) || strings.Contains(string(data), `"version": 2`) {
		t.Fatalf("barChords missing:\n%s", data[bytes.Index(data, []byte(`"grid"`)):][:200])
	}
	s2, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := MarshalFilo(s2)
	if err != nil || !bytes.Equal(data, again) {
		t.Fatalf("not canonical after reload: %v", err)
	}
	e2 := New()
	if err := e2.SetSong(s2); err != nil {
		t.Fatal(err)
	}
	got := e2.Pattern()
	if got.Progression != p.Progression || got.StepChords != p.StepChords {
		t.Fatalf("after reload:\n prog %v\nwant %v\n steps %v\nwant %v", got.Progression, p.Progression, got.StepChords, p.StepChords)
	}
	// A reloaded song does not need the engine's earlier state: a fresh
	// engine that had another progression gets the saved one.
	e3 := New()
	e3.SetPattern(DefaultPattern())
	if err := e3.SetSong(s2); err != nil {
		t.Fatal(err)
	}
	if got := e3.Pattern().Progression; got != p.Progression {
		t.Fatalf("progression after loading over another song: %v", got)
	}
	// Edits after the reload keep working, and a tracker edit of the bar
	// chord is saved too.
	if err := e3.EditCell(s2.Patterns[0].ID, 16, ChanChords, ChordCell(mc("Gm7"), 5)); err != nil {
		t.Fatal(err)
	}
	data3, _ := MarshalFilo(e3.Song())
	s3, err := UnmarshalFilo(data3)
	if err != nil {
		t.Fatal(err)
	}
	e4 := New()
	_ = e4.SetSong(s3)
	if got := e4.Pattern().Progression[1].Symbol; got != "Gm7" {
		t.Fatalf("bar 2 chord after tracker edit and reload: %q", got)
	}
}

func TestFiloWithoutStepOneChordsHasNoBarChords(t *testing.T) {
	e := New()
	e.SetPattern(perBarPattern())
	data, _ := MarshalFilo(e.Song())
	if strings.Contains(string(data), "barChords") {
		t.Fatalf("barChords written although the cells say it all:\n%s", data)
	}
	s, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	e2 := New()
	_ = e2.SetSong(s)
	if got := e2.Pattern(); got.StepChords != perBarPatternChords() || got.Progression != perBarPattern().Progression {
		t.Fatalf("reload: %v %v", got.Progression, got.StepChords)
	}
}

func perBarPatternChords() [BarsPerLoop][StepsPerBar]theory.Chord { return perBarPattern().StepChords }

func TestFiloBadBarChordsRejected(t *testing.T) {
	e := New()
	p := perBarPattern()
	p.SetStepChord(1, 0, mc("Bm7b5"))
	e.SetPattern(p)
	data, _ := MarshalFilo(e.Song())
	for name, bad := range map[string]string{
		"wrong count": strings.Replace(string(data), `"Dm7",`, "", 1),
		"bad symbol":  strings.Replace(string(data), `"Dm7"`, `"H#"`, 1),
	} {
		if _, err := UnmarshalFilo([]byte(bad)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// TestPreviousVersionFilesLoadAsPerBarChords loads what the previous version
// wrote: a step chord is a chord cell in every bar, and there is no
// barChords. The cells are per-bar chords now, and the bar chords come from
// the first rows.
func TestPreviousVersionFilesLoadAsPerBarChords(t *testing.T) {
	// Build the cells of the old write by hand: G7 on step 9 of every bar.
	e := New()
	p := perBarPattern()
	e.SetPattern(p)
	s := e.Song()
	pat := s.Patterns[0]
	for b := 0; b < BarsPerLoop; b++ {
		pat.Cells[b*StepsPerBar+8][ChanChords] = ChordCell(mc("G7"), pat.Cells[0][ChanChords].Instr)
	}
	s.grid = gridHints{}
	data, err := MarshalFilo(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "barChords") {
		t.Fatal("previous-version file has no barChords")
	}
	s2, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	e2 := New()
	if err := e2.SetSong(s2); err != nil {
		t.Fatal(err)
	}
	got := e2.Pattern()
	if got.Progression != p.Progression {
		t.Fatalf("progression %v", got.Progression)
	}
	for b := 0; b < BarsPerLoop; b++ {
		if got.StepChords[b][8].Symbol != "G7" {
			t.Fatalf("bar %d step 9 = %q, want G7", b+1, got.StepChords[b][8].Symbol)
		}
	}
	// A step-1 chord repeated in every bar reads as the bar chord there: the
	// old file never said otherwise.
	for b := 0; b < BarsPerLoop; b++ {
		s2.Patterns[0].Cells[b*StepsPerBar][ChanChords] = ChordCell(mc("Fmaj7"), pat.Cells[0][ChanChords].Instr)
	}
	e3 := New()
	if err := e3.SetSong(s2); err != nil {
		t.Fatal(err)
	}
	got = e3.Pattern()
	if got.Progression[1].Symbol != "Fmaj7" || got.StepChords[1][0].Symbol != "" {
		t.Fatalf("old step-1 chords: prog %v steps %v", got.Progression, got.StepChords[1][0])
	}
}
