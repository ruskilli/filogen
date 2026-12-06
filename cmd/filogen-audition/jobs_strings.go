package main

import (
	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
)

// Audition jobs for the plucked-string tone generators (guitar, ukulele).

var stringsProgression = []string{"Dm9", "G13", "Cmaj9/E", "A7#5"}

// stringsSong builds a five-bar song of one string instrument on one channel.
// place puts cells into the pattern (row 0..79); a NoteOff at bar five lets
// the last chord release.
func stringsSong(tone string, bpm float64, params map[string]float64, place func(set func(row int, c engine.Cell))) *engine.Song {
	const rows = 5 * engine.DefaultRowsPerBeat * engine.DefaultBeatsPerBar
	in := engine.NewInstrument(1, tone, tone)
	for k, v := range params {
		in.Params[k] = v
	}
	s := &engine.Song{
		Title: tone, BPM: bpm,
		RowsPerBeat: engine.DefaultRowsPerBeat, BeatsPerBar: engine.DefaultBeatsPerBar,
		SwingGrid:   engine.Swing16,
		Channels:    []engine.ChannelSettings{{Name: tone}},
		Instruments: []engine.Instrument{in},
		Patterns:    []*engine.TrackPattern{engine.NewTrackPattern(0, rows, 1)},
		Order:       []int{0},
	}
	place(func(row int, c engine.Cell) { s.Patterns[0].Cells[row][0] = c })
	off := engine.EmptyCell()
	off.Note = engine.NoteOff
	s.Patterns[0].Cells[4*16][0] = off
	return s
}

func renderStringsSong(s *engine.Song) func() [][2]float32 {
	return func() [][2]float32 {
		e := engine.New()
		must(e.SetSong(s))
		e.Play()
		return fadeOut(e.Render(5 * framesPerBar(s.BPM)))
	}
}

// strumCell is a chord cell strummed with Sxx milliseconds between strings.
func strumCell(sym string, ms uint8, vol int8) engine.Cell {
	c := engine.ChordCell(theory.MustParseChord(sym), 1)
	c.Fx, c.FxParam = 'S', ms
	c.Vol = vol
	return c
}

// stringsHeld strums each chord once per bar, down-strokes.
func stringsHeld(tone string, params map[string]float64) func() [][2]float32 {
	p := map[string]float64{"strumdir": 0}
	for k, v := range params {
		p[k] = v
	}
	return renderStringsSong(stringsSong(tone, 80, p, func(set func(int, engine.Cell)) {
		for bar, sym := range stringsProgression {
			set(bar*16, strumCell(sym, 25, engine.VolNone))
		}
	}))
}

// stringsStrum plays a strum on every 8th note with alternating down/up
// strokes (strumdir 0.5), the down-strokes louder.
func stringsStrum(tone string, params map[string]float64) func() [][2]float32 {
	p := map[string]float64{"strumdir": 0.5}
	for k, v := range params {
		p[k] = v
	}
	return renderStringsSong(stringsSong(tone, 92, p, func(set func(int, engine.Cell)) {
		for bar, sym := range stringsProgression {
			for i := 0; i < 8; i++ {
				vol := int8(46)
				if i%2 == 0 {
					vol = engine.VolMax
				}
				set(bar*16+i*2, strumCell(sym, 18, vol))
			}
		}
	}))
}

// stringsFingerpick plays the chord tones of each shape as a single-note
// arpeggio (bass, then the top three strings, in 8ths). The notes ring, so
// release is long.
func stringsFingerpick(tone string, v theory.Voicer, strings int) func() [][2]float32 {
	p := map[string]float64{"release": 1.2, "decay": 4}
	return renderStringsSong(stringsSong(tone, 84, p, func(set func(int, engine.Cell)) {
		var prev *theory.Voicing
		for bar, sym := range stringsProgression {
			vc := v.Voice(theory.MustParseChord(sym), prev, strings)
			prev = &vc
			n := vc.Count
			top := func(k int) int { return max(0, n-k) }
			seq := []int{0, top(3), top(2), top(1), top(2), top(3), top(2), top(1)}
			for i, idx := range seq {
				c := engine.NoteCell(int16(vc.Notes[idx]), 1)
				if i%2 == 0 {
					c.Vol = engine.VolMax
				} else {
					c.Vol = 44
				}
				set(bar*16+i*2, c)
			}
		}
	}))
}

// mixWithChordsString renders the default song for four bars with the chords
// instrument switched to the given string tone.
func mixWithChordsString(tone string) func() [][2]float32 {
	return func() [][2]float32 {
		s := engine.DefaultSong()
		in := s.Instrument(engine.InstChords)
		in.Type, in.Name = tone, tone
		in.Params = engine.NewInstrument(in.ID, tone, tone).Params
		e := engine.New()
		must(e.SetSong(s))
		e.Play()
		return fadeOut(e.Render(4 * framesPerBar(80)))
	}
}

func init() {
	extraJobs = append(extraJobs, []job{
		{"50-tone-guitar.wav", stringsHeld("guitar", nil)},
		{"51-guitar-strum-pattern.wav", stringsStrum("guitar", nil)},
		{"52-guitar-fingerpick.wav", stringsFingerpick("guitar", theory.GuitarVoicer(), 6)},
		{"53-tone-ukulele.wav", stringsHeld("ukulele", nil)},
		{"54-ukulele-strum.wav", stringsStrum("ukulele", nil)},
		{"55-mix-guitar.wav", mixWithChordsString("guitar")},
	}...)
}
