package engine

import "github.com/ruskilli/filogen/theory"

// ChordPresets returns common lo-fi chord symbols in chromatic order for
// selection in the UI; the list lives in theory.CommonChordSymbols.
func ChordPresets() []string { return theory.CommonChordSymbols() }

// BassStep is one step of the bass track. Semitone is an offset from the
// current chord's bass note (the root, or the slash bass).
//
// Degree is optional. When it is 3, 5 or 7 the step follows the chord: it
// plays the bar chord's own third, fifth or seventh (theory.Chord.
// DegreeSemitones, measured from the chord root) plus Semitone, which then
// only shifts the octave (-12, 0 or 12). Degree 0 is a plain fixed interval.
type BassStep struct {
	On       bool
	Semitone int
	Degree   int
	// Slide makes the step glide from the previous bass note (the 303
	// "slide" flag), whatever the instrument's glide setting. It is written
	// as a 3xx tone portamento on the step's cell, see applyGridPattern.
	Slide bool
}

// noteOffset returns the note of s above 36 for the bar chord c.
func (s BassStep) noteOffset(c theory.Chord) int {
	if s.Degree != 0 {
		return theory.PitchClass(c.Root) + c.DegreeSemitones(s.Degree) + s.Semitone
	}
	return theory.PitchClass(c.BassPC()) + s.Semitone
}

// ChordStep is one step of the chord rhythm. A trigger plays the bar's chord
// (or the next bar's, when Push is set, for anticipations) and holds it for
// Length steps, then releases. A later trigger always cuts the previous chord.
//
// The rhythm (On, Length, Push, Strum) is shared by all bars. Which chord a
// trigger plays is per bar: Pattern.StepChords may give the step its own chord
// in a bar (in place of the bar's chord and of a push). Several active steps
// with their own chords give several chords in one bar, and bars may differ
// ("Cmaj7 | Dm7 G7 | Em7 | Am7"). The chord that sounds at a step is resolved
// in one place, Pattern.stepChord, which is also where a planned per-step
// chromatic shift (planing) will be applied.
type ChordStep struct {
	On     bool
	Length int  // hold time in 16th steps, 1..MaxChordLength
	Push   bool // play the next bar's chord instead of this bar's
	Strum  int  // onset delay between successive notes in ms, 0..MaxStrumMs
}

// stepChord returns the chord played by the active step in bar.
func (p *Pattern) stepChord(bar, step int) theory.Chord {
	switch own := p.StepChords[bar][step]; {
	case own.Symbol != "":
		return own
	case p.ChordSteps[step].Push:
		return p.Progression[(bar+1)%BarsPerLoop]
	}
	return p.Progression[bar]
}

// StepChord returns the own chord of step in bar, and whether it has one. A
// step that is off has none.
func (p *Pattern) StepChord(bar, step int) (theory.Chord, bool) {
	c := p.StepChords[bar][step]
	return c, p.ChordSteps[step].On && c.Symbol != ""
}

// SetStepChord gives step its own chord in bar only (a zero chord clears it).
// A push step loses its push: a chord and a push exclude each other.
func (p *Pattern) SetStepChord(bar, step int, c theory.Chord) {
	p.StepChords[bar][step] = c
	if c.Symbol != "" {
		p.ChordSteps[step].Push = false
	}
}

// SetStepChordAllBars gives step the same own chord in every bar.
func (p *Pattern) SetStepChordAllBars(step int, c theory.Chord) {
	for bar := range p.StepChords {
		p.SetStepChord(bar, step, c)
	}
}

// ChordAt returns the chord sounding at step of bar: that of the latest
// active chord step at or before step, else the bar's chord. Bass steps
// resolve their interval or degree against it.
func (p *Pattern) ChordAt(bar, step int) theory.Chord {
	bar = ((bar % BarsPerLoop) + BarsPerLoop) % BarsPerLoop
	for j := min(step, StepsPerBar-1); j >= 0; j-- {
		if p.ChordSteps[j].On {
			return p.stepChord(bar, j)
		}
	}
	return p.Progression[bar]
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
	// StepChords are the own chords of chord steps per bar and step; the
	// zero chord means "the bar's chord" (see ChordStep).
	StepChords  [BarsPerLoop][StepsPerBar]theory.Chord
	Progression [BarsPerLoop]theory.Chord
	Transpose   int // semitones applied to chords and bass, -12..12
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
		b := &p.Bass[i]
		b.Semitone = int(clamp(float64(b.Semitone), -12, 24))
		if b.Degree != 3 && b.Degree != 5 && b.Degree != 7 {
			b.Degree = 0
		}
	}
	for i := range p.Progression {
		p.Progression[i] = p.Progression[i].Sanitized()
	}
	for i := range p.ChordSteps {
		s := &p.ChordSteps[i]
		s.Length = int(clamp(float64(s.Length), 1, MaxChordLength))
		s.Strum = int(clamp(float64(s.Strum), 0, MaxStrumMs))
		for bar := range p.StepChords {
			c := &p.StepChords[bar][i]
			if s.On && c.Symbol != "" {
				*c, s.Push = c.Sanitized(), false
			} else {
				*c = theory.Chord{}
			}
		}
	}
}
