package engine

import (
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/ruskilli/filogen/theory"
)

// Tracker song model.
//
// A Song is an ordered list of patterns (Order) played in a loop. Every
// pattern is a table of Cells with Rows rows and one column per song channel
// (Song.Channels). Time runs down the rows, RowsPerBeat rows per beat, with
// swing applied to row pairs (see RowOffsetSamples).
//
// Tracker semantics: a note sounds on its channel until the next note, a
// NoteOff cell or the end of playback; an empty cell changes nothing. A
// channel keeps its instrument (Cell.Instr == 0 means "keep"), its volume and
// its pan between rows.
//
// # Effect commands
//
// A cell's Fx byte ('0'-'9','A'-'Z') and FxParam (0..255, shown as two hex
// digits "xy"/"xx") select a command. Tick 0 of a row is its start; a row has
// "speed" ticks (default 6, see F) evenly spread over the row's duration.
//
//	0xy  arpeggio: cycle base, +x, +y semitones every tick (000 = no effect)
//	1xx  slide pitch up by xx/32 semitone per tick (bass, chords notes)
//	2xx  slide pitch down by xx/32 semitone per tick
//	3xx  tone portamento: slide to the row's note (no retrigger) at xx/32
//	     semitone per tick; xx = 00 reuses the previous speed
//	8xx  set channel pan: 00 hard left, 80 centre, FF hard right
//	Axy  volume slide per tick: x up or (if x = 0) y down, in 1/64 units
//	Bxx  position jump to order index xx (row 0)
//	Cxx  set volume, 00..40 (hex, 0..64)
//	Dxx  pattern break: continue at row xx of the next order position
//	Fxx  xx < 20: set speed (ticks per row, affects effect rates only);
//	     xx >= 20 (hex): set tempo to xx BPM, kept within TempoMin..TempoMax (runtime only, the song BPM is kept)
//	Lxx  filter cutoff of the channel's bass/chords voice, 00..FF mapped
//	     exponentially over the instrument's useful range; reset by the next
//	     cell that names an instrument
//	Pxy  pan slide per tick: x right, or (if x = 0) y left, in 1/32 units
//	Sxx  strum for a chord cell: delay xx milliseconds between chord notes
//	     (direction: instrument parameter strumdir)
//
// Pitch effects, L and S are ignored by drum instruments. Note and volume
// semantics: a triggering note resets the channel volume to 64 unless the
// cell has a Vol or Cxx; Vol without a note just sets the volume.
const (
	// DefaultRowsPerBeat is rows per beat of a new song (16th-note rows).
	DefaultRowsPerBeat = 4
	// DefaultBeatsPerBar is the beats per bar of a new song.
	DefaultBeatsPerBar = 4
	// DefaultPatternRows is the length of a new pattern.
	DefaultPatternRows = 64
	// MinPatternRows and MaxPatternRows bound a pattern's length. Every
	// pattern has its own length; the order list plays each for its own rows.
	MinPatternRows = 1
	MaxPatternRows = 256
	// MaxRowsPerBeat bounds Song.RowsPerBeat.
	MaxRowsPerBeat = 16
	// MaxChannels bounds the channel count.
	MaxChannels = 64
	// DefaultSpeed is the number of ticks per row.
	DefaultSpeed = 6
)

// Note values of Cell.Note. Real notes are MIDI numbers NoteMin..NoteMax
// where C-4 = 60 (the file format writes C-0 = 12 ... G-9 = 127).
const (
	NoteEmpty int16 = 0
	NoteOff   int16 = -1
	NoteMin   int16 = 12
	NoteMax   int16 = 127
	// VolNone in Cell.Vol means "no volume column".
	VolNone int8 = -1
	// VolMax is the loudest Cell.Vol.
	VolMax int8 = 64
)

