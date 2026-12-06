package main

import "github.com/ruskilli/filogen/engine"

// malletNote is one single-note cell of a melodic mallet audition.
type malletNote struct {
	row  int
	note int16
	vol  int8
}

// noteSong is a five-bar song with one channel of the given tone type playing
// single notes (no chords, no effects), released after four bars.
func noteSong(tone string, params map[string]float64, notes []malletNote) *engine.Song {
	s := toneSong(tone, params)
	p := s.Patterns[0]
	for r := range p.Cells {
		p.Cells[r][0] = engine.EmptyCell()
	}
	for _, n := range notes {
		c := engine.NoteCell(n.note, 1)
		c.Vol = n.vol
		p.Cells[n.row][0] = c
	}
	off := engine.EmptyCell()
	off.Note = engine.NoteOff
	p.Cells[72][0] = off
	return s
}

func noteSolo(tone string, params map[string]float64, notes []malletNote) func() [][2]float32 {
	return func() [][2]float32 {
		e := engine.New()
		must(e.SetSong(noteSong(tone, params, notes)))
		e.Play()
		return fadeOut(e.Render(5 * framesPerBar(80)))
	}
}

// marimbaArp is an up-and-down eighth-note arpeggio of each chord of the
// default progression (Dm9 G13 Cmaj9/E A7#5), accented on the beat.
func marimbaArp() []malletNote {
	bars := [4][8]int16{
		{50, 53, 57, 60, 64, 60, 57, 53}, // Dm9
		{55, 59, 62, 65, 64, 65, 62, 59}, // G13
		{52, 55, 59, 62, 67, 62, 59, 55}, // Cmaj9/E
		{57, 61, 65, 67, 69, 67, 65, 61}, // A7#5
	}
	var out []malletNote
	for b, notes := range bars {
		for i, n := range notes {
			vol := int8(44)
			if i%2 == 0 {
				vol = 56
			}
			if i == 0 {
				vol = 62
			}
			out = append(out, malletNote{b*16 + i*2, n, vol})
		}
	}
	return out
}

// glockMelody is a sparse line of single notes, the "dreamy fills" use. It is
// written an octave or two lower than it sounds (the default octave is +2).
func glockMelody() []malletNote {
	return []malletNote{
		{0, 69, 50}, {7, 72, 40}, {12, 74, 44},
		{16, 71, 48}, {22, 74, 40}, {28, 77, 52},
		{32, 76, 46}, {38, 71, 38}, {44, 67, 44},
		{48, 73, 50}, {53, 77, 42}, {58, 72, 38},
	}
}

func init() {
	extraJobs = append(extraJobs, []job{
		{"56-tone-marimba.wav", toneSolo("marimba", nil)},
		{"57-marimba-arp.wav", noteSolo("marimba", map[string]float64{"release": 0.9}, marimbaArp())},
		{"58-tone-xylophone.wav", toneSolo("xylophone", nil)},
		{"59-tone-vibes.wav", toneSolo("vibes", map[string]float64{"motor": 5.5, "depth": 0.5, "pedal": 0.6})},
		{"60-tone-glockenspiel.wav", noteSolo("glockenspiel", map[string]float64{"release": 1.5}, glockMelody())},
		{"61-tone-kalimba.wav", toneSolo("kalimba", nil)},
		{"62-mix-vibes.wav", mixWithChordsTone("vibes")},
	}...)
}
