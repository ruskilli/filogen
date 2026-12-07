package engine

// The .filo song format is UTF-8 JSON:
//
//	{
//	  "format": "filogen", "version": 1,
//	  "title": "...", "bpm": 80, "rowsPerBeat": 4, "beatsPerBar": 4,
//	  "swing": 0.6, "swingGrid": "16th",          // "16th" or "8th"
//	  "transpose": 0,                              // optional, semitones
//	  "channels": [{"name": "kick", "pan": 0}, ...],
//	  "instruments": {"01": {"name": "kick", "type": "kick",
//	                         "params": {"level": 0.9}, "chain": []}, ...},
//	  "master": [{"type": "tape", "params": {...}}],
//	  "order": ["00", "01"],
//	  "patterns": {"00": {"rows": ["C-4 01 40 ... | ... .. .. ...", ...]}}
//	}
//
// Optional metadata, next to "title" (the song's name). Every field is omitted
// when empty, so files without them load unchanged, re-save byte for byte and
// keep format version 1:
//
//	"title": "My Song",
//	"author": "...",                       // up to 200 characters
//	"description": "Line one.\nLine two.", // up to 4000; newlines allowed
//	"license": "CC-BY-4.0",                // free text, up to 200
//	"tags": ["lofi", "rainy"],             // up to 32 tags of up to 50
//	"created": "2026-01-02T15:04:05Z",     // RFC 3339, UTC
//	"modified": "2026-03-04T10:00:00Z",
//
// Strings are trimmed (a description's CR/CRLF become LF), title, author,
// license and tags may not contain control characters, and the description
// only newlines among them; a file that breaks a limit is rejected, as is an
// unparsable timestamp. Timestamps are whole seconds in UTC. They are written
// by saving only (Song.Stamp): the first save sets "created" when it is
// empty, every save sets "modified". Loading, rendering and exporting never
// touch them, and MarshalFilo itself writes them as they are.
//
// Tonal instruments use their tone generator as type ("pad", "keys",
// "epiano", ...; see ToneTypes and InstrumentParamSpecs). The legacy type
// "chords" is still read, as an alias: with parameter "mode" 0 it becomes
// "pad", otherwise (mode 1 or absent) "keys", and "mode" is dropped. Files
// are always written with the new type names; the format version is unchanged.
//
// Optional "grid" section (omitted when empty; files without it load as
// before and the format version stays 1). The tracker only stores absolute
// notes, so the step-grid view saves what it cannot read back from them:
//
//	"grid": {
//	  "bassDegrees": [{"step": 0, "degree": 3, "semitone": 0}],
//	  "pushSteps": [15],
//	  "barChords": ["Cmaj7", "Dm7", "Em7", "Am7"]
//	}
//
// bassDegrees marks bass steps (0-15) that follow the chord: degree 3, 5 or 7
// is the chord's third, fifth or seventh and semitone (-12, 0 or 12) shifts
// the octave. pushSteps lists chord steps (0-15) that play the next bar's
// chord. Both are only hints: the cells stay the truth, and a marker is
// dropped on load when its note no longer matches. Per-step chords, in each
// bar, need no extra field: they are the chord cells themselves. barChords
// (one symbol per bar of the loop) is the progression and is written only when
// a bar's first row holds a chord that is not the bar's own (a step-1 chord or
// a push), which the cells alone cannot tell from the bar chord; without it
// such a cell reads as the bar chord.
//
// IDs (instruments, order, patterns) are two upper-case hex digits. Each
// pattern row is one string in the cell grammar documented in cellfmt.go; all
// rows of a pattern have the same number of channels, which must match the
// "channels" list (when the list is absent it is taken from the first
// pattern). Unknown top-level fields are ignored. MarshalFilo writes the
// canonical form (UnmarshalFilo followed by MarshalFilo reproduces it byte
// for byte), indented two spaces with a trailing newline.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ruskilli/filogen/theory"
)

