package theory

import (
	"slices"
	"testing"
)

func TestChordScaleMapping(t *testing.T) {
	tests := map[string]string{
		"C": "ionian", "Cmaj7": "ionian", "Cmaj9": "ionian", "C6": "ionian", "Cadd9": "ionian",
		"Cmaj7#11": "lydian", "Cmaj7#5": "lydian augmented",
		"Cm7": "dorian", "Cm9": "dorian", "Cm11": "dorian", "Cm6": "dorian",
		"Cm": "aeolian", "CmMaj7": "melodic minor", "Cm7b5": "locrian", "Cdim": "locrian",
		"Cdim7": "whole-half",
		"C7":    "mixolydian", "C9": "mixolydian", "C13": "mixolydian",
		"C7sus4": "mixolydian", "Csus4": "mixolydian", "C9sus4": "mixolydian", "C11": "mixolydian",
		"C7#5": "whole tone", "Caug": "whole tone", "C7b5": "whole tone", "C7#11": "lydian dominant",
		"C7b9": "half-whole", "C7#9": "half-whole",
		"Cmaj7/G": "ionian",
	}
	for sym, want := range tests {
		if got := ChordScale(MustParseChord(sym)).Name; got != want {
			t.Errorf("%s: scale %q, want %q", sym, got, want)
		}
	}
}

func TestScaleRoles(t *testing.T) {
	s := ChordScale(MustParseChord("Cmaj7"))
	want := map[int]Role{0: ChordTone, 4: ChordTone, 7: ChordTone, 11: ChordTone,
		2: Tension, 9: Tension, 5: Avoid, 1: Outside, 6: Outside}
	for pc, r := range want {
		if got := s.Role(pc); got != r {
			t.Errorf("Cmaj7 pc %d: role %v, want %v", pc, got, r)
		}
	}
	if !s.IsChordTone(7) || s.IsChordTone(2) {
		t.Fatal("IsChordTone wrong")
	}
	if d := ChordScale(MustParseChord("Cm7")); d.Role(9) != Tension {
		t.Fatal("dorian natural 13 should be a tension")
	}
}

func TestScaleNotesInRange(t *testing.T) {
	s := ChordScale(MustParseChord("Dm7"))
	got := s.NotesInRange(60, 72)
	if want := []int{60, 62, 64, 65, 67, 69, 71, 72}; !slices.Equal(got, want) {
		t.Fatalf("D dorian 60..72 = %v, want %v", got, want)
	}
	if !slices.Equal(s.Tones(), []int{2, 4, 5, 7, 9, 11, 0}) {
		t.Fatalf("tones %v", s.Tones())
	}
}
