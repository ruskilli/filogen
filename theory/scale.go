package theory

// Scale is a chord-scale: a scale rooted on a chord, remembering which of its
// notes are chord tones, tensions or avoid notes for that chord.
type Scale struct {
	Name      string
	Root      int
	Intervals [8]int // semitones above Root, ascending
	Count     int
	chordMask uint16 // pitch classes (bit n = pc n) that are chord tones
	avoidMask uint16 // pitch classes that are avoid notes
}

// Role classifies a pitch class against a Scale.
type Role int

// Note roles.
const (
	Outside   Role = iota // not in the scale
	ChordTone             // a tone of the chord
	Tension               // in the scale, not a chord tone, safe to use
	Avoid                 // in the scale but a semitone above a chord tone
)

var scaleDefs = map[string][]int{
	"ionian":           {0, 2, 4, 5, 7, 9, 11},
	"dorian":           {0, 2, 3, 5, 7, 9, 10},
	"phrygian":         {0, 1, 3, 5, 7, 8, 10},
	"lydian":           {0, 2, 4, 6, 7, 9, 11},
	"mixolydian":       {0, 2, 4, 5, 7, 9, 10},
	"aeolian":          {0, 2, 3, 5, 7, 8, 10},
	"locrian":          {0, 1, 3, 5, 6, 8, 10},
	"melodic minor":    {0, 2, 3, 5, 7, 9, 11},
	"whole tone":       {0, 2, 4, 6, 8, 10},
	"half-whole":       {0, 1, 3, 4, 6, 7, 9, 10},
	"whole-half":       {0, 2, 3, 5, 6, 8, 9, 11},
	"lydian dominant":  {0, 2, 4, 6, 7, 9, 10},
	"lydian augmented": {0, 2, 4, 6, 8, 9, 11},
	"altered":          {0, 1, 3, 4, 6, 8, 10},

	"harmonic minor":    {0, 2, 3, 5, 7, 8, 11},
	"harmonic major":    {0, 2, 4, 5, 7, 8, 11},
	"mixolydian b13":    {0, 2, 4, 5, 7, 8, 10},
	"dorian #4":         {0, 2, 3, 6, 7, 9, 10},
	"locrian natural 2": {0, 2, 3, 5, 6, 8, 10},
}

// ChordScale returns a sensible scale for improvising over c:
// major 7th -> ionian (lydian with #11, lydian augmented with #5), dominant ->
// mixolydian (lydian dominant #11, whole tone #5/b5, half-whole b9/#9, altered
// with both), minor -> dorian (aeolian with b13, phrygian with b9, melodic
// minor for m-maj7), m7b5 -> locrian, diminished 7 -> whole-half, sus ->
// mixolydian, plain major -> ionian. Chords with alterations the plain mapping
// cannot hold (m7#11, m9b5, 7b13, maj7b13, mMaj7#5 ...) get a matching mode
// such as "dorian #4" or "harmonic minor". The result always contains every
// chord tone: if the named scale would miss one, it is rebuilt from the chord
// tones plus the scale notes that are not a semitone from any chord tone, and
// named "<name> (adjusted)".
func ChordScale(c Chord) Scale {
	c = c.Sanitized()
	var has [12]bool
	for i := 0; i < c.Count; i++ {
		has[c.Intervals[i]%12] = true
	}
	name := scaleName(has)
	iv := scaleDefs[name]
	var chordPCs uint16
	for i := 0; i < c.Count; i++ {
		chordPCs |= 1 << (c.Intervals[i] % 12)
	}
	if adj, ok := adjustScale(iv, chordPCs); ok {
		iv = adj
		name += " (adjusted)"
	}
	s := Scale{Name: name, Root: c.Root}
	s.Count = copy(s.Intervals[:], iv)
	for i := 0; i < c.Count; i++ {
		s.chordMask |= 1 << PitchClass(c.Root+c.Intervals[i])
	}
	for _, d := range iv {
		pc := PitchClass(c.Root + d)
		if s.chordMask&(1<<pc) != 0 {
			continue
		}
		below := PitchClass(pc - 1)
		if s.chordMask&(1<<below) == 0 {
			continue
		}
		if name == "dorian" && d == 9 { // natural 13th over minor is a colour, not a clash
			continue
		}
		s.avoidMask |= 1 << pc
	}
	return s
}

