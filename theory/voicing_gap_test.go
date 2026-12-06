package theory

import (
	"slices"
	"testing"
)

// gapVoicingSymbols is every symbol family the voicer must handle: presets,
// alterations, 11ths/13ths, sus chords, and slash chords with inside and
// outside basses.
var gapVoicingSymbols = []string{
	"C", "Cm", "Cdim", "Caug", "Csus2", "Csus4", "C5", "C7sus4", "C9sus4",
	"C6", "Cm6", "C6/9", "C7", "Cmaj7", "Cm7", "Cm7b5", "Cdim7", "C9", "Cmaj9", "Cm9",
	"Cadd9", "C7#5", "C7b9", "C7#9", "C7#11", "C7b9#5", "C11", "Cm11", "C13", "Cmaj13",
	"C13b9", "C13#11", "C7b9#9", "Cmaj7#11", "Cmaj7/G", "C/D", "C/E", "C/Bb", "Dm9/C",
	"D/F#", "Am7/G", "G13/B", "Cmaj9/E", "C6/9/E", "Bb7b9", "F#m7b5", "E♭maj7",
	"Dm9", "G13", "A7#5", "Fmaj7#11", "E7#9", "Cdim/Eb",
}

func gapVoicingCases(t *testing.T) []Chord {
	t.Helper()
	var out []Chord
	for _, sym := range gapVoicingSymbols {
		out = append(out, MustParseChord(sym))
	}
	return out
}

func gapSortedNotes(n []int) []int {
	out := slices.Clone(n)
	slices.Sort(out)
	return out
}

func TestVoicingUpperStructureMatchesChordTones(t *testing.T) {
	for _, c := range gapVoicingCases(t) {
		for _, prev := range []*Voicing{nil, ptrVoicing(VoiceChord(MustParseChord("Dm7"), nil))} {
			v := VoiceChord(c, prev)
			up := v.Upper()
			if len(up) != c.Count {
				t.Errorf("%s: %d upper notes, want %d", c.Symbol, len(up), c.Count)
				continue
			}
			if !slices.IsSorted(up) {
				t.Errorf("%s: upper notes not ascending: %v", c.Symbol, up)
			}
			if !slices.Equal(gapSortedPCs(pcsOfNotes(up)), gapSortedPCs(c.Tones())) {
				t.Errorf("%s: upper pcs %v do not cover chord tones %v", c.Symbol, pcsOfNotes(up), c.Tones())
			}
			for _, n := range up {
				if !c.HasTone(n) {
					t.Errorf("%s: upper note %d is not a chord tone", c.Symbol, n)
				}
			}
		}
	}
}

func pcsOfNotes(notes []int) []int {
	out := make([]int, len(notes))
	for i, n := range notes {
		out[i] = PitchClass(n)
	}
	return out
}

func ptrVoicing(v Voicing) *Voicing { return &v }

func TestVoicingRangesAndDuplicates(t *testing.T) {
	for _, c := range gapVoicingCases(t) {
		for _, prev := range []*Voicing{nil, ptrVoicing(VoiceChord(MustParseChord("G13"), nil))} {
			v := VoiceChord(c, prev)
			up := v.Upper()
			// The voicer may place the bottom note one octave up (C3..B4).
			if lo := up[0]; lo < upperLow || lo >= upperTop {
				t.Errorf("%s: lowest upper note %d outside C3..B4 (prev=%v)", c.Symbol, lo, prev != nil)
			}
			if hi := up[len(up)-1]; hi > upperTop+7 {
				t.Errorf("%s: highest upper note %d above soft ceiling %d (prev=%v)", c.Symbol, hi, upperTop, prev != nil)
			}
			all := v.All()
			if !slices.Equal(gapSortedNotes(all), uniqueSorted(all)) {
				t.Errorf("%s: duplicate MIDI notes %v", c.Symbol, all)
			}
		}
	}
}

func uniqueSorted(n []int) []int {
	out := slices.Clone(n)
	slices.Sort(out)
	return slices.Compact(out)
}

