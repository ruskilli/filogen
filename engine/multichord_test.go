package engine

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/ruskilli/filogen/theory"
)

func mc(sym string) theory.Chord { return theory.MustParseChord(sym) }

// chordRows returns the chord symbols on the chord channel of pattern 0,
// keyed by row.
func chordRows(s *Song) map[int]string {
	out := map[int]string{}
	pat := s.Patterns[gridPatternIndex(s)]
	for r := 0; r < pat.Rows; r++ {
		if c := pat.Cells[r][ChanChords]; c.HasChord() {
			out[r] = c.Chord.Symbol
		}
	}
	return out
}

func bassNote(s *Song, row int) int {
	return int(s.Patterns[gridPatternIndex(s)].Cells[row][ChanBass].Note)
}

func multiPattern() Pattern {
	var p Pattern
	p.Progression = [BarsPerLoop]theory.Chord{mc("Cmaj7"), mc("Dm7"), mc("Em7"), mc("Fmaj7")}
	p.ChordSteps[0] = ChordStep{On: true, Length: 8}
	p.ChordSteps[8] = ChordStep{On: true, Length: 8}
	p.SetStepChordAllBars(8, mc("G7"))
	return p
}

func TestTwoChordsInABarLandOnTheirRows(t *testing.T) {
	e := New()
	e.SetPattern(multiPattern())
	got := chordRows(e.Song())
	for bar, bc := range []string{"Cmaj7", "Dm7", "Em7", "Fmaj7"} {
		if got[bar*16] != bc || got[bar*16+8] != "G7" {
			t.Fatalf("bar %d: rows %d/%d = %q/%q, want %s/G7", bar+1, bar*16, bar*16+8, got[bar*16], got[bar*16+8], bc)
		}
	}
	if len(got) != 8 {
		t.Fatalf("unexpected chord cells: %v", got)
	}
}

func TestFourChordsInABarPlayInOrder(t *testing.T) {
	var p Pattern
	p.Progression = [BarsPerLoop]theory.Chord{mc("C"), mc("C"), mc("C"), mc("C")}
	p.ChordSteps[0] = ChordStep{On: true, Length: 4}
	p.ChordSteps[4] = ChordStep{On: true, Length: 4}
	p.SetStepChordAllBars(4, mc("Am7"))
	p.ChordSteps[8] = ChordStep{On: true, Length: 4}
	p.SetStepChordAllBars(8, mc("Dm7"))
	p.ChordSteps[12] = ChordStep{On: true, Length: 4}
	p.SetStepChordAllBars(12, mc("G7"))
	e := chordOnlyEngine(p)
	e.UpdateParams(func(p *Params) { p.Swing = 0 })
	row := int(60 / e.Params().Tempo / 4 * SampleRate)
	pos := 0
	for step, want := range []string{"C", "Am7", "Dm7", "G7"} {
		target := step*4*row + row/2
		e.Render(target - pos)
		pos = target
		if got := e.CurrentChord().String(); got != want {
			t.Fatalf("step %d plays %q, want %q", step*4, got, want)
		}
	}
}

func TestBassResolvesAgainstSoundingChord(t *testing.T) {
	var p Pattern
	p.Progression = [BarsPerLoop]theory.Chord{mc("Dm7"), mc("Dm7"), mc("Dm7"), mc("Dm7")}
	p.ChordSteps[0] = ChordStep{On: true, Length: 8}
	p.ChordSteps[8] = ChordStep{On: true, Length: 8}
	p.SetStepChordAllBars(8, mc("G7"))
	p.Bass[0] = BassStep{On: true, Degree: 3}    // F above D
	p.Bass[4] = BassStep{On: true, Semitone: 7}  // fixed fifth of Dm7: A
	p.Bass[8] = BassStep{On: true, Degree: 3}    // B over G7
	p.Bass[10] = BassStep{On: true, Degree: 7}   // F over G7
	p.Bass[12] = BassStep{On: true, Semitone: 7} // fixed fifth of G7: D
	p.Bass[15] = BassStep{On: true, Degree: 5, Semitone: 12}
	e := New()
	e.SetPattern(p)
	s := e.Song()
	for _, c := range []struct{ step, want int }{
		{0, 36 + 2 + 3}, {4, 36 + 2 + 7}, {8, 36 + 7 + 4}, {10, 36 + 7 + 10}, {12, 36 + 7 + 7}, {15, 36 + 7 + 7 + 12},
	} {
		if got := bassNote(s, c.step); got != c.want {
			t.Errorf("bass at step %d = %d, want %d", c.step, got, c.want)
		}
	}
	// Before the first chord step the bar chord applies.
	var q Pattern
	q.Progression = p.Progression
	q.ChordSteps[6] = ChordStep{On: true, Length: 4}
	q.SetStepChordAllBars(6, mc("G7"))
	q.Bass[2] = BassStep{On: true, Degree: 3}
	q.Bass[7] = BassStep{On: true, Degree: 3}
	e.SetPattern(q)
	if a, b := bassNote(e.Song(), 2), bassNote(e.Song(), 7); a != 36+5 || b != 36+7+4 {
		t.Fatalf("notes %d %d", a, b)
	}
}