// Instrument types. Tonal instruments use the name of their tone generator
// as type (see ToneTypes: "pad", "keys", "epiano", ...).
const (
	TypeKick  = "kick"
	TypeSnare = "snare"
	TypeHat   = "hat"
	TypeBass  = "bass"
	// TypeChords is the legacy tonal type. An instrument of type "chords" with
	// parameter mode 0 (Pad) or 1 (Keys, the default) is converted to type
	// "pad" or "keys" when a song is normalized or a .filo file is read.
	TypeChords = "chords"
)

// InstrumentTypes lists every instrument type: kick, snare, hat, bass, the
// registered drum voices (DrumVoiceTypes) and the registered tone generators.
func InstrumentTypes() []string {
	return append(append([]string{TypeKick, TypeSnare, TypeHat, TypeBass}, DrumVoiceTypes()...), ToneTypes()...)
}

// canonicalInstrument converts the legacy type "chords" (+ "mode" param) to
// "pad" or "keys" and drops the mode parameter. Other types pass through.
func canonicalInstrument(typ string, params map[string]float64) (string, map[string]float64) {
	if typ == TypeBass {
		// Older files stored "glide" as a smoothing time in seconds; it is
		// now the glide mode, so a non-integer value means Off.
		if v, ok := params["glide"]; ok && v != math.Trunc(v) {
			out := make(map[string]float64, len(params))
			for k, v := range params {
				if k != "glide" {
					out[k] = v
				}
			}
			return typ, out
		}
	}
	if typ != TypeChords {
		return typ, params
	}
	typ = "keys"
	if v, ok := params["mode"]; ok && clamp(v, 0, 1) < 0.5 {
		typ = "pad"
	}
	out := make(map[string]float64, len(params))
	for k, v := range params {
		if k != "mode" {
			out[k] = v
		}
	}
	return typ, out
}

// Cell is one pattern cell. Build cells with EmptyCell (the zero Cell has
// Vol 0, not VolNone).
type Cell struct {
	// Note is NoteEmpty, NoteOff or a MIDI note NoteMin..NoteMax.
	Note int16
	// Chord, when Chord.Symbol is not empty, is played by a chords
	// instrument (Note is then ignored). Other instruments ignore it.
	Chord theory.Chord
	// Instr is the instrument ID (1..255); 0 keeps the channel's instrument.
	Instr uint8
	// Vol is VolNone or 0..VolMax.
	Vol int8
	// Fx is the effect command character ('0'-'9','A'-'Z') or 0 for none.
	Fx byte
	// FxParam is the two-hex-digit effect parameter.
	FxParam uint8
}

// EmptyCell returns a cell that does nothing.
func EmptyCell() Cell { return Cell{Vol: VolNone} }

// NoteCell returns a cell that plays note on instrument instr.
func NoteCell(note int16, instr uint8) Cell {
	return Cell{Note: note, Instr: instr, Vol: VolNone}
}

// ChordCell returns a cell that plays chord on instrument instr.
func ChordCell(c theory.Chord, instr uint8) Cell {
	return Cell{Chord: c, Instr: instr, Vol: VolNone}
}

// IsEmpty reports whether the cell does nothing at all.
func (c Cell) IsEmpty() bool {
	return c.Note == NoteEmpty && c.Chord.Symbol == "" && c.Instr == 0 && c.Vol < 0 && c.Fx == 0
}

// HasChord reports whether the cell carries a chord.
func (c Cell) HasChord() bool { return c.Chord.Symbol != "" }

// Triggers reports whether the cell starts a sound.
func (c Cell) Triggers() bool { return c.HasChord() || (c.Note >= NoteMin && c.Note <= NoteMax) }

// TrackPattern is one pattern. Cells is row-major: Cells[row][channel].
// Patterns held by an Engine are immutable snapshots; edit through
// Engine.EditCell or Engine.UpdateSong.
type TrackPattern struct {
	ID       int
	Rows     int
	Channels int
	Cells    [][]Cell
}