// adjustScale returns a replacement for iv when it lacks a tone in chordPCs
// (bit n = interval n above the root). The replacement holds the chord tones
// and the notes of iv that are not a semitone from a chord tone, ascending and
// capped at 8 notes.
func adjustScale(iv []int, chordPCs uint16) ([]int, bool) {
	var have uint16
	for _, d := range iv {
		have |= 1 << (d % 12)
	}
	if chordPCs&^have == 0 {
		return nil, false
	}
	keep := chordPCs
	for _, d := range iv {
		d %= 12
		if chordPCs&(1<<((d+1)%12)) == 0 && chordPCs&(1<<((d+11)%12)) == 0 {
			keep |= 1 << d
		}
	}
	var out []int
	for d := 0; d < 12 && len(out) < len(Scale{}.Intervals); d++ {
		if keep&(1<<d) != 0 {
			out = append(out, d)
		}
	}
	return out, true
}

func scaleName(has [12]bool) string {
	switch {
	case !has[3] && !has[4]: // sus, power chord, or bare root
		if has[11] {
			return "ionian"
		}
		if has[5] || has[2] || has[10] {
			return "mixolydian"
		}
		return "ionian"
	case has[3] && !has[4]:
		switch {
		case has[6] && has[11]:
			return "melodic minor" // adjusted for the b5
		case has[6] && has[9] && !has[7]:
			return "whole-half"
		case has[6] && has[7]:
			return "dorian #4" // #11 over a perfect 5th
		case has[6] && has[2]:
			return "locrian natural 2"
		case has[6]:
			return "locrian"
		case has[11] && has[8]:
			return "harmonic minor"
		case has[11]:
			return "melodic minor"
		case has[1]:
			return "phrygian"
		case has[8]:
			return "aeolian"
		case has[9] || has[10] || has[2] || has[5]:
			return "dorian"
		}
		return "aeolian"
	case has[10]: // dominant
		switch {
		case (has[1] || has[3]) && has[8]:
			return "altered"
		case has[1] || has[3]:
			return "half-whole"
		case has[8] && has[7] && !has[9]:
			return "mixolydian b13"
		case has[8]:
			return "whole tone"
		case has[6] && !has[7] && !has[2] && !has[9]:
			return "whole tone"
		case has[6]:
			return "lydian dominant"
		}
		return "mixolydian"
	case has[11]:
		switch {
		case has[8] && has[7]:
			return "harmonic major"
		case has[8]:
			return "lydian augmented"
		case has[6]:
			return "lydian"
		}
		return "ionian"
	case has[8]:
		return "whole tone"
	case has[6]:
		return "lydian"
	}
	return "ionian"
}

// Tones returns the scale's pitch classes, starting from the root.
func (s Scale) Tones() []int {
	out := make([]int, s.Count)
	for i := range out {
		out[i] = PitchClass(s.Root + s.Intervals[i])
	}
	return out
}

// Role classifies pitch class pc against the scale and its chord.
func (s Scale) Role(pc int) Role {
	bit := uint16(1) << PitchClass(pc)
	switch {
	case s.chordMask&bit != 0:
		return ChordTone
	case s.avoidMask&bit != 0:
		return Avoid
	case s.contains(PitchClass(pc)):
		return Tension
	}
	return Outside
}

func (s Scale) contains(pc int) bool {
	for i := 0; i < s.Count; i++ {
		if PitchClass(s.Root+s.Intervals[i]) == pc {
			return true
		}
	}
	return false
}

// IsChordTone reports whether pc is a tone of the underlying chord.
func (s Scale) IsChordTone(pc int) bool { return s.Role(pc) == ChordTone }

// NotesInRange returns every scale note in [lo, hi] (MIDI), ascending.
func (s Scale) NotesInRange(lo, hi int) []int {
	return notesInRange(lo, hi, s.contains)
}
