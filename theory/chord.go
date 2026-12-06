package theory

// MaxChordTones is the largest number of chord tones a Chord carries.
const MaxChordTones = 5

// Chord is a parsed chord symbol. It is a comparable value type.
type Chord struct {
	Symbol    string             // original symbol, for display and saving
	Root      int                // pitch class 0..11
	Intervals [MaxChordTones]int // semitones above the root, ascending, 0..23
	Count     int                // number of valid Intervals (0..5)
	HasBass   bool               // slash chord
	Bass      int                // slash bass pitch class (when HasBass)
}

// String returns the chord symbol.
func (c Chord) String() string { return c.Symbol }

// BassPC returns the pitch class a bass instrument should play: the slash
// bass when present, the root otherwise.
func (c Chord) BassPC() int {
	if c.HasBass {
		return PitchClass(c.Bass)
	}
	return PitchClass(c.Root)
}

// Sanitized returns c with every field forced into its valid range.
func (c Chord) Sanitized() Chord {
	c.Count = max(0, min(c.Count, MaxChordTones))
	c.Root = PitchClass(c.Root)
	c.Bass = PitchClass(c.Bass)
	for i := range c.Intervals {
		c.Intervals[i] = max(0, min(c.Intervals[i], 23))
	}
	return c
}

// Tones returns the chord-tone pitch classes in interval order (root first),
// without duplicates. The slash bass is not included unless it is a chord tone.
func (c Chord) Tones() []int {
	out := make([]int, 0, c.Count)
	for i := 0; i < c.Count; i++ {
		pc := PitchClass(c.Root + c.Intervals[i])
		dup := false
		for _, o := range out {
			dup = dup || o == pc
		}
		if !dup {
			out = append(out, pc)
		}
	}
	return out
}

// HasTone reports whether pitch class pc is a chord tone.
func (c Chord) HasTone(pc int) bool {
	pc = PitchClass(pc)
	for i := 0; i < c.Count; i++ {
		if PitchClass(c.Root+c.Intervals[i]) == pc {
			return true
		}
	}
	return false
}

// NotesInRange returns every MIDI note in [lo, hi] whose pitch class is a
// chord tone, ascending. This is what an arpeggiator walks.
func (c Chord) NotesInRange(lo, hi int) []int {
	var mask [12]bool
	for _, pc := range c.Tones() {
		mask[pc] = true
	}
	return notesInRange(lo, hi, func(pc int) bool { return mask[pc] })
}

func notesInRange(lo, hi int, in func(pc int) bool) []int {
	var out []int
	for n := lo; n <= hi; n++ {
		if in(PitchClass(n)) {
			out = append(out, n)
		}
	}
	return out
}
