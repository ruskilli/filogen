package theory

import (
	"slices"
	"testing"
)

func TestParseChordTable(t *testing.T) {
	tests := []struct {
		sym  string
		root int
		iv   []int
		bass int // -1 for none
	}{
		{"C", 0, []int{0, 4, 7}, -1},
		{"Cm", 0, []int{0, 3, 7}, -1},
		{"Cdim", 0, []int{0, 3, 6}, -1},
		{"Caug", 0, []int{0, 4, 8}, -1},
		{"C+", 0, []int{0, 4, 8}, -1},
		{"Csus4", 0, []int{0, 5, 7}, -1},
		{"Csus2", 0, []int{0, 2, 7}, -1},
		{"C7sus4", 0, []int{0, 5, 7, 10}, -1},
		{"C9sus4", 0, []int{0, 5, 7, 10, 14}, -1},
		{"C6", 0, []int{0, 4, 7, 9}, -1},
		{"Cm6", 0, []int{0, 3, 7, 9}, -1},
		{"C6/9", 0, []int{0, 4, 7, 9, 14}, -1},
		{"C7", 0, []int{0, 4, 7, 10}, -1},
		{"Cmaj7", 0, []int{0, 4, 7, 11}, -1},
		{"CM7", 0, []int{0, 4, 7, 11}, -1},
		{"CΔ7", 0, []int{0, 4, 7, 11}, -1},
		{"CΔ", 0, []int{0, 4, 7, 11}, -1},
		{"Cm7", 0, []int{0, 3, 7, 10}, -1},
		{"C-7", 0, []int{0, 3, 7, 10}, -1},
		{"Cmin7", 0, []int{0, 3, 7, 10}, -1},
		{"CmMaj7", 0, []int{0, 3, 7, 11}, -1},
		{"Cm7b5", 0, []int{0, 3, 6, 10}, -1},
		{"Cø", 0, []int{0, 3, 6, 10}, -1},
		{"Cdim7", 0, []int{0, 3, 6, 9}, -1},
		{"C°7", 0, []int{0, 3, 6, 9}, -1},
		{"C9", 0, []int{0, 4, 7, 10, 14}, -1},
		{"Cmaj9", 0, []int{0, 4, 7, 11, 14}, -1},
		{"Cm9", 0, []int{0, 3, 7, 10, 14}, -1},
		{"Cadd9", 0, []int{0, 4, 7, 14}, -1},
		{"Cmadd9", 0, []int{0, 3, 7, 14}, -1},
		{"C7#5", 0, []int{0, 4, 8, 10}, -1},
		{"C+7", 0, []int{0, 4, 8, 10}, -1},
		{"Caug7", 0, []int{0, 4, 8, 10}, -1},
		{"F7#5", 5, []int{0, 4, 8, 10}, -1},
		{"C7b5", 0, []int{0, 4, 6, 10}, -1},
		{"C7b9", 0, []int{0, 4, 7, 10, 13}, -1},
		{"C7#9", 0, []int{0, 4, 7, 10, 15}, -1},
		{"Cmaj7#5", 0, []int{0, 4, 8, 11}, -1},
		{"Cmaj7#11", 0, []int{0, 4, 7, 11, 18}, -1},
		{"C11", 0, []int{0, 7, 10, 14, 17}, -1},
		{"Cm11", 0, []int{0, 3, 10, 14, 17}, -1},
		{"C13", 0, []int{0, 4, 10, 14, 21}, -1},
		{"Cmaj13", 0, []int{0, 4, 11, 14, 21}, -1},
		{"C13b9", 0, []int{0, 4, 10, 13, 21}, -1},
		{"C13#11", 0, []int{0, 4, 10, 18, 21}, -1},
		{"Bb7", 10, []int{0, 4, 7, 10}, -1},
		{"F#m7", 6, []int{0, 3, 7, 10}, -1},
		{"E♭maj7", 3, []int{0, 4, 7, 11}, -1},
		{"C♯m", 1, []int{0, 3, 7}, -1},
		{"Db9", 1, []int{0, 4, 7, 10, 14}, -1},
		{"C7(b9)", 0, []int{0, 4, 7, 10, 13}, -1},
		{"Cmaj7/G", 0, []int{0, 4, 7, 11}, 7},
		{"Am/E", 9, []int{0, 3, 7}, 4},
		{"D/F#", 2, []int{0, 4, 7}, 6},
		{"C/D", 0, []int{0, 4, 7}, 2},
		{"C6/9/E", 0, []int{0, 4, 7, 9, 14}, 4},
	}
	for _, tc := range tests {
		c, err := ParseChord(tc.sym)
		if err != nil {
			t.Errorf("%s: %v", tc.sym, err)
			continue
		}
		if c.Symbol != tc.sym || c.Root != tc.root {
			t.Errorf("%s: symbol %q root %d, want root %d", tc.sym, c.Symbol, c.Root, tc.root)
		}
		if got := c.Intervals[:c.Count]; !slices.Equal(got, tc.iv) {
			t.Errorf("%s: intervals %v, want %v", tc.sym, got, tc.iv)
		}
		if tc.bass < 0 && c.HasBass || tc.bass >= 0 && (!c.HasBass || c.Bass != tc.bass) {
			t.Errorf("%s: bass %v/%d, want %d", tc.sym, c.HasBass, c.Bass, tc.bass)
		}
		if c.String() != tc.sym {
			t.Errorf("%s: String() = %q", tc.sym, c.String())
		}
	}
}

