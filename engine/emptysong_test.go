package engine

import "testing"

func TestEmptySong(t *testing.T) {
	s := EmptySong()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	d := DefaultSong()
	if s.Title != "untitled" {
		t.Fatalf("title %q", s.Title)
	}
	if s.BPM != d.BPM || s.RowsPerBeat != d.RowsPerBeat || s.BeatsPerBar != d.BeatsPerBar ||
		s.Swing != d.Swing || s.SwingGrid != d.SwingGrid {
		t.Fatal("timing differs from the default song")
	}
	if len(s.Channels) != 5 || len(s.Instruments) != len(d.Instruments) || len(s.Patterns) != 1 {
		t.Fatalf("shape: %d channels, %d instruments, %d patterns", len(s.Channels), len(s.Instruments), len(s.Patterns))
	}
	for i, in := range s.Instruments {
		if in.Name != d.Instruments[i].Name || in.Type != d.Instruments[i].Type {
			t.Fatalf("instrument %d = %+v", i, in)
		}
	}
	if s.Patterns[0].Rows != DefaultPatternRows {
		t.Fatalf("rows %d", s.Patterns[0].Rows)
	}
	for r, row := range s.Patterns[0].Cells {
		for ch, c := range row {
			if !c.IsEmpty() {
				t.Fatalf("cell %d/%d not empty: %+v", r, ch, c)
			}
		}
	}

	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	p := e.Pattern()
	for i := 0; i < StepsPerBar; i++ {
		if p.Kick[i] || p.Snare[i] || p.Hat[i] || p.Bass[i] != (BassStep{}) || p.ChordSteps[i].On {
			t.Fatalf("step %d not off: %+v", i, p)
		}
	}
	for b, c := range p.Progression {
		if c.Symbol != "Cmaj7" {
			t.Fatalf("bar %d chord %q", b, c.Symbol)
		}
	}
	for _, f := range e.RenderBars(4) {
		if f[0] != 0 || f[1] != 0 {
			t.Fatal("empty song is not silent")
		}
	}
}

func TestEmptySongFiloRoundTrip(t *testing.T) {
	b, err := MarshalFilo(EmptySong())
	if err != nil {
		t.Fatal(err)
	}
	s, err := UnmarshalFilo(b)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := MarshalFilo(s)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != string(b2) {
		t.Fatal("round trip changed the song")
	}
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	if got := e.Pattern().Progression[3].Symbol; got != "Cmaj7" {
		t.Fatalf("progression after load: %q", got)
	}
}
