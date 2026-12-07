package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// twelveEightSong is songs/twelve-eight.filo: a lo-fi 12/8 groove (four
// beats per bar, each split into three rows) over Cmaj7 - Am7 - Dm7 - G7.
func twelveEightSong() *Song {
	s := skeletonSong()
	s.Title = "Twelve-Eight Sway"
	s.Description = "A gentle 12/8 feel at 66 BPM: four beats a bar, each split into three rows."
	s.BPM, s.RowsPerBeat, s.BeatsPerBar, s.Swing = 66, 3, 4, 0
	s.Master = LofiClassicChain()
	s.Channels[ChanHat].Pan = 0.3
	pat := NewTrackPattern(0, 48, defaultChannelCount)
	s.Patterns[0] = pat
	roots := []int16{36, 33, 38, 43}
	chords := []string{"Cmaj7", "Am7", "Dm7", "G7"}
	set := func(row, ch int, c Cell) { pat.Cells[row][ch] = c }
	for bar := 0; bar < 4; bar++ {
		b := bar * 12
		for r := 0; r < 12; r++ {
			vol := int8(26)
			switch r % 3 {
			case 0:
				vol = 64
			case 2:
				vol = 40
			}
			set(b+r, ChanHat, Cell{Note: 60, Instr: InstHat, Vol: vol})
		}
		set(b+0, ChanKick, Cell{Note: 60, Instr: InstKick, Vol: VolMax})
		set(b+6, ChanKick, Cell{Note: 60, Instr: InstKick, Vol: 56})
		set(b+3, ChanSnare, Cell{Note: 60, Instr: InstSnare, Vol: VolMax})
		set(b+9, ChanSnare, Cell{Note: 60, Instr: InstSnare, Vol: VolMax})
		set(b+0, ChanBass, NoteCell(roots[bar], InstBass))
		set(b+5, ChanBass, Cell{Note: NoteOff, Vol: VolNone})
		set(b+6, ChanBass, NoteCell(roots[bar]+12, InstBass))
		set(b+8, ChanBass, Cell{Note: NoteOff, Vol: VolNone})
		set(b+9, ChanBass, NoteCell(roots[bar]+7, InstBass))
		set(b+11, ChanBass, Cell{Note: NoteOff, Vol: VolNone})
		c := ChordCell(mustChord(chords[bar]), InstChords)
		c.Fx, c.FxParam = 'S', 10
		set(b+0, ChanChords, c)
		set(b+5, ChanChords, Cell{Note: NoteOff, Vol: VolNone})
		set(b+6, ChanChords, Cell{Chord: mustChord(chords[bar]), Instr: InstChords, Vol: 40})
		set(b+11, ChanChords, Cell{Note: NoteOff, Vol: VolNone})
	}
	return s
}

// TestSampleSongsMatchTheirSources keeps songs/*.filo in step with the code
// that defines them. Run with FILOGEN_UPDATE_SONGS=1 to rewrite the files.
func TestSampleSongsMatchTheirSources(t *testing.T) {
	for name, s := range map[string]*Song{"default.filo": DefaultSong(), "twelve-eight.filo": twelveEightSong()} {
		want, err := MarshalFilo(s)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("..", "songs", name)
		if os.Getenv("FILOGEN_UPDATE_SONGS") != "" {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is out of date (run with FILOGEN_UPDATE_SONGS=1)", name)
		}
		loaded, err := UnmarshalFilo(got)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		e := New()
		if err := e.SetSong(loaded); err != nil {
			t.Fatal(err)
		}
		e.Play()
		if p, r, finite := stats(e.Render(SampleRate * 3)); !finite || p == 0 || r < 0.01 {
			t.Fatalf("%s: peak %v rms %v", name, p, r)
		}
	}
}
