package engine

import (
	"math"

	"github.com/ruskilli/filogen/theory"
)

// The grid view maps the one-bar Pattern (a 16-step grid plus a four-bar
// progression, the model of the original step-grid UI) onto the song model.
//
// It owns channels 0..4 (kick, snare, hat, bass, chords; ChanKick..ChanChords)
// of the first pattern in the order list, the first instrument of each type
// and Song.Transpose:
//
//   - Kick/Snare/Hat: a step is a note cell (C-4, vol 40; hat vols 40/2A/1A
//     for the accented/8th/16th steps) on the matching row of every bar.
//   - Bass: a step is a note cell 36 + pitch class of the bass note of the
//     chord sounding at that step + Semitone (or the chord's third, fifth or
//     seventh for a BassStep.Degree). A NoteOff follows after the original
//     gate of up to 4 rows.
//   - Chords: a trigger is a chord cell holding the step's own chord in that
//     bar, else the bar's chord (next bar's when Push), an Sxx cell for Strum
//     and a NoteOff Length rows later. The chord sounding at a step is the
//     latest chord step's at or before it in the bar (Pattern.ChordAt).
//
// The drum, bass and chord rhythm of a Pattern is one bar replicated over all
// BarsPerLoop bars (64 rows) when applied; reading it back takes the rhythm
// from bar 1. The chord identities are per bar (Pattern.StepChords), written
// to and read from the chord cells of each bar. Songs that do not follow this
// shape are read as well as they can be, and applying a Pattern overwrites
// those five channels of the first pattern.

const gridSteps = StepsPerBar

// gridHints is what the grid view remembers about the song beyond the
// tracker cells, which only hold absolute notes and chords. It lives in the
// Song so that it follows the song through edits and (Bass, Push) is saved in
// the .filo "grid" section.
type gridHints struct {
	// Bass are the steps last written by SetPattern; the chord-following
	// ones (Degree != 0) are the markers gridPattern restores.
	Bass [gridSteps]BassStep
	// Push marks chord steps that play the next bar's chord. The cell alone
	// cannot tell a push from a step chord that happens to equal it.
	Push [gridSteps]bool
	// HasProg says that Prog is the progression the song was written with.
	// Only then are the bar chords known where a step-1 chord (or a push on
	// step 1) hides them in the first row of the bar.
	HasProg bool
	Prog    [BarsPerLoop]theory.Chord
	// Step0 are the chord cells on the first row of each bar that differ from
	// Prog, as of the last write or edit: an own chord of step 1 (or a push)
	// that must not be mistaken for an edit of the bar's chord. Derived from
	// the cells, see snapStep0.
	Step0 [BarsPerLoop]theory.Chord
}

// snapStep0 recomputes the first-row chords of s.grid.Step0 from the cells.
func (s *Song) snapStep0() {
	s.grid.Step0 = [BarsPerLoop]theory.Chord{}
	if !s.grid.HasProg || len(s.Channels) <= ChanChords || len(s.Order) == 0 || len(s.Patterns) == 0 {
		return
	}
	pat := s.Patterns[gridPatternIndex(s)]
	for b := 0; b < BarsPerLoop && b*gridSteps < pat.Rows; b++ {
		if c := pat.Cells[b*gridSteps][ChanChords]; c.HasChord() && c.Chord != s.grid.Prog[b] {
			s.grid.Step0[b] = c.Chord
		}
	}
}

// progUnpinned reports whether the song carries a progression in its hints
// that the cells do not show: some bar has no chord on its first row (an empty
// song, or a chord row that starts later in the bar). Such a progression is
// saved in the .filo "grid" section, else it would be lost on load.
func (s *Song) progUnpinned() bool {
	if !s.grid.HasProg || len(s.Channels) <= ChanChords || len(s.Order) == 0 || len(s.Patterns) == 0 {
		return false
	}
	pat := s.Patterns[gridPatternIndex(s)]
	for b := 0; b < BarsPerLoop && b*gridSteps < pat.Rows; b++ {
		if !pat.Cells[b*gridSteps][ChanChords].HasChord() {
			return true
		}
	}
	return false
}

// hasStep0 reports whether any bar's first row hides the bar chord.
func (h gridHints) hasStep0() bool {
	for _, c := range h.Step0 {
		if c.Symbol != "" {
			return true
		}
	}
	return false
}

func (h gridHints) empty() bool {
	for i := range h.Bass {
		if h.Bass[i].On && h.Bass[i].Degree != 0 || h.Push[i] {
			return false
		}
	}
	return !h.HasProg || !h.hasStep0()
}

func gridPatternIndex(s *Song) int {
	id := s.Order[0]
	for i, p := range s.Patterns {
		if p.ID == id {
			return i
		}
	}
	return 0
}

func gridInstrumentID(s *Song, typ string) uint8 {
	if in := s.firstOfType(typ); in != nil {
		return uint8(in.ID)
	}
	for id := 1; id <= 255; id++ {
		if s.Instrument(id) == nil {
			s.Instruments = append(s.Instruments, NewInstrument(id, typ, typ))
			return uint8(id)
		}
	}
	return 0
}

