package engine

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ruskilli/filogen/theory"
)

func mustChord(s string) theory.Chord { return theory.MustParseChord(s) }

func TestCellFormatParseRoundTrip(t *testing.T) {
	cells := []Cell{
		EmptyCell(),
		{Note: NoteOff, Vol: VolNone},
		{Note: 60, Instr: 1, Vol: 64},
		{Note: 25, Instr: 0xAB, Vol: 0, Fx: 'A', FxParam: 0x04},
		{Note: 127, Vol: VolNone, Fx: 'L', FxParam: 0xFF},
		{Note: 12, Vol: VolNone, Fx: '0', FxParam: 0x47},
		{Chord: mustChord("Dm9"), Instr: 5, Vol: 48, Fx: 'S', FxParam: 12},
		{Chord: mustChord("Cmaj7/G"), Vol: VolNone},
		{Chord: mustChord("A7#5"), Vol: VolNone},
		{Chord: mustChord("F#m7b5"), Vol: VolNone},
	}
	for _, c := range cells {
		for _, w := range []int{3, 9} {
			txt, err := FormatCell(c, w)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ParseCell(txt)
			if err != nil {
				t.Fatalf("%q: %v", txt, err)
			}
			if got != c {
				t.Fatalf("%q: got %+v want %+v", txt, got, c)
			}
		}
	}
	if txt, _ := FormatCell(Cell{Note: 60, Instr: 1, Vol: 64}, 3); txt != "C-4 01 40 ..." {
		t.Fatalf("format = %q", txt)
	}
	if txt, _ := FormatCell(Cell{Note: 49, Vol: VolNone}, 3); txt != "C#3 .. .. ..." {
		t.Fatalf("format = %q", txt)
	}
	if txt, _ := FormatCell(EmptyCell(), 3); txt != "... .. .. ..." {
		t.Fatalf("format = %q", txt)
	}
}

func TestRowParseWithChordsAndLowercaseHex(t *testing.T) {
	cells, err := ParseRow("C-4 01 40 ... |  Dm9 0a ..  s0c | === .. .. ...")
	if err == nil {
		t.Fatalf("lowercase effect letters are not valid: %+v", cells)
	}
	cells, err = ParseRow("C-4 01 40 ... |  Dm9 0a ..  S0c | === .. .. ...")
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) != 3 || cells[1].Instr != 0x0A || cells[1].FxParam != 0x0C || cells[2].Note != NoteOff || cells[1].Chord.Symbol != "Dm9" {
		t.Fatalf("%+v", cells)
	}
}

func TestMalformedRowsReportColumns(t *testing.T) {
	cases := []struct {
		row  string
		col  int
		want string
	}{
		{"C-4 01 40", 1, "4 fields"},
		{"C-4 01 40 ... | X?? 01 .. ...", 17, "invalid note or chord"},
		{"C-4 ZZ 40 ...", 5, "invalid instrument"},
		{"C-4 01 41 ...", 8, "invalid volume"},
		{"C-4 01 40 ... | ... .. .. 1G0", 28, "effect parameter"},
		{"C-4 01 40 A0G", 12, "effect parameter"},
		{"C-4 01 40 ... ...", 15, "4 fields"},
	}
	for _, c := range cases {
		_, err := ParseRow(c.row)
		var ce *CellError
		if !errors.As(err, &ce) {
			t.Fatalf("%q: error %v", c.row, err)
		}
		if ce.Col != c.col || !strings.Contains(ce.Msg, c.want) {
			t.Errorf("%q: col %d %q, want col %d %q", c.row, ce.Col, ce.Msg, c.col, c.want)
		}
	}
}

const handWritten = `{
  "format": "filogen", "version": 1, "title": "hand", "bpm": 90, "rowsPerBeat": 4,
  "swing": 0.5, "swingGrid": "8th", "transpose": 2,
  "channels": [{"name": "drums", "pan": -0.5}, {"name": "keys", "pan": 0.25}],
  "instruments": {
    "01": {"name": "kick", "type": "kick", "params": {"level": 0.8}},
    "0A": {"name": "ep", "type": "chords", "params": {"mode": 0}, "chain": [{"type": "saturation", "params": {"drive": 0.4}}]}
  },
  "master": [],
  "order": ["00", "01", "00"],
  "patterns": {
    "00": {"rows": [ROWS16]},
    "01": {"rows": [ROWS16B]}
  }
}`

func handSong() []byte {
	rows := make([]string, 16)
	rowsB := make([]string, 16)
	for i := range rows {
		rows[i] = `"... .. .. ... | ... .. .. ..."`
		rowsB[i] = rows[i]
	}
	rows[0] = `"C-4 01 40 ... | Cmaj7/G 0A .. S0C"`
	rows[4] = `"... .. .. 301 | === .. .. ..."`
	rowsB[0] = `"C#2 01 20 A04 | ...     .. .. ..."`
	s := strings.ReplaceAll(handWritten, "ROWS16B", strings.Join(rowsB, ","))
	return []byte(strings.ReplaceAll(s, "ROWS16", strings.Join(rows, ",")))
}

