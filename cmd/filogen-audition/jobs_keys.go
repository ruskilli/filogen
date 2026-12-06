package main

import "github.com/ruskilli/filogen/engine"
import "github.com/ruskilli/filogen/theory"

// toneSong is the default progression (Dm9 - G13 - Cmaj9/E - A7#5), one held
// chord per bar, on one channel of the given tone type, plus a NoteOff after
// four bars so the last chord releases inside the fifth bar. It has no
// effects and no other instruments.
func toneSong(tone string, params map[string]float64) *engine.Song {
	const rows = 5 * engine.DefaultRowsPerBeat * engine.DefaultBeatsPerBar
	in := engine.NewInstrument(1, tone, tone)
	for k, v := range params {
		in.Params[k] = v
	}
	s := &engine.Song{
		Title: tone, BPM: 80,
		RowsPerBeat: engine.DefaultRowsPerBeat, BeatsPerBar: engine.DefaultBeatsPerBar,
		SwingGrid:   engine.Swing16,
		Channels:    []engine.ChannelSettings{{Name: tone}},
		Instruments: []engine.Instrument{in},
		Patterns:    []*engine.TrackPattern{engine.NewTrackPattern(0, rows, 1)},
		Order:       []int{0},
	}
	for bar, sym := range []string{"Dm9", "G13", "Cmaj9/E", "A7#5"} {
		s.Patterns[0].Cells[bar*16][0] = engine.ChordCell(theory.MustParseChord(sym), 1)
	}
	off := engine.EmptyCell()
	off.Note = engine.NoteOff
	s.Patterns[0].Cells[64][0] = off
	return s
}

// toneSolo renders toneSong for five bars, dry.
func toneSolo(tone string, params map[string]float64) func() [][2]float32 {
	return func() [][2]float32 {
		e := engine.New()
		must(e.SetSong(toneSong(tone, params)))
		e.Play()
		return fadeOut(e.Render(5 * framesPerBar(80)))
	}
}

// mixWithChordsTone renders the default song for four bars with the chords
// instrument switched to the given tone.
func mixWithChordsTone(tone string) func() [][2]float32 {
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
		{"42-tone-pad.wav", toneSolo("pad", nil)},
		{"43-tone-keys.wav", toneSolo("keys", nil)},
		{"44-tone-epiano.wav", toneSolo("epiano", nil)},
		{"45-tone-epiano-wurli.wav", toneSolo("epiano", map[string]float64{"wurli": 1, "bell": 0.3, "tremolo": 0.4})},
		{"46-tone-harpsichord.wav", toneSolo("harpsichord", nil)},
		{"47-tone-organ.wav", toneSolo("organ", nil)},
		{"48-tone-piano.wav", toneSolo("piano", nil)},
		{"49-mix-epiano.wav", mixWithChordsTone("epiano")},
	}...)
}