// FiloFormat and FiloVersion identify the file format.
const (
	FiloFormat  = "filogen"
	FiloVersion = 1
)

type filoFile struct {
	Format      string                    `json:"format"`
	Version     int                       `json:"version"`
	Title       string                    `json:"title"`
	Author      string                    `json:"author,omitempty"`
	Description string                    `json:"description,omitempty"`
	License     string                    `json:"license,omitempty"`
	Tags        []string                  `json:"tags,omitempty"`
	Created     string                    `json:"created,omitempty"`
	Modified    string                    `json:"modified,omitempty"`
	BPM         float64                   `json:"bpm"`
	RowsPerBeat int                       `json:"rowsPerBeat"`
	BeatsPerBar int                       `json:"beatsPerBar"`
	Swing       float64                   `json:"swing"`
	SwingGrid   string                    `json:"swingGrid"`
	Transpose   int                       `json:"transpose,omitempty"`
	Channels    []filoChannel             `json:"channels"`
	Instruments map[string]filoInstrument `json:"instruments"`
	Master      ChainSpec                 `json:"master"`
	// MasterBypass is optional: true when the whole master chain is off.
	MasterBypass bool                   `json:"master_bypass,omitempty"`
	Order        []string               `json:"order"`
	Patterns     map[string]filoPattern `json:"patterns"`
	Grid         *filoGrid              `json:"grid,omitempty"`
}

type filoGrid struct {
	BassDegrees []filoBassDegree `json:"bassDegrees,omitempty"`
	PushSteps   []int            `json:"pushSteps,omitempty"`
	BarChords   []string         `json:"barChords,omitempty"`
}

type filoBassDegree struct {
	Step     int `json:"step"`
	Degree   int `json:"degree"`
	Semitone int `json:"semitone"`
}

type filoChannel struct {
	Name string  `json:"name"`
	Pan  float64 `json:"pan"`
	// Volume is the optional channel fader gain; absent means 1.
	Volume float64 `json:"volume,omitempty"`
}

type filoInstrument struct {
	Name   string             `json:"name"`
	Type   string             `json:"type"`
	Params map[string]float64 `json:"params"`
	Chain  ChainSpec          `json:"chain"`
	// Bypass is optional: true when the whole chain is switched off.
	Bypass bool `json:"bypass,omitempty"`
}

type filoPattern struct {
	Rows []string `json:"rows"`
}

// FiloError is a .filo parse error. Line and Col are 1-based positions in
// the file (0 when the problem has no position).
type FiloError struct {
	Line, Col int
	Msg       string
}

func (e *FiloError) Error() string {
	if e.Line == 0 {
		return "filo: " + e.Msg
	}
	return fmt.Sprintf("filo: line %d, col %d: %s", e.Line, e.Col, e.Msg)
}

func hexID(id int) string { return fmt.Sprintf("%02X", id) }

func parseHexID(s string) (int, bool) {
	if len(s) != 2 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 8)
	return int(v), err == nil
}

func nonNil(c ChainSpec) ChainSpec {
	if c == nil {
		return ChainSpec{}
	}
	return c
}

