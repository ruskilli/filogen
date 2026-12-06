package engine

import "github.com/ruskilli/filogen/theory"

// ChordPresets returns common lo-fi chord symbols for selection in the UI.
// Any symbol accepted by theory.ParseChord can also be used.
func ChordPresets() []string {
	return []string{
		"Dm9", "Dm7", "Dm11", "G13", "G7", "G7sus4", "G7b9",
		"Cmaj9", "Cmaj7", "Cmaj9/E", "Cmaj7/G", "C6/9", "Cadd9", "Csus2",
		"Am7", "Am9", "Am7/G", "A7#5", "A7b9",
		"Fmaj7", "Fmaj9", "Fmaj7#11", "Fsus4",
		"Em7", "E7", "E7#9", "D/F#", "Dm7b5",
		"Bbmaj7", "Bbmaj9", "Ebmaj7", "Abmaj7", "Cdim7", "Caug",
	}
}

// BassStep is one step of the bass track. Semitone is an offset from the
// current chord root.
type BassStep struct {
	On       bool
	Semitone int
}

// ChordStep is one step of the chord rhythm. A trigger plays the bar's chord
// (or the next bar's, when Push is set, for anticipations) and holds it for
// Length steps, then releases. A later trigger always cuts the previous chord.
type ChordStep struct {
	On     bool
	Length int  // hold time in 16th steps, 1..MaxChordLength
	Push   bool // play the next bar's chord instead of this bar's
	Strum  int  // onset delay between successive notes in ms, 0..MaxStrumMs
}

// Chord step limits.
const (
	MaxChordLength = 64
	MaxStrumMs     = 60
)

// Pattern is the complete musical content: a one-bar drum, bass and chord
// rhythm loop plus a four-bar chord progression (one chord per bar).
type Pattern struct {
	Kick, Snare, Hat [StepsPerBar]bool
	Bass             [StepsPerBar]BassStep
	ChordSteps       [StepsPerBar]ChordStep
	Progression      [BarsPerLoop]theory.Chord
	Transpose        int // semitones applied to chords and bass, -12..12
}

// DefaultPattern returns a boom-bap groove over Dm9 - G13 - Cmaj9/E - A7#5
// with a held chord each bar.
func DefaultPattern() Pattern {
	var p Pattern
	for _, s := range []int{0, 6, 10} {
		p.Kick[s] = true
	}
	p.Snare[4], p.Snare[12] = true, true
	for s := 0; s < StepsPerBar; s += 2 {
		p.Hat[s] = true
	}
	for s, semi := range map[int]int{0: 0, 6: 0, 10: 7, 14: 12} {
		p.Bass[s] = BassStep{On: true, Semitone: semi}
	}
	p.ChordSteps[0] = ChordStep{On: true, Length: StepsPerBar}
	for i, sym := range []string{"Dm9", "G13", "Cmaj9/E", "A7#5"} {
		p.Progression[i] = theory.MustParseChord(sym)
	}
	return p
}

func (p *Pattern) sanitize() {
	p.Transpose = int(clamp(float64(p.Transpose), -12, 12))
	for i := range p.Bass {
		p.Bass[i].Semitone = int(clamp(float64(p.Bass[i].Semitone), -12, 24))
	}
	for i := range p.Progression {
		p.Progression[i] = p.Progression[i].Sanitized()
	}
	for i := range p.ChordSteps {
		s := &p.ChordSteps[i]
		s.Length = int(clamp(float64(s.Length), 1, MaxChordLength))
		s.Strum = int(clamp(float64(s.Strum), 0, MaxStrumMs))
	}
}
