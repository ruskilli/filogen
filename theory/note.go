package theory

var noteNames = [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// PitchClass maps any MIDI note or semitone count to 0..11.
func PitchClass(n int) int { return ((n % 12) + 12) % 12 }

// NoteName returns the sharp-spelled name of a pitch class ("A#").
func NoteName(pc int) string { return noteNames[PitchClass(pc)] }

var letterPC = map[byte]int{'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}

// parseNoteAt reads a note name (A-G plus one optional #, b, sharp or flat
// sign) from the start of s and returns its pitch class and the bytes used.
func parseNoteAt(s string) (pc, n int, ok bool) {
	if s == "" {
		return 0, 0, false
	}
	base, found := letterPC[s[0]]
	if !found {
		return 0, 0, false
	}
	rest := s[1:]
	switch {
	case len(rest) > 0 && rest[0] == '#':
		return PitchClass(base + 1), 2, true
	case len(rest) > 0 && rest[0] == 'b':
		return PitchClass(base - 1), 2, true
	case len(rest) >= 3 && rest[:3] == "♯":
		return PitchClass(base + 1), 1 + 3, true
	case len(rest) >= 3 && rest[:3] == "♭":
		return PitchClass(base - 1), 1 + 3, true
	}
	return base, 1, true
}

// ParseNote parses a bare note name such as "F#" or "Bb" into a pitch class.
func ParseNote(s string) (int, bool) {
	pc, n, ok := parseNoteAt(s)
	if !ok || n != len(s) {
		return 0, false
	}
	return pc, true
}