// NewTrackPattern returns an empty pattern.
func NewTrackPattern(id, rows, channels int) *TrackPattern {
	p := &TrackPattern{ID: id, Rows: rows, Channels: channels, Cells: make([][]Cell, rows)}
	for r := range p.Cells {
		p.Cells[r] = emptyRow(channels)
	}
	return p
}

func emptyRow(channels int) []Cell {
	row := make([]Cell, channels)
	for i := range row {
		row[i] = EmptyCell()
	}
	return row
}

// Clone returns a deep copy.
func (p *TrackPattern) Clone() *TrackPattern {
	q := *p
	q.Cells = make([][]Cell, len(p.Cells))
	for r := range p.Cells {
		q.Cells[r] = slices.Clone(p.Cells[r])
	}
	return &q
}

// resizeChannels pads with empty cells or trims every row to n channels.
func (p *TrackPattern) resizeChannels(n int) {
	for r := range p.Cells {
		for len(p.Cells[r]) < n {
			p.Cells[r] = append(p.Cells[r], EmptyCell())
		}
		p.Cells[r] = p.Cells[r][:n]
	}
	p.Channels = n
}

// ChannelSettings are per-channel song settings shared by all patterns.
type ChannelSettings struct {
	Name string
	// Pan is -1 (hard left) .. 0 (centre) .. +1 (hard right).
	Pan float64
	// Volume is the channel fader gain; 0 means unity (see Gain).
	Volume float64
}

// Instrument is a sound definition. Voices are instantiated per channel;
// all voices of one instrument mix into the instrument's bus, which runs
// through Chain.
type Instrument struct {
	ID     int // 1..255, shown as two hex digits
	Name   string
	Type   string
	Params map[string]float64
	Chain  ChainSpec
	// ChainBypass switches the whole chain off (see Chain.SetOff).
	ChainBypass bool
}

// Clone returns a deep copy.
func (in Instrument) Clone() Instrument {
	out := in
	out.Params = make(map[string]float64, len(in.Params))
	for k, v := range in.Params {
		out.Params[k] = v
	}
	out.Chain = in.Chain.Clone()
	return out
}

// Song is the complete musical content.
type Song struct {
	// Title is the song's name. Author, Description, License, Tags, Created
	// and Modified are optional metadata (see meta.go and the format notes in
	// filo.go). Created and Modified are UTC and only set by saving (Stamp).
	Title       string
	Author      string
	Description string // may contain newlines
	License     string // free text, e.g. "CC-BY-4.0"
	Tags        []string
	Created     time.Time
	Modified    time.Time
	BPM         float64
	// RowsPerBeat is the number of rows per beat (1..16, default 4): a row
	// lasts 60/(BPM*RowsPerBeat) seconds. Use 3 for 8th-note triplets (12/8 is
	// BeatsPerBar 4 x RowsPerBeat 3, 6/8 is BeatsPerBar 2 x RowsPerBeat 3) and
	// 6 for 16th-note triplets. Tempo always counts beats.
	RowsPerBeat int
	// BeatsPerBar (1..16, default 4) only marks bars: the metronome accents
	// every RowsPerBeat*BeatsPerBar rows and the count-in lasts one bar. Views
	// use both values to highlight beats and bars like FT2's row highlight.
	BeatsPerBar int
	// Swing delays odd rows of each pair (see RowOffsetSamples); it is
	// ignored when RowsPerBeat is odd, because a triplet grid is itself the
	// shuffle. SwingGrid 8th warps each beat (half-beat pairs).
	Swing     float64
	SwingGrid SwingGrid
	// Transpose shifts bass and chords instruments, in semitones (-12..12).
	Transpose   int
	Channels    []ChannelSettings
	Instruments []Instrument
	Patterns    []*TrackPattern
	Order       []int // pattern IDs, looped
	Master      ChainSpec
	// MasterBypass switches the whole master chain off.
	MasterBypass bool

	// grid holds the hints the grid view keeps next to the tracker data
	// (see gridview.go). Copied by value with the song.
	grid gridHints
}

