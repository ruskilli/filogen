package theory

import (
	"slices"
	"testing"
)

// The mapping documented on ChordScale, one symbol per rule.
func TestChordScaleFollowsDocumentedMapping(t *testing.T) {
	tests := map[string]string{
		// major 7th: ionian, lydian with #11, lydian augmented with #5
		"Cmaj7": "ionian", "Cmaj7#11": "lydian", "Cmaj7#5": "lydian augmented",
		"C": "ionian", "Cadd9": "ionian", "C6": "ionian",
		// dominant: mixolydian; lydian dominant #11; whole tone #5/b5; half-whole b9/#9; altered with both
		"C7": "mixolydian", "C13": "mixolydian", "C7sus4": "mixolydian",
		"C7#11": "lydian dominant", "C7#5": "whole tone", "C7b5": "whole tone",
		"C7b9": "half-whole", "C7#9": "half-whole", "C7#5b9": "altered",
		// minor: dorian; aeolian with b13; phrygian with b9; melodic minor for m-maj7
		"Cm7": "dorian", "Cm6": "dorian", "Cm11": "dorian", "Cm9": "dorian",
		"Cm7b13": "aeolian", "Cm7b9": "phrygian", "CmMaj7": "melodic minor",
		// m7b5 locrian, dim7 whole-half, sus mixolydian, plain major ionian
		"Cm7b5": "locrian", "Cdim7": "whole-half", "Csus4": "mixolydian", "Csus2": "mixolydian",
	}
	for sym, want := range tests {
		if got := ChordScale(MustParseChord(sym)).Name; got != want {
			t.Errorf("%s: scale %q, want %q", sym, got, want)
		}
	}
}

// gapScaleSymbols is every symbol the scale mapper will see in practice.
var gapScaleSymbols = []string{
	"C", "Cm", "Cdim", "Caug", "C+", "C5", "Csus2", "Csus4", "C6", "Cm6", "C69", "Cm69",
	"C7", "C7sus2", "C7sus4", "C9sus4", "C9sus", "C7#5", "C7b5", "C7b9", "C7#9", "C7#11",
	"C7b13", "C7#5b9", "C7#5#9", "C7b5b9", "C7b9#9", "C7b9b13", "C7#9b5", "C9", "C9#11", "C9#5",
	"C9b5", "C11", "C13", "C13b9", "C13#11", "C13#5", "C13b5",
	"Cmaj7", "CmMaj7", "Cmaj9", "Cmaj7#11", "Cmaj7#5", "Cmaj7b5", "Cmaj7b13", "Cmaj13",
	"Cmaj9#5", "Cmaj7/G", "Cadd9", "Cmadd9", "Cm7", "Cm9", "Cm11", "Cm13", "Cm7b5",
	"Cm7b13", "Cm7b9", "Cm7#11", "Cm#11", "Cm9#11", "CmMaj7#5", "CmMaj7b5", "CmMaj7b13", "Cm(maj7)b5",
	"Cdim7", "Cm7b5b9", "Cm9b5", "Cm6#11",
	"Cadd9b9", "C/D", "Dm9/C", "G13/B",
}

// TestChordScaleContainsEveryChordTone reports every chord whose scale does
// not contain all of its tones. Each failure is a bug in scaleName.
func TestChordScaleContainsEveryChordTone(t *testing.T) {
	for _, sym := range gapScaleSymbols {
		c := MustParseChord(sym)
		s := ChordScale(c)
		scale := s.Tones()
		for _, pc := range c.Tones() {
			if !slices.Contains(scale, pc) {
				t.Errorf("%s: scale %q lacks chord tone %s (tones %v, scale %v)",
					sym, s.Name, NoteName(pc), c.Tones(), scale)
			}
		}
	}
}

func TestChordScaleEveryChordToneHasRoleChordTone(t *testing.T) {
	for _, sym := range gapScaleSymbols {
		c := MustParseChord(sym)
		s := ChordScale(c)
		for _, pc := range c.Tones() {
			if r := s.Role(pc); r != ChordTone {
				t.Errorf("%s: chord tone %s has role %v", sym, NoteName(pc), r)
			}
			if !s.IsChordTone(pc) {
				t.Errorf("%s: IsChordTone(%s) false", sym, NoteName(pc))
			}
		}
	}
}

func TestChordScaleRolesPartitionEveryPitchClass(t *testing.T) {
	for _, sym := range []string{"Cmaj7", "Dm9", "G13", "C7b9", "Cm7b5", "Cdim7"} {
		s := ChordScale(MustParseChord(sym))
		for pc := 0; pc < 12; pc++ {
			r := s.Role(pc)
			inScale := slices.Contains(s.Tones(), pc)
			if !inScale && r != Outside {
				t.Errorf("%s: pc %d outside the scale has role %v", sym, pc, r)
			}
			if inScale && r == Outside {
				t.Errorf("%s: pc %d inside the scale has role Outside", sym, pc)
			}
		}
	}
}

func TestChordScaleAvoidNotesAreASemitoneAboveAChordTone(t *testing.T) {
	s := ChordScale(MustParseChord("Cmaj7"))
	if s.Role(5) != Avoid { // F, a semitone above E
		t.Errorf("F over Cmaj7 role %v, want Avoid", s.Role(5))
	}
	if s.Role(2) != Tension { // D, a 9th
		t.Errorf("D over Cmaj7 role %v, want Tension", s.Role(2))
	}
}
