package theory

// DegreeSemitones resolves a chord degree (3, 5 or 7) to a semitone offset
// above the chord root, using the chord's own intervals (the slash bass is
// ignored; degrees are measured from the root).
//
//	3: the chord's third: 3 (minor, dim) or 4 (major, dominant, aug), the 2nd
//	   on sus2; 4 when the chord has none (sus4, power chords).
//	5: 7, else 6 (dim, m7b5, b5), else 8 (aug, 7#5); 7 when the chord has none.
//	7: 11 (maj7), else 10 (7, m7, m7b5), else 9 (dim7 seventh or a 6th
//	   chord's sixth); 12 (the root octave) when the chord has none.
//
// Any other degree returns 0.
func (c Chord) DegreeSemitones(degree int) int {
	has := func(st int) bool {
		for i := 0; i < c.Count && i < MaxChordTones; i++ {
			if c.Intervals[i] == st {
				return true
			}
		}
		return false
	}
	first := func(def int, cands ...int) int {
		for _, st := range cands {
			if has(st) {
				return st
			}
		}
		return def
	}
	switch degree {
	case 3:
		return first(4, 3, 4, 2)
	case 5:
		return first(7, 7, 6, 8)
	case 7:
		return first(12, 11, 10, 9)
	}
	return 0
}