// MarshalFilo encodes a song in the canonical .filo form.
func MarshalFilo(s *Song) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	m := *s
	m.cleanMeta()
	f := filoFile{
		Format: FiloFormat, Version: FiloVersion, Title: m.Title, Author: m.Author, Description: m.Description,
		License: m.License, Tags: m.Tags, Created: formatTime(m.Created), Modified: formatTime(m.Modified), BPM: s.BPM,
		RowsPerBeat: s.RowsPerBeat, BeatsPerBar: s.BeatsPerBar, Swing: s.Swing, SwingGrid: s.SwingGrid.String(), Transpose: s.Transpose,
		Master: nonNil(s.Master), MasterBypass: s.MasterBypass,
		Instruments: map[string]filoInstrument{},
		Patterns:    map[string]filoPattern{},
	}
	for _, c := range s.Channels {
		f.Channels = append(f.Channels, filoChannel{Name: c.Name, Pan: c.Pan, Volume: filoVolume(c)})
	}
	for _, in := range s.Instruments {
		params := in.Params
		if params == nil {
			params = map[string]float64{}
		}
		f.Instruments[hexID(in.ID)] = filoInstrument{Name: in.Name, Type: in.Type, Params: params, Chain: nonNil(in.Chain), Bypass: in.ChainBypass}
	}
	for _, id := range s.Order {
		f.Order = append(f.Order, hexID(id))
	}
	for _, p := range s.Patterns {
		widths := NoteWidths(p)
		fp := filoPattern{Rows: make([]string, 0, p.Rows)}
		for r, row := range p.Cells {
			line, err := FormatRow(row, widths)
			if err != nil {
				return nil, fmt.Errorf("pattern %s row %d: %w", hexID(p.ID), r, err)
			}
			fp.Rows = append(fp.Rows, line)
		}
		f.Patterns[hexID(p.ID)] = fp
	}
	if !s.grid.empty() || s.progUnpinned() {
		g := &filoGrid{}
		for i, b := range s.grid.Bass {
			if b.On && b.Degree != 0 {
				g.BassDegrees = append(g.BassDegrees, filoBassDegree{Step: i, Degree: b.Degree, Semitone: b.Semitone})
			}
			if s.grid.Push[i] {
				g.PushSteps = append(g.PushSteps, i)
			}
		}
		if s.grid.HasProg && (s.grid.hasStep0() || s.progUnpinned()) {
			for _, c := range s.grid.Prog {
				g.BarChords = append(g.BarChords, c.Symbol)
			}
		}
		f.Grid = g
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(&f); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// UnmarshalFilo decodes and validates a .filo file. Errors carry file line
// and column where they can be located.
func UnmarshalFilo(data []byte) (*Song, error) {
	var f filoFile
	if err := json.Unmarshal(data, &f); err != nil {
		var se *json.SyntaxError
		var te *json.UnmarshalTypeError
		switch {
		case errors.As(err, &se):
			l, c := lineCol(data, int(se.Offset)-1)
			return nil, &FiloError{Line: l, Col: c, Msg: se.Error()}
		case errors.As(err, &te):
			l, c := lineCol(data, int(te.Offset)-1)
			return nil, &FiloError{Line: l, Col: c, Msg: te.Error()}
		}
		return nil, &FiloError{Msg: err.Error()}
	}
	if f.Format != FiloFormat {
		return nil, &FiloError{Msg: fmt.Sprintf("not a filogen song (format %q, want %q)", f.Format, FiloFormat)}
	}
	if f.Version != FiloVersion {
		return nil, &FiloError{Msg: fmt.Sprintf("unsupported version %d (this build reads version %d)", f.Version, FiloVersion)}
	}
	grid, ok := ParseSwingGrid(f.SwingGrid)
	if !ok && f.SwingGrid != "" {
		return nil, &FiloError{Msg: fmt.Sprintf("swingGrid %q, want \"16th\" or \"8th\"", f.SwingGrid)}
	}
	created, err := parseTime("created", f.Created)
	if err != nil {
		return nil, err
	}
	modified, err := parseTime("modified", f.Modified)
	if err != nil {
		return nil, err
	}
	s := &Song{Title: f.Title, Author: f.Author, Description: f.Description, License: f.License, Tags: f.Tags,
		Created: created, Modified: modified, BPM: f.BPM, RowsPerBeat: f.RowsPerBeat, BeatsPerBar: f.BeatsPerBar, Swing: f.Swing, SwingGrid: grid,
		Transpose: f.Transpose, Master: f.Master, MasterBypass: f.MasterBypass}
	if s.RowsPerBeat == 0 {
		s.RowsPerBeat = DefaultRowsPerBeat
	}
	for _, c := range f.Channels {
		s.Channels = append(s.Channels, ChannelSettings{Name: c.Name, Pan: c.Pan, Volume: c.Volume})
	}
	ids := make([]string, 0, len(f.Instruments))
	for k := range f.Instruments {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	for _, k := range ids {
		in := f.Instruments[k]
		id, ok := parseHexID(k)
		if !ok {
			return nil, &FiloError{Msg: fmt.Sprintf("instrument ID %q is not two hex digits", k)}
		}
		legacyChords := in.Type == TypeChords
		if !legacyChords && !slices.Contains(InstrumentTypes(), in.Type) {
			return nil, &FiloError{Msg: fmt.Sprintf("instrument %s has unknown type %q", k, in.Type)}
		}
		known := map[string]bool{}
		for _, sp := range InstrumentParamSpecs(in.Type) {
			known[sp.Name] = true
		}
		if legacyChords {
			known["mode"] = true
		}
		for name := range in.Params {
			if !known[name] {
				return nil, &FiloError{Msg: fmt.Sprintf("instrument %s (%s) has unknown parameter %q", k, in.Type, name)}
			}
		}
		typ, params := canonicalInstrument(in.Type, in.Params)
		s.Instruments = append(s.Instruments, Instrument{ID: id, Name: in.Name, Type: typ,
			Params: normalizeInstrumentParams(typ, params), Chain: in.Chain, ChainBypass: in.Bypass})
	}
	for _, k := range f.Order {
		id, ok := parseHexID(k)
		if !ok {
			return nil, &FiloError{Msg: fmt.Sprintf("order entry %q is not two hex digits", k)}
		}
		s.Order = append(s.Order, id)
	}
	instIDs := map[int]bool{}
	for _, in := range s.Instruments {
		instIDs[in.ID] = true
	}
	var offsets map[string][]int
	pids := make([]string, 0, len(f.Patterns))
	for k := range f.Patterns {
		pids = append(pids, k)
	}
	sort.Strings(pids)
	for _, k := range pids {
		id, ok := parseHexID(k)
		if !ok {
			return nil, &FiloError{Msg: fmt.Sprintf("pattern ID %q is not two hex digits", k)}
		}
		rows := f.Patterns[k].Rows
		p := &TrackPattern{ID: id, Rows: len(rows), Cells: make([][]Cell, len(rows))}
		// where reports an error at a column of row r of this pattern.
		where := func(r, col int, msg string) error {
			if offsets == nil {
				offsets = rowOffsets(data)
			}
			msg = fmt.Sprintf("pattern %s row %d: %s", k, r, msg)
			if offs := offsets[k]; r < len(offs) {
				l, c := lineCol(data, offs[r]+col) // offs is the opening quote; col is 1-based
				return &FiloError{Line: l, Col: c, Msg: msg}
			}
			return &FiloError{Msg: msg}
		}
		for r, line := range rows {
			cells, err := ParseRow(line)
			if err != nil {
				var ce *CellError
				if errors.As(err, &ce) {
					return nil, where(r, ce.Col, ce.Error())
				}
				return nil, where(r, 1, err.Error())
			}
			if r == 0 {
				p.Channels = len(cells)
			} else if len(cells) != p.Channels {
				return nil, where(r, 1, fmt.Sprintf("%d channels, first row has %d", len(cells), p.Channels))
			}
			for ch, c := range cells {
				if c.Instr != 0 && !instIDs[int(c.Instr)] {
					return nil, where(r, 1, fmt.Sprintf("channel %d uses unknown instrument %02X", ch+1, c.Instr))
				}
			}
			p.Cells[r] = cells
		}
		s.Patterns = append(s.Patterns, p)
	}
	if len(s.Channels) == 0 && len(s.Patterns) > 0 {
		for i := 0; i < s.Patterns[0].Channels; i++ {
			s.Channels = append(s.Channels, ChannelSettings{Name: fmt.Sprintf("ch%d", i+1)})
		}
	}
	if g := f.Grid; g != nil {
		for _, b := range g.BassDegrees {
			if b.Step < 0 || b.Step >= gridSteps || (b.Degree != 3 && b.Degree != 5 && b.Degree != 7) {
				return nil, &FiloError{Msg: fmt.Sprintf("grid.bassDegrees: step %d degree %d, want step 0-15 and degree 3, 5 or 7", b.Step, b.Degree)}
			}
			s.grid.Bass[b.Step] = BassStep{On: true, Degree: b.Degree, Semitone: int(clamp(float64(b.Semitone), -12, 24))}
		}
		for _, st := range g.PushSteps {
			if st < 0 || st >= gridSteps {
				return nil, &FiloError{Msg: fmt.Sprintf("grid.pushSteps: step %d, want 0-15", st)}
			}
			s.grid.Push[st] = true
		}
		if len(g.BarChords) > 0 {
			if len(g.BarChords) != BarsPerLoop {
				return nil, &FiloError{Msg: fmt.Sprintf("grid.barChords: %d chords, want %d", len(g.BarChords), BarsPerLoop)}
			}
			for i, sym := range g.BarChords {
				c, err := theory.ParseChord(sym)
				if err != nil {
					return nil, &FiloError{Msg: fmt.Sprintf("grid.barChords: bar %d: %v", i+1, err)}
				}
				s.grid.Prog[i] = c.Sanitized()
			}
			s.grid.HasProg = true
			s.snapStep0()
		}
	}
	s.normalize()
	if err := s.Validate(); err != nil {
		return nil, &FiloError{Msg: strings.TrimPrefix(err.Error(), "engine: ")}
	}
	return s, nil
}

// ReadFilo reads and decodes a .filo stream.
func ReadFilo(r io.Reader) (*Song, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return UnmarshalFilo(data)
}

// lineCol converts a byte offset to a 1-based line and column.
func lineCol(data []byte, off int) (line, col int) {
	off = max(0, min(off, len(data)))
	line = 1 + bytes.Count(data[:off], []byte{'\n'})
	col = off - bytes.LastIndexByte(data[:off], 0x0a)
	return line, col
}

// rowOffsets finds, for every pattern ID, the byte offset of the opening
// quote of each string in its "rows" array.
func rowOffsets(data []byte) map[string][]int {
	type frame struct {
		obj       bool
		key       string
		idx       int
		expectKey bool
	}
	out := map[string][]int{}
	dec := json.NewDecoder(bytes.NewReader(data))
	var st []frame
	done := func() {
		if n := len(st); n > 0 {
			if st[n-1].obj {
				st[n-1].expectKey = true
			} else {
				st[n-1].idx++
			}
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case json.Delim:
			switch t {
			case '{':
				st = append(st, frame{obj: true, expectKey: true})
			case '[':
				st = append(st, frame{})
			default:
				st = st[:len(st)-1]
				done()
			}
		case string:
			if n := len(st); n > 0 && st[n-1].obj && st[n-1].expectKey {
				st[n-1].key, st[n-1].expectKey = t, false
				continue
			}
			if len(st) == 4 && st[0].key == "patterns" && st[2].key == "rows" && !st[3].obj {
				end := int(dec.InputOffset()) - 1 // closing quote
				i := end - 1
				for i > 0 && !(data[i] == '"' && backslashes(data, i)%2 == 0) {
					i--
				}
				out[st[1].key] = append(out[st[1].key], i)
			}
			done()
		default:
			done()
		}
	}
}

func backslashes(data []byte, i int) int {
	n := 0
	for i--; i >= 0 && data[i] == '\\'; i-- {
		n++
	}
	return n
}

// filoVolume is the volume to store: omitted (0) at unity.
func filoVolume(c ChannelSettings) float64 {
	if g := c.Gain(); g != 1 {
		return g
	}
	return 0
}