func hatVolume(step int) int8 {
	switch {
	case step%4 == 0:
		return VolMax
	case step%2 == 0:
		return 42
	}
	return 26
}

// applyGridPattern writes p into s (see the grid view notes above). s must be
// a private copy; the edited pattern is replaced, never modified in place.
func applyGridPattern(s *Song, p Pattern) {
	p.sanitize()
	if len(s.Channels) < defaultChannelCount {
		_ = s.SetChannelCount(defaultChannelCount)
	}
	ids := map[string]uint8{}
	for ch := ChanKick; ch <= ChanChords; ch++ {
		t := gridChannelType[ch]
		ids[t] = gridChannelInstrument(s, ch, t, true)
	}
	idx := gridPatternIndex(s)
	pat := s.Patterns[idx].Clone()
	s.Patterns[idx] = pat
	s.Transpose = p.Transpose
	s.grid = gridHints{Bass: p.Bass, HasProg: true, Prog: p.Progression}
	for i, cs := range p.ChordSteps {
		s.grid.Push[i] = cs.On && cs.Push
	}
	for r := 0; r < pat.Rows; r++ {
		for ch := ChanKick; ch <= ChanChords; ch++ {
			pat.Cells[r][ch] = EmptyCell()
		}
	}
	drum := func(r, ch int, typ string, vol int8) {
		pat.Cells[r][ch] = Cell{Note: 60, Instr: ids[typ], Vol: vol}
	}
	for r := 0; r < pat.Rows; r++ {
		step, bar := r%gridSteps, (r/gridSteps)%BarsPerLoop
		if p.Kick[step] {
			drum(r, ChanKick, TypeKick, VolMax)
		}
		if p.Snare[step] {
			drum(r, ChanSnare, TypeSnare, VolMax)
		}
		if p.Hat[step] {
			drum(r, ChanHat, TypeHat, hatVolume(step))
		}
		if bs := p.Bass[step]; bs.On {
			note := 36 + bs.noteOffset(p.ChordAt(bar, step))
			cell := NoteCell(int16(note), ids[TypeBass])
			if bs.Slide {
				if prev, ok := slidePrev(p, bar, step); ok {
					cell.Fx, cell.FxParam = '3', slideSpeed(s, pat, r, float64(note-prev), ids[TypeBass])
				}
			}
			pat.Cells[r][ChanBass] = cell
		}
		if cs := p.ChordSteps[step]; cs.On {
			cell := ChordCell(p.stepChord(bar, step), ids[TypeChords])
			if cs.Strum > 0 {
				cell.Fx, cell.FxParam = 'S', uint8(cs.Strum)
			}
			pat.Cells[r][ChanChords] = cell
		}
	}
	for r := 0; r < pat.Rows; r++ {
		step := r % gridSteps
		// The note before a slide step is held up to it (no NoteOff), so
		// that the slide has a note to start from.
		if p.Bass[step].On && !p.Bass[(step+nextBass(p, step))%gridSteps].Slide {
			gate := 1
			for j := step + 1; j < gridSteps && j-step < 4 && !p.Bass[j].On; j++ {
				gate++
			}
			putNoteOff(pat, (r+gate)%pat.Rows, ChanBass)
		}
		if cs := p.ChordSteps[step]; cs.On {
			putNoteOff(pat, (r+cs.Length)%pat.Rows, ChanChords)
		}
	}
	s.snapStep0()
}

// nextBass returns the distance in steps (1..16, wrapping into the next bar)
// to the next active bass step after step, or 16 when step is the only one.
func nextBass(p Pattern, step int) int {
	for d := 1; d < gridSteps; d++ {
		if p.Bass[(step+d)%gridSteps].On {
			return d
		}
	}
	return gridSteps
}

// slidePrev returns the note (MIDI) of the bass step before step in the loop,
// in the bar it sounds in. ok is false when there is no bass step.
func slidePrev(p Pattern, bar, step int) (note int, ok bool) {
	for d := 1; d <= gridSteps; d++ {
		ps := ((step-d)%gridSteps + gridSteps) % gridSteps
		if !p.Bass[ps].On {
			continue
		}
		pbar := bar
		if ps >= step {
			pbar = (bar + BarsPerLoop - 1) % BarsPerLoop
		}
		return 36 + p.Bass[ps].noteOffset(p.ChordAt(pbar, ps)), true
	}
	return 0, false
}

// slideSpeed is the 3xx parameter that glides delta semitones in about the
// bass instrument's glide time. The tracker moves the pitch by param/32
// semitones per tick, and a 3xx acts on the ticks of its own row only, so the
// slide is at most one row long (speed-1 ticks) and, if the interval is too
// large for the time asked for, gets as fast as it must to arrive.
func slideSpeed(s *Song, pat *TrackPattern, row int, delta float64, bassID uint8) uint8 {
	ms := 80.0
	if in := s.Instrument(int(bassID)); in != nil {
		if v, ok := in.Params["glidetime"]; ok {
			ms = v
		}
	}
	swing := s.Swing
	if s.RowsPerBeat%2 == 1 {
		swing = 0
	}
	tick := rowDuration(s.BPM, s.RowsPerBeat, row, pat.Rows, swing, s.SwingGrid) / DefaultSpeed / SampleRate
	d := math.Abs(delta) * 32
	n := int(math.Round(ms / 1000 / tick))
	n = max(n, int(math.Ceil(d/255)))
	n = max(1, min(n, DefaultSpeed-1))
	return uint8(clamp(math.Ceil(d/float64(n)), 1, 255))
}