func TestVoicingSlashBassIsLowestAndNotRepeated(t *testing.T) {
	for _, c := range gapVoicingCases(t) {
		v := VoiceChord(c, nil)
		if !c.HasBass {
			if v.HasBass || v.Count != c.Count {
				t.Errorf("%s: no-bass chord voiced with bass=%v count=%d", c.Symbol, v.HasBass, v.Count)
			}
			continue
		}
		if !v.HasBass || v.Count != c.Count+1 {
			t.Fatalf("%s: HasBass=%v count=%d, want bass plus %d notes", c.Symbol, v.HasBass, v.Count, c.Count)
		}
		bass := v.All()[0]
		if bass != bassBase+c.Bass || PitchClass(bass) != c.Bass {
			t.Errorf("%s: bass note %d, want pc %d in C2..B2", c.Symbol, bass, c.Bass)
		}
		if bass < 36 || bass > 47 {
			t.Errorf("%s: bass note %d outside C2..B2", c.Symbol, bass)
		}
		for _, n := range v.Upper() {
			if n <= bass {
				t.Errorf("%s: upper note %d not above bass %d", c.Symbol, n, bass)
			}
			if n == bass {
				t.Errorf("%s: bass %d doubled in upper structure", c.Symbol, bass)
			}
		}
	}
}

func TestVoicingEmptyChordIsEmpty(t *testing.T) {
	v := VoiceChord(Chord{}, nil)
	if v.Count != 0 || v.HasBass || len(v.All()) != 0 {
		t.Errorf("zero chord voiced as %+v", v)
	}
}

// naiveRootPosition stacks a chord's intervals straight up from its root in
// the register of C4, with no regard for the previous chord.
func naiveRootPosition(c Chord) []int {
	out := make([]int, c.Count)
	for i := 0; i < c.Count; i++ {
		out[i] = 60 + PitchClass(c.Root) + c.Intervals[i]
	}
	return out
}

// loopMovement sums the voice-leading distance over every step of a loop,
// including the step from the last chord back to the first.
func loopMovement(notes [][]int) int {
	total := 0
	for i := range notes {
		a, b := notes[i], notes[(i+1)%len(notes)]
		total += int(nearestDistance(a, b) + nearestDistance(b, a))
	}
	return total
}

func TestVoiceLoopBeatsNaiveRootPositionForIIVIIVI(t *testing.T) {
	// ii - V - I - vi
	prog := []Chord{MustParseChord("Dm7"), MustParseChord("G7"), MustParseChord("Cmaj7"), MustParseChord("Am7")}
	dst := make([]Voicing, len(prog))
	VoiceLoop(dst, prog)

	voiced := make([][]int, len(prog))
	naive := make([][]int, len(prog))
	for i, c := range prog {
		voiced[i] = dst[i].Upper()
		naive[i] = naiveRootPosition(c)
	}
	got, base := loopMovement(voiced), loopMovement(naive)
	if got >= base {
		t.Fatalf("voice-led loop moves %d semitones, naive root position moves %d (voiced %v)", got, base, voiced)
	}
	t.Logf("voice-led %d semitones vs naive root position %d", got, base)
}

func TestVoiceLoopIsDeterministicAndAllocationFree(t *testing.T) {
	prog := []Chord{MustParseChord("Dm9"), MustParseChord("G13"), MustParseChord("Cmaj9/E"), MustParseChord("A7#5")}
	first := make([]Voicing, len(prog))
	VoiceLoop(first, prog)
	for run := 0; run < 5; run++ {
		again := make([]Voicing, len(prog))
		VoiceLoop(again, prog)
		if !slices.Equal(first[0].All(), again[0].All()) {
			t.Fatalf("run %d: loop differs: %v vs %v", run, first[0].All(), again[0].All())
		}
		for i := range first {
			if first[i] != again[i] {
				t.Fatalf("run %d chord %d differs", run, i)
			}
		}
	}
	dst := make([]Voicing, len(prog))
	if allocs := testing.AllocsPerRun(20, func() { VoiceLoop(dst, prog) }); allocs != 0 {
		t.Errorf("VoiceLoop allocates %.1f times per call", allocs)
	}
}

func TestVoiceLoopEmptyProgressionIsNoOp(t *testing.T) {
	VoiceLoop(nil, nil)
	VoiceLoop([]Voicing{}, []Chord{})
}
