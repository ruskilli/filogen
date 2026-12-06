package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ruskilli/filogen/theory"
)

// Cell text grammar (used by the .filo format and by tracker UIs).
//
// A row is the cells of all channels joined by " | ". A cell is four fields
// separated by single spaces:
//
//	NOTE INS VOL FX      e.g.  C-4 01 40 ...     Dm9 05 .. S0C     === .. .. ...
//
//	NOTE  C-4, C#4 ... : letter A-G, '-' or '#' (sharp), octave 0-9 with
//	      C-4 = MIDI 60 (C-0 = 12 ... G-9 = 127);
//	      ===  note off (OFF is accepted too);  ...  nothing;
//	      anything else is a chord symbol for a chords instrument (Dm9,
//	      Cmaj7/G, Bb7b9; no spaces or '|'), parsed by theory.ParseChord.
//	      The field is left-aligned and padded with spaces to the widest
//	      NOTE field of its channel in the pattern (at least 3 characters),
//	      so INS, VOL and FX line up; a note field is never ambiguous
//	      because notes are exactly three characters of the forms above.
//	INS   instrument ID as two hex digits (01-FF), or ".." to keep.
//	VOL   volume as two hex digits 00-40, or ".." for none.
//	FX    effect command: one character 0-9 or A-Z followed by two hex digits
//	      (A04, 3FF, L80), or "..." for none. Digits are upper case.
//
// Parsing is case-insensitive for hex digits, accepts any run of spaces
// between fields and around '|', and reports errors with a 1-based column.

// CellError is a cell or row syntax error. Col is the 1-based column in the
// parsed text; Channel is the 1-based channel for row parses, else 0.
type CellError struct {
	Channel int
	Col     int
	Msg     string
}

func (e *CellError) Error() string {
	if e.Channel > 0 {
		return fmt.Sprintf("col %d (channel %d): %s", e.Col, e.Channel, e.Msg)
	}
	return fmt.Sprintf("col %d: %s", e.Col, e.Msg)
}

var noteLetters = [12]string{"C-", "C#", "D-", "D#", "E-", "F-", "F#", "G-", "G#", "A-", "A#", "B-"}

// NoteString returns the tracker spelling of a MIDI note ("C-4", "F#2"),
// "===" for NoteOff and "..." for NoteEmpty.
func NoteString(n int16) string {
	switch {
	case n == NoteOff:
		return "==="
	case n < NoteMin || n > NoteMax:
		return "..."
	}
	return noteLetters[n%12] + strconv.Itoa(int(n)/12-1)
}

// parseNoteToken parses "C-4" style notes.
func parseNoteToken(s string) (int16, bool) {
	if len(s) != 3 || s[2] < '0' || s[2] > '9' || (s[1] != '-' && s[1] != '#') {
		return 0, false
	}
	for pc, name := range noteLetters {
		if name == s[:2] {
			return int16((int(s[2]-'0')+1)*12 + pc), true
		}
	}
	return 0, false
}

func hexByte(s string) (uint8, bool) {
	if len(s) != 2 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 8)
	return uint8(v), err == nil
}

// FormatCell renders a cell; the note field is padded to noteWidth characters.
// It returns an error for a chord symbol that cannot be written.
func FormatCell(c Cell, noteWidth int) (string, error) {
	var note string
	switch {
	case c.HasChord():
		note = strings.Join(strings.Fields(c.Chord.Symbol), "")
		if note == "" || strings.ContainsAny(note, "|") {
			return "", fmt.Errorf("chord symbol %q cannot be written", c.Chord.Symbol)
		}
	case c.Note == NoteOff:
		note = "==="
	case c.Note >= NoteMin && c.Note <= NoteMax:
		note = NoteString(c.Note)
	default:
		note = "..."
	}
	ins, vol, fx := "..", "..", "..."
	if c.Instr != 0 {
		ins = fmt.Sprintf("%02X", c.Instr)
	}
	if c.Vol >= 0 {
		vol = fmt.Sprintf("%02X", c.Vol)
	}
	if c.Fx != 0 {
		fx = fmt.Sprintf("%c%02X", c.Fx, c.FxParam)
	}
	return fmt.Sprintf("%-*s %s %s %s", noteWidth, note, ins, vol, fx), nil
}