func putNoteOff(pat *TrackPattern, row, ch int) {
	if pat.Cells[row][ch].IsEmpty() {
		pat.Cells[row][ch] = Cell{Note: NoteOff, Vol: VolNone}
	}
}

// gridProgression refreshes the cached progression from chord cells that sit
// on the first row of a bar and differ from the cache (an edit made through
// the tracker rather than through the grid). When the song carries the
// progression it was written with (grid hints, saved in the .filo file), that
// is the starting point instead of the cache, and a first-row chord that is
// still the one seen at the last write or edit is a step chord, not an edit.
func gridProgression(s *Song, cache [BarsPerLoop]theory.Chord) [BarsPerLoop]theory.Chord {
	if len(s.Channels) <= ChanChords || len(s.Order) == 0 {
		return cache
	}
	pat := s.Patterns[gridPatternIndex(s)]
	out := cache
	if s.grid.HasProg {
		out = s.grid.Prog
	}
	for b := 0; b < BarsPerLoop; b++ {
		r := b * gridSteps
		if r >= pat.Rows {
			break
		}
		c := pat.Cells[r][ChanChords]
		if c.HasChord() && c.Chord != out[b] && c.Chord != out[(b+1)%BarsPerLoop] && c.Chord != s.grid.Step0[b] {
			out[b] = c.Chord
		}
	}
	return out
}

// syncGridHints keeps the hints of a song that has them in step with the
// progression and cells just published.
func syncGridHints(s *Song, prog [BarsPerLoop]theory.Chord) {
	if s.grid.HasProg {
		s.grid.Prog = prog
		s.snapStep0()
	}
}

// gridPattern reads the grid view of s; prog is the progression to fall
// back on where the song does not pin a bar's chord down.
//
// The rhythm (On, Length, Strum) is read from bar 1. In each bar, a chord cell
// on a trigger that differs from that bar's chord is a step chord of that bar
// (Pattern.StepChords); one that equals the next bar's chord and is marked in
// the hints is a push. Tracker notes are absolute, so chord-following bass
// steps (BassStep.Degree) are kept as markers in the hints. A marker is kept
// only while the note on that step still equals what it resolves to against
// the chord sounding at that step; otherwise (the song was edited in the
// tracker) the step reads back as a fixed interval.
func gridPattern(s *Song, prog [BarsPerLoop]theory.Chord) Pattern {
	p := Pattern{Progression: prog, Transpose: s.Transpose}
	if len(s.Channels) <= ChanChords || len(s.Order) == 0 {
		return p
	}
	pat := s.Patterns[gridPatternIndex(s)]
	for step := 0; step < gridSteps && step < pat.Rows; step++ {
		row := pat.Cells[step]
		p.Kick[step] = row[ChanKick].Triggers()
		p.Snare[step] = row[ChanSnare].Triggers()
		p.Hat[step] = row[ChanHat].Triggers()
		if c := row[ChanChords]; c.Triggers() {
			cs := ChordStep{On: true, Length: pat.Rows}
			for d := 1; d <= pat.Rows; d++ {
				if !pat.Cells[(step+d)%pat.Rows][ChanChords].IsEmpty() {
					cs.Length = d
					break
				}
			}
			cs.Length = int(clamp(float64(cs.Length), 1, MaxChordLength))
			for bar := 0; bar < BarsPerLoop && bar*gridSteps+step < pat.Rows; bar++ {
				bc := pat.Cells[bar*gridSteps+step][ChanChords]
				switch {
				case !bc.Triggers() || !bc.HasChord():
				case s.grid.Push[step] && bc.Chord == prog[(bar+1)%BarsPerLoop]:
					cs.Push = true
				case bc.Chord == prog[bar]:
				default:
					p.StepChords[bar][step] = bc.Chord
				}
			}
			if c.Fx == 'S' {
				cs.Strum = int(clamp(float64(c.FxParam), 0, MaxStrumMs))
			}
			p.ChordSteps[step] = cs
		}
	}
	for step := 0; step < gridSteps && step < pat.Rows; step++ {
		if c := pat.Cells[step][ChanBass]; c.Triggers() && !c.HasChord() {
			chord := p.ChordAt(0, step)
			base := 36 + theory.PitchClass(chord.BassPC())
			slide := c.Fx == '3' && c.FxParam != 0
			p.Bass[step] = BassStep{On: true, Semitone: int(c.Note) - base, Slide: slide}
			if m := s.grid.Bass[step]; m.On && m.Degree != 0 && 36+m.noteOffset(chord) == int(c.Note) {
				m.Slide = slide
				p.Bass[step] = m
			}
		}
	}
	p.sanitize()
	return p
}