func TestFiloRoundTripOfHandWrittenSong(t *testing.T) {
	s, err := UnmarshalFilo(handSong())
	if err != nil {
		t.Fatal(err)
	}
	if s.BPM != 90 || s.SwingGrid != Swing8 || s.Transpose != 2 || len(s.Channels) != 2 || s.Channels[0].Pan != -0.5 {
		t.Fatalf("header: %+v", s)
	}
	if got := s.Patterns[0].Cells[0][1]; got.Chord.Symbol != "Cmaj7/G" || got.Instr != 0x0A || got.Fx != 'S' {
		t.Fatalf("cell: %+v", got)
	}
	if s.Instrument(0x0A).Params["mode"] != 0 || len(s.Instrument(0x0A).Chain) != 1 || s.Instrument(0x0A).Params["attack"] != 0.3 {
		t.Fatalf("instrument: %+v", s.Instrument(0x0A))
	}
	out, err := MarshalFilo(s)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := UnmarshalFilo(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out2, err := MarshalFilo(s2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, out2) {
		t.Fatalf("not stable:\n%s\n---\n%s", out, out2)
	}
	if !reflect.DeepEqual(s.Patterns, s2.Patterns) || !reflect.DeepEqual(s.Channels, s2.Channels) {
		t.Fatal("song changed through the round trip")
	}
	// chord column is aligned to the widest symbol
	if !strings.Contains(string(out), "...     .. .. ...") {
		t.Fatalf("chord column not padded:\n%s", out)
	}
}

func TestFiloRoundTripOfDefaultSong(t *testing.T) {
	for _, s := range []*Song{DefaultSong(), func() *Song { d := DefaultSong(); d.Master = LofiClassicChain(); return d }()} {
		b, err := MarshalFilo(s)
		if err != nil {
			t.Fatal(err)
		}
		got, err := UnmarshalFilo(b)
		if err != nil {
			t.Fatal(err)
		}
		b2, _ := MarshalFilo(got)
		if !bytes.Equal(b, b2) {
			t.Fatal("canonical output is not stable")
		}
		if !reflect.DeepEqual(got.Patterns[0].Cells, s.Patterns[0].Cells) {
			t.Fatal("cells changed")
		}
		if got.BPM != s.BPM || got.Swing != s.Swing || len(got.Instruments) != 5 || !reflect.DeepEqual(got.Channels, s.Channels) {
			t.Fatalf("header changed: %+v", got)
		}
	}
	// the sample file shipped in songs/ must be the canonical default song
	b, _ := MarshalFilo(DefaultSong())
	if !strings.Contains(string(b), `"rows": [`) || !strings.Contains(string(b), "C-4 01 40 ...") {
		t.Fatalf("unexpected canonical form:\n%.600s", b)
	}
}

func TestFiloErrorsHaveLineAndColumn(t *testing.T) {
	good := string(handSong())
	lines := strings.Split(good, "\n")
	// find the line of pattern 00 row 0 and break its volume
	bad := strings.Replace(good, `"C-4 01 40 ... | Cmaj7/G`, `"C-4 01 4Z ... | Cmaj7/G`, 1)
	_, err := UnmarshalFilo([]byte(bad))
	var fe *FiloError
	if !errors.As(err, &fe) || fe.Line == 0 {
		t.Fatalf("want located error, got %v", err)
	}
	wantLine := 0
	for i, l := range strings.Split(bad, "\n") {
		if strings.Contains(l, "4Z") {
			wantLine = i + 1
		}
	}
	if fe.Line != wantLine {
		t.Fatalf("line %d, want %d (%v)", fe.Line, wantLine, err)
	}
	col := strings.Index(strings.Split(bad, "\n")[wantLine-1], "4Z") + 1
	if fe.Col != col || !strings.Contains(fe.Msg, "invalid volume") || !strings.Contains(fe.Msg, "pattern 00 row 0") {
		t.Fatalf("got %v, want col %d", err, col)
	}
	_ = lines

	for name, c := range map[string]struct{ from, to, want string }{
		"version":  {`"version": 1`, `"version": 2`, "unsupported version 2"},
		"format":   {`"format": "filogen"`, `"format": "other"`, "not a filogen"},
		"channels": {`"channels": [{"name": "drums", "pan": -0.5}, {"name": "keys", "pan": 0.25}]`, `"channels": [{"name": "drums"}]`, "channels"},
		"instr":    {`C-4 01 40`, `C-4 07 40`, "unknown instrument 07"},
		"param":    {`"level": 0.8`, `"loudness": 0.8`, "unknown parameter"},
		"order":    {`["00", "01", "00"]`, `["00", "05"]`, "missing pattern 05"},
		"grid":     {`"8th"`, `"32nd"`, "swingGrid"},
		"chain":    {`"saturation"`, `"warble"`, "warble"},
	} {
		_, err := UnmarshalFilo([]byte(strings.Replace(good, c.from, c.to, 1)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want containing %q", name, err, c.want)
		}
	}
	_, err = UnmarshalFilo([]byte("{\n  \"format\": \"filogen\",\n  oops\n}"))
	if !errors.As(err, &fe) || fe.Line != 3 {
		t.Fatalf("syntax error should be on line 3, got %v", err)
	}
}

func TestFiloSongPlays(t *testing.T) {
	s, err := UnmarshalFilo(handSong())
	if err != nil {
		t.Fatal(err)
	}
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.Play()
	if p, _, finite := stats(e.Render(SampleRate)); !finite || p == 0 {
		t.Fatalf("peak %v finite %v", p, finite)
	}
}