func TestPushStepFollowsNextBarChordForBass(t *testing.T) {
	var p Pattern
	p.Progression = [BarsPerLoop]theory.Chord{mc("C"), mc("G"), mc("C"), mc("G")}
	p.ChordSteps[0] = ChordStep{On: true, Length: 14}
	p.ChordSteps[15] = ChordStep{On: true, Length: 1, Push: true}
	p.Bass[15] = BassStep{On: true}
	e := New()
	e.SetPattern(p)
	if got := bassNote(e.Song(), 15); got != 36+7 {
		t.Fatalf("bass on a pushed step = %d, want G", got)
	}
}

func TestGridTrackerGridRoundTripWithStepChords(t *testing.T) {
	p := multiPattern()
	p.ChordSteps[0].Length, p.ChordSteps[8].Length = 4, 7
	p.ChordSteps[4] = ChordStep{On: true, Length: 2, Strum: 8}
	p.SetStepChordAllBars(4, mc("Bm7b5"))
	p.ChordSteps[15] = ChordStep{On: true, Length: 1, Push: true}
	p.Bass[0] = BassStep{On: true, Degree: 3}
	p.Bass[9] = BassStep{On: true, Degree: 5, Semitone: -12}
	p.Bass[12] = BassStep{On: true, Semitone: 3}
	p.Kick[0] = true
	e := New()
	e.SetPattern(p)
	got := e.Pattern()
	for i := range p.ChordSteps {
		w, g := p.ChordSteps[i], got.ChordSteps[i]
		if !w.On && !g.On {
			continue
		}
		if w != g {
			t.Fatalf("chord step %d: got %+v, want %+v", i, g, w)
		}
	}
	if got.StepChords != p.StepChords {
		t.Fatalf("step chords:\n got %v\nwant %v", got.StepChords, p.StepChords)
	}
	if got.Bass != p.Bass || got.Progression != p.Progression {
		t.Fatalf("bass/progression changed:\n got %+v\nwant %+v", got.Bass, p.Bass)
	}
	// Reading must not disturb the progression (a step-1 chord that differs
	// from the bar chord is not a bar edit).
	p.SetStepChordAllBars(0, mc("Am7"))
	e.SetPattern(p)
	got = e.Pattern()
	if got.Progression != p.Progression || got.StepChords[0][0].Symbol != "Am7" {
		t.Fatalf("step-1 chord: prog %v step %q", got.Progression, got.StepChords[0][0].Symbol)
	}
}

func TestStepChordEqualToBarChordReadsBackAsBarChord(t *testing.T) {
	p := multiPattern()
	p.SetStepChord(0, 8, mc("Cmaj7"))
	e := New()
	e.SetPattern(p)
	got := e.Pattern()
	if c, ok := got.StepChord(0, 8); ok {
		t.Fatalf("step chord equal to the bar chord should read as unset: %+v", c)
	}
}

func TestStepChordClearedOnOffStep(t *testing.T) {
	p := multiPattern()
	p.ChordSteps[8].On = false
	p.sanitize()
	if _, ok := p.StepChord(0, 8); ok || p.StepChords[0][8].Symbol != "" {
		t.Fatal("an off step must not keep a chord")
	}
}