// Clone returns a deep copy.
func (s *Song) Clone() *Song {
	c := s.shallowClone()
	c.Patterns = make([]*TrackPattern, len(s.Patterns))
	for i, p := range s.Patterns {
		c.Patterns[i] = p.Clone()
	}
	return c
}

// shallowClone copies everything except the (immutable) patterns, which are shared.
func (s *Song) shallowClone() *Song {
	c := *s
	c.Channels = slices.Clone(s.Channels)
	c.Order = slices.Clone(s.Order)
	c.Tags = slices.Clone(s.Tags)
	c.Master = s.Master.Clone()
	c.Patterns = slices.Clone(s.Patterns)
	c.Instruments = make([]Instrument, len(s.Instruments))
	for i, in := range s.Instruments {
		c.Instruments[i] = in.Clone()
	}
	return &c
}

// Instrument returns the instrument with the given ID, or nil.
func (s *Song) Instrument(id int) *Instrument {
	for i := range s.Instruments {
		if s.Instruments[i].ID == id {
			return &s.Instruments[i]
		}
	}
	return nil
}

// Pattern returns the pattern with the given ID, or nil.
func (s *Song) Pattern(id int) *TrackPattern {
	for _, p := range s.Patterns {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// firstOfType returns the first instrument of a type, or nil.
func (s *Song) firstOfType(typ string) *Instrument {
	for i := range s.Instruments {
		t := s.Instruments[i].Type
		if t == typ || (typ == TypeChords && IsToneType(t)) {
			return &s.Instruments[i]
		}
	}
	return nil
}

// SetChannelCount pads or trims the channel list and every pattern to n
// channels (1..MaxChannels). New channels are centred and unnamed. Patterns
// are replaced by edited copies, so this is safe on a song held elsewhere.
func (s *Song) SetChannelCount(n int) error {
	if n < 1 || n > MaxChannels {
		return fmt.Errorf("engine: channel count %d out of range 1..%d", n, MaxChannels)
	}
	for len(s.Channels) < n {
		s.Channels = append(s.Channels, ChannelSettings{})
	}
	s.Channels = s.Channels[:n]
	for i, p := range s.Patterns {
		if p.Channels != n {
			q := p.Clone()
			q.resizeChannels(n)
			s.Patterns[i] = q
		}
	}
	return nil
}

// normalize clamps every continuous value into range and fills instrument
// parameter defaults. It does not check structure (see Validate).
func (s *Song) normalize() {
	s.cleanMeta()
	s.BPM = clamp(s.BPM, TempoMin, TempoMax)
	s.Swing = clamp(s.Swing, 0, SwingMax)
	if s.SwingGrid != Swing8 {
		s.SwingGrid = Swing16
	}
	s.Transpose = int(clamp(float64(s.Transpose), -12, 12))
	if s.RowsPerBeat == 0 {
		s.RowsPerBeat = DefaultRowsPerBeat
	}
	if s.BeatsPerBar == 0 {
		s.BeatsPerBar = DefaultBeatsPerBar
	}
	for i := range s.Channels {
		s.Channels[i].Pan = clamp(s.Channels[i].Pan, -1, 1)
		if s.Channels[i].Volume != 0 {
			s.Channels[i].Volume = s.Channels[i].Gain()
		}
	}
	for i := range s.Instruments {
		in := &s.Instruments[i]
		in.Type, in.Params = canonicalInstrument(in.Type, in.Params)
		in.Params = normalizeInstrumentParams(in.Type, in.Params)
	}
	for _, p := range s.Patterns {
		for r := range p.Cells {
			for c := range p.Cells[r] {
				cell := &p.Cells[r][c]
				if cell.Vol > VolMax {
					cell.Vol = VolMax
				}
				if cell.Vol < 0 {
					cell.Vol = VolNone
				}
				if cell.Chord.Symbol != "" {
					cell.Chord = cell.Chord.Sanitized()
				}
			}
		}
	}
}

// Validate checks the song structure and reports the first problem.
func (s *Song) Validate() error {
	if err := s.validateMeta(); err != nil {
		return err
	}
	if !(s.BPM >= TempoMin && s.BPM <= TempoMax) {
		return fmt.Errorf("engine: bpm %v out of range %d..%d", s.BPM, TempoMin, TempoMax)
	}
	if s.RowsPerBeat < 1 || s.RowsPerBeat > MaxRowsPerBeat {
		return fmt.Errorf("engine: rowsPerBeat %d out of range 1..%d", s.RowsPerBeat, MaxRowsPerBeat)
	}
	if s.BeatsPerBar < 1 || s.BeatsPerBar > MaxRowsPerBeat {
		return fmt.Errorf("engine: beatsPerBar %d out of range 1..%d", s.BeatsPerBar, MaxRowsPerBeat)
	}
	if !(s.Swing >= 0 && s.Swing <= SwingMax) {
		return fmt.Errorf("engine: swing %v out of range 0..%d", s.Swing, SwingMax)
	}
	if n := len(s.Channels); n < 1 || n > MaxChannels {
		return fmt.Errorf("engine: %d channels, want 1..%d", n, MaxChannels)
	}
	for i, ch := range s.Channels {
		if !(ch.Pan >= -1 && ch.Pan <= 1) {
			return fmt.Errorf("engine: channel %d pan %v out of range -1..1", i+1, ch.Pan)
		}
	}
	seen := map[int]bool{}
	for _, in := range s.Instruments {
		if in.ID < 1 || in.ID > 255 {
			return fmt.Errorf("engine: instrument ID %d out of range 1..255", in.ID)
		}
		if seen[in.ID] {
			return fmt.Errorf("engine: duplicate instrument ID %02X", in.ID)
		}
		seen[in.ID] = true
		if !slices.Contains(InstrumentTypes(), in.Type) {
			return fmt.Errorf("engine: instrument %02X has unknown type %q", in.ID, in.Type)
		}
		if err := validateChain(in.Chain); err != nil {
			return fmt.Errorf("engine: instrument %02X chain: %w", in.ID, err)
		}
	}
	if err := validateChain(s.Master); err != nil {
		return fmt.Errorf("engine: master chain: %w", err)
	}
	pats := map[int]bool{}
	for _, p := range s.Patterns {
		if p == nil {
			return fmt.Errorf("engine: nil pattern")
		}
		if p.ID < 0 || p.ID > 255 || pats[p.ID] {
			return fmt.Errorf("engine: bad or duplicate pattern ID %d", p.ID)
		}
		pats[p.ID] = true
		if err := s.validatePattern(p, seen); err != nil {
			return err
		}
	}
	if len(s.Order) == 0 {
		return fmt.Errorf("engine: empty order list")
	}
	for i, id := range s.Order {
		if !pats[id] {
			return fmt.Errorf("engine: order[%d] names missing pattern %02X", i, id)
		}
	}
	return nil
}

func (s *Song) validatePattern(p *TrackPattern, instruments map[int]bool) error {
	if p.Rows < MinPatternRows || p.Rows > MaxPatternRows {
		return fmt.Errorf("engine: pattern %02X has %d rows, want %d..%d", p.ID, p.Rows, MinPatternRows, MaxPatternRows)
	}
	if p.Channels != len(s.Channels) {
		return fmt.Errorf("engine: pattern %02X has %d channels, song has %d (use SetChannelCount)", p.ID, p.Channels, len(s.Channels))
	}
	if len(p.Cells) != p.Rows {
		return fmt.Errorf("engine: pattern %02X has %d cell rows, want %d", p.ID, len(p.Cells), p.Rows)
	}
	for r, row := range p.Cells {
		if len(row) != p.Channels {
			return fmt.Errorf("engine: pattern %02X row %d has %d cells, want %d", p.ID, r, len(row), p.Channels)
		}
		for c, cell := range row {
			if err := validateCell(cell, instruments); err != nil {
				return fmt.Errorf("engine: pattern %02X row %d channel %d: %w", p.ID, r, c+1, err)
			}
		}
	}
	return nil
}

func validateCell(c Cell, instruments map[int]bool) error {
	if c.Note != NoteEmpty && c.Note != NoteOff && (c.Note < NoteMin || c.Note > NoteMax) {
		return fmt.Errorf("note %d out of range", c.Note)
	}
	if c.Instr != 0 && !instruments[int(c.Instr)] {
		return fmt.Errorf("unknown instrument %02X", c.Instr)
	}
	if c.Vol < VolNone || c.Vol > VolMax {
		return fmt.Errorf("volume %d out of range", c.Vol)
	}
	if c.Fx != 0 && !validFx(c.Fx) {
		return fmt.Errorf("invalid effect command %q", c.Fx)
	}
	return nil
}

func validFx(b byte) bool { return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') }

func validateChain(spec ChainSpec) error {
	for i, e := range spec {
		if _, err := NewEffect(e.Type); err != nil {
			return fmt.Errorf("slot %d: %w", i, err)
		}
	}
	return nil
}

// InstParamSpec describes one instrument parameter.
type InstParamSpec struct {
	Name          string
	Min, Max, Def float64
}

var (
	toneSpecMu    sync.Mutex
	toneSpecCache = map[string][]InstParamSpec{}
)

// toneParamSpecs lists the parameters of a tonal instrument: the chord layer's
// cutoff, level, strumdir and voices, then the tone generator's own.
func toneParamSpecs(typ string) []InstParamSpec {
	toneSpecMu.Lock()
	defer toneSpecMu.Unlock()
	if sp, ok := toneSpecCache[typ]; ok {
		return sp
	}
	g, err := NewToneGen(typ)
	if err != nil {
		return nil
	}
	d := layerDefaultsOf(g)
	mv := float64(g.Voicing().MaxVoices)
	specs := []InstParamSpec{
		{"cutoff", 100, 12000, d.Cutoff},
		{"level", 0, 1, d.Level},
		{"strumdir", 0, 1, 0},
		{"voices", 1, mv, mv},
	}
	for _, p := range g.Params() {
		specs = append(specs, InstParamSpec{p.Name, p.Min, p.Max, p.Default})
	}
	toneSpecCache[typ] = specs
	return specs
}

// The bass has the parameters waveform, cutoff, resonance, envAmount, decay,
// level and the glide pair:
//
//	glide      0 Off, 1 Legato, 2 Always (see GlideMode)
//	glidetime  glide time in ms (5..1000), the same for every interval
//
// Pitch precedence on a bass channel, highest first: an arpeggio (0xy) sets
// the pitch of every tick; a note cell with 3xx (tone portamento) slides the
// held note at the tracker speed and never uses the instrument glide (with
// nothing held it plays as a plain note, also without glide); 1xx/2xx move
// the live pitch; otherwise a new note follows the glide setting. The first
// note after Play never glides. Grid slide steps (BassStep.Slide) are 3xx
// cells.
//
// InstrumentParamSpecs lists the parameters of an instrument type. Tonal
// instruments (any ToneTypes entry) have the chord layer's parameters
//
//	cutoff    output low-pass in Hz (also the Lxx target)
//	level     0..1
//	strumdir  0 = down-strum (lowest note first), 1 = up-strum, 0.5 =
//	          alternate on every chord (< 1/3 down, > 2/3 up)
//	voices    most notes of one chord (reduced with theory.ReduceChord)
//
// followed by the tone generator's own parameters. The legacy type "chords" is
// answered like "keys".
func InstrumentParamSpecs(typ string) []InstParamSpec {
	switch typ {
	case TypeKick:
		return []InstParamSpec{{"level", 0, 1, 0.9}}
	case TypeSnare:
		return []InstParamSpec{{"level", 0, 1, 0.7}}
	case TypeHat:
		return []InstParamSpec{{"level", 0, 1, 0.6}, chokeSpec(TypeHat)}
	case TypeBass:
		return []InstParamSpec{
			{"waveform", 0, 3, float64(Saw)},
			{"cutoff", 30, 12000, 420},
			{"resonance", 0, 1, 0.25},
			{"envAmount", 0, 1, 0.4},
			{"decay", 0.02, 3, 0.3},
			{"level", 0, 1, 0.7},
			{"glide", 0, 2, 0},
			{"glidetime", 5, 1000, 80},
		}
	case TypeChords:
		return toneParamSpecs("keys")
	}
	if isDrumVoiceType(typ) {
		return drumVoiceParamSpecs(typ)
	}
	return toneParamSpecs(typ)
}

// normalizeInstrumentParams returns a complete, clamped parameter map; unknown
// names are dropped and missing ones take the type's defaults.
func normalizeInstrumentParams(typ string, in map[string]float64) map[string]float64 {
	typ, in = canonicalInstrument(typ, in)
	out := map[string]float64{}
	for _, sp := range InstrumentParamSpecs(typ) {
		v, ok := in[sp.Name]
		if !ok {
			v = sp.Def
		}
		v = clamp(v, sp.Min, sp.Max)
		if sp.Name == "waveform" || sp.Name == "voices" || sp.Name == "glide" {
			v = math.Round(v)
		}
		out[sp.Name] = v
	}
	return out
}

// NewInstrument returns an instrument of the given type with default parameters.
func NewInstrument(id int, name, typ string) Instrument {
	typ, _ = canonicalInstrument(typ, nil)
	return Instrument{ID: id, Name: name, Type: typ, Params: normalizeInstrumentParams(typ, nil)}
}

func bassParamsOf(p map[string]float64) BassParams {
	return BassParams{Waveform: Waveform(int(math.Round(p["waveform"]))), Cutoff: p["cutoff"], Resonance: p["resonance"],
		EnvAmount: p["envAmount"], Decay: p["decay"], Level: p["level"],
		Glide: GlideMode(int(math.Round(p["glide"]))), GlideTime: p["glidetime"] / 1000}
}

func bassParamMap(b BassParams) map[string]float64 {
	return map[string]float64{"waveform": float64(b.Waveform), "cutoff": b.Cutoff, "resonance": b.Resonance,
		"envAmount": b.EnvAmount, "decay": b.Decay, "level": b.Level,
		"glide": float64(b.Glide), "glidetime": b.GlideTime * 1000}
}

// chordParamsOf is the legacy ChordParams view of a tonal instrument. Params
// the tone does not have take the defaults of the nearest legacy mode.
func chordParamsOf(in *Instrument) ChordParams {
	mode := ChordKeys
	if in.Type == "pad" {
		mode = ChordPad
	}
	d := ChordDefaults(mode)
	get := func(name string, def float64) float64 {
		if v, ok := in.Params[name]; ok {
			return v
		}
		return def
	}
	return ChordParams{Mode: mode, Cutoff: get("cutoff", d.Cutoff), Attack: get("attack", d.Attack),
		Release: get("release", d.Release), Level: get("level", d.Level)}
}

// writeChordParams stores a legacy ChordParams view into the first tonal
// instrument. Pad and Keys instruments switch type with Mode (resetting their
// tone parameters); other tones keep their type and only take the shared
// cutoff, attack, release and level they have.
func writeChordParams(in *Instrument, c ChordParams) {
	legacy := map[string]float64{"cutoff": c.Cutoff, "attack": c.Attack, "release": c.Release, "level": c.Level}
	if in.Type == "pad" || in.Type == "keys" {
		in.Type = c.Mode.toneType()
		in.Params = normalizeInstrumentParams(in.Type, legacy)
		return
	}
	m := make(map[string]float64, len(in.Params))
	for k, v := range in.Params {
		m[k] = v
	}
	for k, v := range legacy {
		if _, ok := m[k]; ok {
			m[k] = v
		}
	}
	in.Params = normalizeInstrumentParams(in.Type, m)
}

// LofiClassicChain is the master chain that gave filogen its original
// sound: wow/flutter, bit crush, tone low-pass, tanh saturation, vinyl
// crackle and hiss. No chain is applied by default.
func LofiClassicChain() ChainSpec {
	return ChainSpec{
		{Type: "tape", Params: map[string]float64{"wow": 0.35, "flutter": 0.12, "saturation": 0, "tone": 1, "hiss": 0, "mix": 1}},
		{Type: "crush", Params: map[string]float64{"bits": 13.8, "downsample": 3.8, "mix": 1}},
		{Type: "tone", Params: map[string]float64{"cutoff": 600 * math.Pow(20000.0/600, 0.55), "highpass": 20, "mix": 1}},
		{Type: "saturation", Params: map[string]float64{"drive": 0.25, "mix": 1}},
		{Type: "vinyl", Params: map[string]float64{"crackle": 0.3, "dust": 0, "hiss": 0.3, "rumble": 0, "mix": 1}},
	}
}

// DefaultMasterChain returns LofiClassicChain.
//
// Deprecated: the default song has no effects; use LofiClassicChain.
func DefaultMasterChain() ChainSpec { return LofiClassicChain() }

// Default instrument IDs of DefaultSong.
const (
	InstKick   = 1
	InstSnare  = 2
	InstHat    = 3
	InstBass   = 4
	InstChords = 5
)

// Default channel indices (0-based) of DefaultSong.
const (
	ChanKick = iota
	ChanSnare
	ChanHat
	ChanBass
	ChanChords
	defaultChannelCount
)

func skeletonSong() *Song {
	return &Song{
		Title:       "filogen default",
		BPM:         80,
		RowsPerBeat: DefaultRowsPerBeat,
		BeatsPerBar: DefaultBeatsPerBar,
		Swing:       0.6,
		SwingGrid:   Swing16,
		Channels: []ChannelSettings{
			{Name: "kick"}, {Name: "snare"}, {Name: "hat", Pan: 0.25}, {Name: "bass"}, {Name: "chords", Pan: -0.1},
		},
		Instruments: []Instrument{
			NewInstrument(InstKick, "kick", TypeKick),
			NewInstrument(InstSnare, "snare", TypeSnare),
			NewInstrument(InstHat, "hat", TypeHat),
			NewInstrument(InstBass, "bass", TypeBass),
			NewInstrument(InstChords, "keys", "keys"),
		},
		Patterns: []*TrackPattern{NewTrackPattern(0, DefaultPatternRows, defaultChannelCount)},
		Order:    []int{0},
	}
}

// DefaultSong returns the boom-bap groove over Dm9 - G13 - Cmaj9/E - A7#5, one
// chord per bar in one 64-row pattern: channels kick, snare, hat, bass, chords.
// It has no effects; add LofiClassicChain() as Master for the original sound.
func DefaultSong() *Song {
	s := skeletonSong()
	s.Title = "Dusty Boom-Bap"
	s.Description = "A slow boom-bap groove at 80 BPM with a swung 16th-note hat.\nKeys walk through Dm9, G13, Cmaj9/E and A7#5, one chord a bar."
	applyGridPattern(s, DefaultPattern())
	return s
}

// EmptySong is the blank song File → New starts from: the channels and
// instruments of DefaultSong, one pattern of the default length with every
// cell empty and a Cmaj7 placeholder in all four bars, so the chord row works
// as soon as the user adds chord steps. It is titled "untitled".
func EmptySong() *Song {
	s := skeletonSong()
	s.Title = "untitled"
	var p Pattern
	for i := range p.Progression {
		p.Progression[i] = theory.MustParseChord("Cmaj7")
	}
	applyGridPattern(s, p)
	return s
}