func TestParseChordErrors(t *testing.T) {
	tests := map[string]string{
		"":       "empty chord symbol",
		"Cxyz":   `unknown chord quality "xyz" in "Cxyz"`,
		"H7":     `invalid root note in "H7"`,
		"C/H":    `invalid bass note "H" in "C/H"`,
		"Cm7/":   `invalid bass note "" in "Cm7/"`,
		"Cmaj77": `unknown chord quality "maj77" in "Cmaj77"`,
	}
	for sym, want := range tests {
		_, err := ParseChord(sym)
		if err == nil || err.Error() != want {
			t.Errorf("%q: error %v, want %q", sym, err, want)
		}
	}
}

func TestBassPCAndTones(t *testing.T) {
	if got := MustParseChord("Cmaj7/G").BassPC(); got != 7 {
		t.Fatalf("slash BassPC = %d", got)
	}
	if got := MustParseChord("Dm9").BassPC(); got != 2 {
		t.Fatalf("BassPC = %d", got)
	}
	if got := MustParseChord("G13").Tones(); !slices.Equal(got, []int{7, 11, 5, 9, 4}) {
		t.Fatalf("G13 tones %v", got)
	}
}

func TestChordNotesInRange(t *testing.T) {
	got := MustParseChord("C").NotesInRange(60, 72)
	if want := []int{60, 64, 67, 72}; !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := MustParseChord("C").NotesInRange(61, 63); len(got) != 0 {
		t.Fatalf("expected empty, got %v", got)
	}
}

func TestVoicingBasics(t *testing.T) {
	for _, sym := range []string{"Cmaj9", "C13", "Cdim7", "F7#5", "Cmaj7/G", "D/F#", "C/D", "Bb7b9", "C"} {
		c := MustParseChord(sym)
		v := VoiceChord(c, nil)
		up := v.Upper()
		if len(up) != c.Count || len(up) > 5 {
			t.Errorf("%s: %d upper notes", sym, len(up))
		}
		if !slices.IsSorted(v.All()) {
			t.Errorf("%s: not ascending %v", sym, v.All())
		}
		if up[0] < 48 || up[len(up)-1] > 76 {
			t.Errorf("%s: upper %v out of register", sym, up)
		}
		if c.HasBass {
			if !v.HasBass || v.Notes[0]%12 != c.Bass || v.Notes[0] >= up[0] {
				t.Errorf("%s: slash bass %v wrong", sym, v.All())
			}
		}
		for _, n := range up {
			if !c.HasTone(n) {
				t.Errorf("%s: note %d is not a chord tone", sym, n)
			}
		}
	}
}

func TestVoiceLeadingKeepsMovementSmall(t *testing.T) {
	prog := []Chord{MustParseChord("Dm9"), MustParseChord("G13"), MustParseChord("Cmaj9/E"), MustParseChord("A7#5")}
	v := make([]Voicing, 4)
	VoiceLoop(v, prog)
	for i := range v {
		a, b := v[i].Upper(), v[(i+1)%4].Upper()
		if d := nearestDistance(a, b) + nearestDistance(b, a); d > 20 {
			t.Errorf("chord %d -> %d moves %v semitones: %v -> %v", i, (i+1)%4, d, a, b)
		}
	}
	again := make([]Voicing, 4)
	VoiceLoop(again, prog)
	if v[0] != again[0] || v[3] != again[3] {
		t.Fatal("voicing not deterministic")
	}
}

func TestVoiceLeadingCommonTonesStay(t *testing.T) {
	a := VoiceChord(MustParseChord("Cmaj7"), nil)
	b := VoiceChord(MustParseChord("Am7"), &a)
	// Am7 shares C, E, G with Cmaj7; only B -> A should move.
	if d := nearestDistance(b.Upper(), a.Upper()); d > 2 {
		t.Fatalf("Cmaj7 -> Am7 moved %v: %v -> %v", d, a.All(), b.All())
	}
}