func TestFiloRoundTripStepChordsAndBassDegrees(t *testing.T) {
	p := multiPattern()
	p.ChordSteps[15] = ChordStep{On: true, Length: 1, Push: true}
	p.Bass[0] = BassStep{On: true, Degree: 3}
	p.Bass[8] = BassStep{On: true, Degree: 5}
	p.Bass[10] = BassStep{On: true, Degree: 7, Semitone: -12}
	p.Bass[12] = BassStep{On: true, Semitone: 4}
	e := New()
	e.SetPattern(p)
	data, err := MarshalFilo(e.Song())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"grid"`) || !strings.Contains(string(data), `"version": 1`) {
		t.Fatalf("grid section or version missing:\n%s", data[len(data)-300:])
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
	if got.Bass != p.Bass {
		t.Fatalf("bass after reload:\n got %+v\nwant %+v", got.Bass, p.Bass)
	}
	if got.StepChords[1][8].Symbol != "G7" || !got.ChordSteps[15].Push || got.StepChords[0][15].Symbol != "" {
		t.Fatalf("chord steps after reload: %+v / %+v", got.StepChords[1][8], got.ChordSteps[15])
	}
	// After a reload the bar chords come back from the first row of each bar.
	if got.Progression != p.Progression {
		t.Fatalf("progression after reload: %v", got.Progression)
	}
}

func TestOldFiloFilesLoadUnchanged(t *testing.T) {
	data, err := MarshalFilo(DefaultSong())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"grid"`) {
		t.Fatal("a song without hints must not get a grid section")
	}
	s, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := MarshalFilo(s)
	if !bytes.Equal(data, again) {
		t.Fatal("old-style file changed through load and save")
	}
	e := New()
	_ = e.SetSong(s)
	if got := e.Pattern(); got.Bass[14] != (BassStep{On: true, Semitone: 12}) || got.StepChords[0][0].Symbol != "" {
		t.Fatalf("default song read differently: %+v", got.Bass[14])
	}
	// Invalid grid content is rejected with an error, not ignored.
	bad := strings.Replace(string(data), `"patterns"`, `"grid": {"bassDegrees": [{"step": 99, "degree": 3}]}, "patterns"`, 1)
	if _, err := UnmarshalFilo([]byte(bad)); err == nil {
		t.Fatal("bad grid step accepted")
	}
}

func TestChordLayerVoiceLeadsAcrossChordsInABar(t *testing.T) {
	e := chordOnlyEngine(multiPattern())
	e.UpdateParams(func(p *Params) { p.Swing = 0 })
	row := int(60 / e.Params().Tempo / 4 * SampleRate)
	e.Render(row / 2)
	first := e.chans[ChanChords].last
	e.Render(8 * row)
	second := e.chans[ChanChords].last
	if e.CurrentChord().String() != "G7" {
		t.Fatalf("chord = %v", e.CurrentChord())
	}
	want := theory.VoiceChord(mc("G7"), &first)
	if second.Count != want.Count || second.Notes != want.Notes {
		t.Fatalf("second chord not voice led from the first: %+v vs %+v", second, want)
	}
}

// TestWriteMultichordFilo writes the demo song of the per-bar chord work when
// FILOGEN_MULTICHORD_FILO names a file: "Cmaj7 | Dm7 G7 | Em7 | Am7" at 80 BPM,
// G7 on beat 3 of bar 2 only, with a bass that follows on 3rds and 5ths.
func TestWriteMultichordFilo(t *testing.T) {
	path := os.Getenv("FILOGEN_MULTICHORD_FILO")
	if path == "" {
		t.Skip("FILOGEN_MULTICHORD_FILO not set")
	}
	p := DefaultPattern()
	p.Progression = [BarsPerLoop]theory.Chord{mc("Cmaj7"), mc("Dm7"), mc("Em7"), mc("Am7")}
	p.Bass = [StepsPerBar]BassStep{}
	for st, b := range map[int]BassStep{
		0: {On: true, Degree: 3}, 3: {On: true, Degree: 5}, 6: {On: true, Degree: 3, Semitone: 12},
		8: {On: true, Degree: 3}, 11: {On: true, Degree: 5}, 14: {On: true, Degree: 5, Semitone: -12},
	} {
		p.Bass[st] = b
	}
	p.ChordSteps = [StepsPerBar]ChordStep{}
	p.ChordSteps[0] = ChordStep{On: true, Length: 8, Strum: 10}
	p.ChordSteps[8] = ChordStep{On: true, Length: 8, Strum: 10}
	p.SetStepChord(1, 8, mc("G7"))
	e := New()
	e.SetPattern(p)
	e.UpdateParams(func(p *Params) { p.Tempo = 80 })
	data, err := MarshalFilo(e.Song())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
