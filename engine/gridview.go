package engine

import (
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
//   - Bass: a step is a note cell 36 + pitch class of the bar chord's bass +
//     Semitone. A NoteOff follows after the original gate of up to 4 rows.
//   - Chords: a trigger is a chord cell holding the bar's chord (next bar's
//     when Push), an Sxx cell for Strum and a NoteOff Length rows later.
//
// Pattern values describe bar 1 and are replicated over all four bars (64
// rows) when applied; reading a Pattern back looks at bar 1 only. Songs that
// do not follow this shape are read as well as they can be, and applying a
// Pattern overwrites those five channels of the first pattern.

const gridSteps = StepsPerBar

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
	for _, t := range []string{TypeKick, TypeSnare, TypeHat, TypeBass, TypeChords} {
		ids[t] = gridInstrumentID(s, t)
	}
	idx := gridPatternIndex(s)
	pat := s.Patterns[idx].Clone()
	s.Patterns[idx] = pat
	s.Transpose = p.Transpose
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
			note := 36 + bs.noteOffset(p.Progression[bar])
			pat.Cells[r][ChanBass] = NoteCell(int16(note), ids[TypeBass])
		}
		if cs := p.ChordSteps[step]; cs.On {
			src := bar
			if cs.Push {
				src = (bar + 1) % BarsPerLoop
			}
			cell := ChordCell(p.Progression[src], ids[TypeChords])
			if cs.Strum > 0 {
				cell.Fx, cell.FxParam = 'S', uint8(cs.Strum)
			}
			pat.Cells[r][ChanChords] = cell
		}
	}
	for r := 0; r < pat.Rows; r++ {
		step := r % gridSteps
		if p.Bass[step].On {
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
}

func putNoteOff(pat *TrackPattern, row, ch int) {
	if pat.Cells[row][ch].IsEmpty() {
		pat.Cells[row][ch] = Cell{Note: NoteOff, Vol: VolNone}
	}
}

// gridProgression refreshes the cached progression from chord cells that sit
// on the first row of a bar and differ from the cache (an edit made through
// the tracker rather than through the grid).
func gridProgression(s *Song, cache [BarsPerLoop]theory.Chord) [BarsPerLoop]theory.Chord {
	if len(s.Channels) <= ChanChords || len(s.Order) == 0 {
		return cache
	}
	pat := s.Patterns[gridPatternIndex(s)]
	out := cache
	for b := 0; b < BarsPerLoop; b++ {
		r := b * gridSteps
		if r >= pat.Rows {
			break
		}
		c := pat.Cells[r][ChanChords]
		if c.HasChord() && c.Chord != cache[b] && c.Chord != cache[(b+1)%BarsPerLoop] {
			out[b] = c.Chord
		}
	}
	return out
}

// gridPattern reads the grid view of s; prog is the progression to fall
// back on where the song does not pin a bar's chord down.
//
// Tracker notes are absolute, so chord-following bass steps (BassStep.Degree)
// are kept as markers in bass, the steps last written by SetPattern. A marker
// is kept only while the note on that step still equals what it resolves to
// against the bar-1 chord; otherwise (the song was edited in the tracker or
// loaded from a file) the step reads back as a fixed interval.
func gridPattern(s *Song, prog [BarsPerLoop]theory.Chord, bass [gridSteps]BassStep) Pattern {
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
		if c := row[ChanBass]; c.Triggers() && !c.HasChord() {
			base := 36 + theory.PitchClass(prog[0].BassPC())
			p.Bass[step] = BassStep{On: true, Semitone: int(c.Note) - base}
			if m := bass[step]; m.On && m.Degree != 0 && 36+m.noteOffset(prog[0]) == int(c.Note) {
				p.Bass[step] = m
			}
		}
		if c := row[ChanChords]; c.Triggers() {
			cs := ChordStep{On: true, Length: pat.Rows}
			for d := 1; d <= pat.Rows; d++ {
				if !pat.Cells[(step+d)%pat.Rows][ChanChords].IsEmpty() {
					cs.Length = d
					break
				}
			}
			cs.Length = int(clamp(float64(cs.Length), 1, MaxChordLength))
			cs.Push = c.HasChord() && c.Chord == prog[1] && c.Chord != prog[0]
			if c.Fx == 'S' {
				cs.Strum = int(clamp(float64(c.FxParam), 0, MaxStrumMs))
			}
			p.ChordSteps[step] = cs
		}
	}
	p.sanitize()
	return p
}