// FormatRow renders one row; widths gives the note-field width per channel
// (missing entries mean 3).
func FormatRow(cells []Cell, widths []int) (string, error) {
	parts := make([]string, len(cells))
	for i, c := range cells {
		w := 3
		if i < len(widths) {
			w = widths[i]
		}
		s, err := FormatCell(c, w)
		if err != nil {
			return "", fmt.Errorf("channel %d: %w", i+1, err)
		}
		parts[i] = s
	}
	return strings.Join(parts, " | "), nil
}

// NoteWidths returns the note-field width of every channel of a pattern.
func NoteWidths(p *TrackPattern) []int {
	w := make([]int, p.Channels)
	for i := range w {
		w[i] = 3
	}
	for _, row := range p.Cells {
		for i, c := range row {
			if c.HasChord() {
				w[i] = max(w[i], len(strings.Join(strings.Fields(c.Chord.Symbol), "")))
			}
		}
	}
	return w
}

type token struct {
	text string
	col  int // 1-based column of the first character
}

func fields(s string, base int) []token {
	var out []token
	i := 0
	for i < len(s) {
		if s[i] == ' ' || s[i] == '\t' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] != ' ' && s[j] != '\t' {
			j++
		}
		out = append(out, token{s[i:j], base + i + 1})
		i = j
	}
	return out
}

// ParseCell parses one cell of the grammar above.
func ParseCell(s string) (Cell, error) { return parseCellAt(s, 0, 0) }

func parseCellAt(s string, base, channel int) (Cell, error) {
	fail := func(col int, format string, a ...any) (Cell, error) {
		return Cell{}, &CellError{Channel: channel, Col: col, Msg: fmt.Sprintf(format, a...)}
	}
	toks := fields(s, base)
	if len(toks) != 4 {
		col := base + 1
		if len(toks) > 4 {
			col = toks[4].col
		}
		return fail(col, "want 4 fields NOTE INS VOL FX, found %d in %q", len(toks), strings.TrimSpace(s))
	}
	c := EmptyCell()
	nt, it, vt, ft := toks[0], toks[1], toks[2], toks[3]
	switch {
	case nt.text == "...":
	case nt.text == "===" || nt.text == "OFF":
		c.Note = NoteOff
	default:
		if n, ok := parseNoteToken(nt.text); ok {
			c.Note = n
		} else if ch, err := theory.ParseChord(nt.text); err == nil {
			c.Chord = ch
		} else {
			return fail(nt.col, "invalid note or chord %q (%v)", nt.text, err)
		}
	}
	if it.text != ".." {
		v, ok := hexByte(it.text)
		if !ok {
			return fail(it.col, "invalid instrument %q (want two hex digits or ..)", it.text)
		}
		c.Instr = v
	}
	if vt.text != ".." {
		v, ok := hexByte(vt.text)
		if !ok || v > uint8(VolMax) {
			return fail(vt.col, "invalid volume %q (want 00-40 or ..)", vt.text)
		}
		c.Vol = int8(v)
	}
	if ft.text != "..." {
		t := ft.text
		if len(t) != 3 || !validFx(t[0]) {
			return fail(ft.col, "invalid effect %q (want one of 0-9A-Z plus two hex digits, or ...)", t)
		}
		v, ok := hexByte(t[1:])
		if !ok {
			return fail(ft.col+1, "invalid effect parameter %q (want two hex digits)", t[1:])
		}
		c.Fx, c.FxParam = t[0], v
	}
	return c, nil
}

// ParseRow parses a row of cells separated by '|'.
func ParseRow(s string) ([]Cell, error) {
	var cells []Cell
	start := 0
	for ch := 1; ; ch++ {
		end := strings.IndexByte(s[start:], '|')
		seg := s[start:]
		if end >= 0 {
			seg = s[start : start+end]
		}
		c, err := parseCellAt(seg, start, ch)
		if err != nil {
			return nil, err
		}
		cells = append(cells, c)
		if end < 0 {
			return cells, nil
		}
		start += end + 1
	}
}
