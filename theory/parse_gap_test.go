package theory

import (
	"slices"
	"strings"
	"testing"
)

// gapChord is one expected parse: the symbol, its root pitch class, the
// expected intervals (semitones above the root) and the bass pitch class
// (-1 for no slash bass).
type gapChord struct {
	sym  string
	root int
	ivs  []int
	bass int
}

// gapQualities lists every quality the parser documents, with the intervals
// it must produce (13 = b9, 14 = 9, 15 = #9, 17 = 11, 18 = #11, 20 = b13, 21 = 13).
var gapQualities = []struct {
	q   string
	ivs []int
}{
	{"", []int{0, 4, 7}}, {"maj", []int{0, 4, 7}}, {"M", []int{0, 4, 7}},
	{"m", []int{0, 3, 7}}, {"min", []int{0, 3, 7}}, {"-", []int{0, 3, 7}},
	{"dim", []int{0, 3, 6}}, {"o", []int{0, 3, 6}},
	{"aug", []int{0, 4, 8}}, {"+", []int{0, 4, 8}},
	{"5", []int{0, 7}},
	{"sus", []int{0, 5, 7}}, {"sus4", []int{0, 5, 7}}, {"sus2", []int{0, 2, 7}},
	{"7sus", []int{0, 5, 7, 10}}, {"7sus4", []int{0, 5, 7, 10}}, {"7sus2", []int{0, 2, 7, 10}},
	{"9sus", []int{0, 5, 7, 10, 14}}, {"9sus4", []int{0, 5, 7, 10, 14}},
	{"6", []int{0, 4, 7, 9}}, {"maj6", []int{0, 4, 7, 9}}, {"M6", []int{0, 4, 7, 9}},
	{"m6", []int{0, 3, 7, 9}}, {"min6", []int{0, 3, 7, 9}}, {"-6", []int{0, 3, 7, 9}},
	{"69", []int{0, 4, 7, 9, 14}}, {"m69", []int{0, 3, 7, 9, 14}},
	{"7", []int{0, 4, 7, 10}},
	{"maj7", []int{0, 4, 7, 11}}, {"M7", []int{0, 4, 7, 11}}, {"ma7", []int{0, 4, 7, 11}},
	{"m7", []int{0, 3, 7, 10}}, {"min7", []int{0, 3, 7, 10}}, {"-7", []int{0, 3, 7, 10}},
	{"mmaj7", []int{0, 3, 7, 11}}, {"mM7", []int{0, 3, 7, 11}}, {"minmaj7", []int{0, 3, 7, 11}},
	{"-maj7", []int{0, 3, 7, 11}}, {"-M7", []int{0, 3, 7, 11}},
	{"m7b5", []int{0, 3, 6, 10}}, {"dim7", []int{0, 3, 6, 9}}, {"o7", []int{0, 3, 6, 9}},
	{"+7", []int{0, 4, 8, 10}}, {"aug7", []int{0, 4, 8, 10}}, {"7+", []int{0, 4, 8, 10}},
	{"9", []int{0, 4, 7, 10, 14}},
	{"maj9", []int{0, 4, 7, 11, 14}}, {"M9", []int{0, 4, 7, 11, 14}},
	{"m9", []int{0, 3, 7, 10, 14}}, {"min9", []int{0, 3, 7, 10, 14}}, {"-9", []int{0, 3, 7, 10, 14}},
	{"mmaj9", []int{0, 3, 7, 11, 14}}, {"mM9", []int{0, 3, 7, 11, 14}},
	{"add9", []int{0, 4, 7, 14}}, {"madd9", []int{0, 3, 7, 14}}, {"minadd9", []int{0, 3, 7, 14}},
	{"11", []int{0, 7, 10, 14, 17}}, {"maj11", []int{0, 7, 11, 14, 17}}, {"M11", []int{0, 7, 11, 14, 17}},
	{"m11", []int{0, 3, 10, 14, 17}}, {"min11", []int{0, 3, 10, 14, 17}}, {"-11", []int{0, 3, 10, 14, 17}},
	{"13", []int{0, 4, 10, 14, 21}}, {"maj13", []int{0, 4, 11, 14, 21}}, {"M13", []int{0, 4, 11, 14, 21}},
	{"m13", []int{0, 3, 10, 14, 21}}, {"min13", []int{0, 3, 10, 14, 21}}, {"-13", []int{0, 3, 10, 14, 21}},
}

// gapRoots covers naturals, sharps, flats and the unicode sign forms.
var gapRoots = []struct {
	name string
	pc   int
}{
	{"C", 0}, {"D", 2}, {"B", 11}, {"Bb", 10}, {"B♭", 10}, {"F#", 6}, {"F♯", 6},
	{"C#", 1}, {"C♯", 1}, {"Eb", 3}, {"E♭", 3}, {"Ab", 8}, {"A♭", 8}, {"Db", 1}, {"Gb", 6},
}

func gapSortedPCs(pcs []int) []int {
	out := slices.Clone(pcs)
	slices.Sort(out)
	return slices.Compact(out)
}

func gapExpectedPCs(root int, ivs []int) []int {
	pcs := make([]int, 0, len(ivs))
	for _, iv := range ivs {
		pcs = append(pcs, PitchClass(root+iv))
	}
	return gapSortedPCs(pcs)
}

// checkParsedChordInvariants asserts what every accepted chord must satisfy.
func checkParsedChordInvariants(t *testing.T, sym string, c Chord) {
	t.Helper()
	if want := strings.TrimSpace(sym); c.Symbol != want || c.String() != want {
		t.Errorf("%q: symbol %q / String %q, want %q", sym, c.Symbol, c.String(), want)
	}
	if c.Root < 0 || c.Root > 11 {
		t.Errorf("%q: root %d out of range", sym, c.Root)
	}
	if c.Count < 1 || c.Count > MaxChordTones {
		t.Errorf("%q: count %d outside 1..%d", sym, c.Count, MaxChordTones)
	}
	if c.Intervals[0] != 0 {
		t.Errorf("%q: first interval %d, want 0", sym, c.Intervals[0])
	}
	for i := 0; i < c.Count; i++ {
		if c.Intervals[i] < 0 || c.Intervals[i] > 23 {
			t.Errorf("%q: interval %d out of 0..23", sym, c.Intervals[i])
		}
		if i > 0 && c.Intervals[i] <= c.Intervals[i-1] {
			t.Errorf("%q: intervals %v not strictly ascending", sym, c.Intervals[:c.Count])
		}
	}
	if c.HasBass && (c.Bass < 0 || c.Bass > 11) {
		t.Errorf("%q: bass %d out of range", sym, c.Bass)
	}
	if c.Sanitized() != c {
		t.Errorf("%q: Sanitized changed a parsed chord", sym)
	}
	if tones := c.Tones(); len(tones) == 0 || len(tones) > MaxChordTones {
		t.Errorf("%q: %d tones", sym, len(tones))
	}
	for _, pc := range c.Tones() {
		if !c.HasTone(pc) {
			t.Errorf("%q: Tones() reports %d but HasTone is false", sym, pc)
		}
	}
	if got := c.BassPC(); got < 0 || got > 11 {
		t.Errorf("%q: BassPC %d", sym, got)
	}
	again, err := ParseChord(c.String())
	if err != nil || again != c {
		t.Errorf("%q: re-parsing String() gave %v, %v", sym, again, err)
	}
}

func checkGapChord(t *testing.T, tc gapChord) {
	t.Helper()
	c, err := ParseChord(tc.sym)
	if err != nil {
		t.Errorf("%q: unexpected error %v", tc.sym, err)
		return
	}
	checkParsedChordInvariants(t, tc.sym, c)
	if c.Root != tc.root {
		t.Errorf("%q: root %d, want %d", tc.sym, c.Root, tc.root)
	}
	if got, want := gapSortedPCs(c.Tones()), gapExpectedPCs(tc.root, tc.ivs); !slices.Equal(got, want) {
		t.Errorf("%q: tones %v, want %v", tc.sym, got, want)
	}
	if tc.bass < 0 {
		if c.HasBass {
			t.Errorf("%q: unexpected slash bass %d", tc.sym, c.Bass)
		}
	} else if !c.HasBass || c.Bass != tc.bass || c.BassPC() != tc.bass {
		t.Errorf("%q: bass %v/%d (BassPC %d), want %d", tc.sym, c.HasBass, c.Bass, c.BassPC(), tc.bass)
	}
}

func TestParseChordEveryQualityOnEveryRoot(t *testing.T) {
	for _, r := range gapRoots {
		for _, q := range gapQualities {
			checkGapChord(t, gapChord{sym: r.name + q.q, root: r.pc, ivs: q.ivs, bass: -1})
		}
	}
}

func TestParseChordUnicodeQualitySigns(t *testing.T) {
	tests := []gapChord{
		{"CΔ", 0, []int{0, 4, 7, 11}, -1},
		{"CΔ7", 0, []int{0, 4, 7, 11}, -1},
		{"CΔ9", 0, []int{0, 4, 7, 11, 14}, -1},
		{"Cø", 0, []int{0, 3, 6, 10}, -1},
		{"Cø7", 0, []int{0, 3, 6, 10}, -1},
		{"C°", 0, []int{0, 3, 6}, -1},
		{"C°7", 0, []int{0, 3, 6, 9}, -1},
		{"C−7", 0, []int{0, 3, 7, 10}, -1}, // unicode minus
		{"C–7", 0, []int{0, 3, 7, 10}, -1}, // en dash
		{"F♯m7", 6, []int{0, 3, 7, 10}, -1},
		{"B♭7", 10, []int{0, 4, 7, 10}, -1},
		{"E♭maj7", 3, []int{0, 4, 7, 11}, -1},
		{"C7♭9", 0, []int{0, 4, 7, 10, 13}, -1},
		{"C7♯9", 0, []int{0, 4, 7, 10, 15}, -1},
		{"C7♯5", 0, []int{0, 4, 8, 10}, -1},
		{"C7♭5", 0, []int{0, 4, 6, 10}, -1},
		{"B♭ø", 10, []int{0, 3, 6, 10}, -1},
		{"CΔ#11", 0, []int{0, 4, 7, 11, 18}, -1}, // bare Δ means maj7; with an alteration it must too
		{"CΔ(#11)", 0, []int{0, 4, 7, 11, 18}, -1},
	}
	for _, tc := range tests {
		checkGapChord(t, tc)
	}
}

func TestParseChordAlterations(t *testing.T) {
	tests := []gapChord{
		{"C7b9", 0, []int{0, 4, 7, 10, 13}, -1},
		{"C7(b9)", 0, []int{0, 4, 7, 10, 13}, -1},
		{"C7#9", 0, []int{0, 4, 7, 10, 15}, -1},
		{"C7(#9)", 0, []int{0, 4, 7, 10, 15}, -1},
		{"C7b5", 0, []int{0, 4, 6, 10}, -1},
		{"C7#5", 0, []int{0, 4, 8, 10}, -1},
		{"C7#11", 0, []int{0, 4, 7, 10, 18}, -1},
		{"C7b13", 0, []int{0, 4, 7, 10, 20}, -1},
		{"C7b9#5", 0, []int{0, 4, 8, 10, 13}, -1},
		{"C7#5#9", 0, []int{0, 4, 8, 10, 15}, -1},
		{"C7#9b5", 0, []int{0, 4, 6, 10, 15}, -1},
		{"C7b9#9", 0, []int{0, 4, 10, 13, 15}, -1},  // 6 tones: 5th dropped
		{"C7b9b13", 0, []int{0, 4, 10, 13, 20}, -1}, // 6 tones: 5th dropped
		{"C9#11", 0, []int{0, 4, 10, 14, 18}, -1},   // 6 tones: 5th dropped
		{"C13#11", 0, []int{0, 4, 10, 18, 21}, -1},  // 6 tones: natural 9 dropped
		{"C13b9", 0, []int{0, 4, 10, 13, 21}, -1},
		{"Cmaj7#11", 0, []int{0, 4, 7, 11, 18}, -1},
		{"Cmaj7#5", 0, []int{0, 4, 8, 11}, -1},
		{"Cm7b5b9", 0, []int{0, 3, 6, 10, 13}, -1},
		{"Cm9b5", 0, []int{0, 3, 6, 10, 14}, -1},
		{"Cm6#11", 0, []int{0, 3, 7, 9, 18}, -1},
		{"Csus4b9", 0, []int{0, 5, 7, 13}, -1},
	}
	for _, tc := range tests {
		checkGapChord(t, tc)
	}
}

func TestParseChordSlashBass(t *testing.T) {
	tests := []gapChord{
		{"C/G", 0, []int{0, 4, 7}, 7},
		{"C/E", 0, []int{0, 4, 7}, 4},
		{"C/D", 0, []int{0, 4, 7}, 2},       // bass not a chord tone
		{"C/Bb", 0, []int{0, 4, 7}, 10},     // bass not a chord tone
		{"Dm/Eb", 2, []int{0, 3, 7}, 3},     // bass not a chord tone
		{"Dm7/C", 2, []int{0, 3, 7, 10}, 0}, // bass is a chord tone
		{"Cmaj9/E", 0, []int{0, 4, 7, 11, 14}, 4},
		{"C7/Bb", 0, []int{0, 4, 7, 10}, 10},
		{"C7/F#", 0, []int{0, 4, 7, 10}, 6},
		{"Am7/G", 9, []int{0, 3, 7, 10}, 7},
		{"D/F#", 2, []int{0, 4, 7}, 6},
		{"F#m7b5/C", 6, []int{0, 3, 6, 10}, 0},
		{"Bb/D", 10, []int{0, 4, 7}, 2},
		{"C/F♯", 0, []int{0, 4, 7}, 6},
		{"C/B♭", 0, []int{0, 4, 7}, 10},
	}
	for _, tc := range tests {
		checkGapChord(t, tc)
	}
}

func TestParseChordSixNineAndSlashAmbiguity(t *testing.T) {
	tests := []gapChord{
		{"C6/9", 0, []int{0, 4, 7, 9, 14}, -1},
		{"Cm6/9", 0, []int{0, 3, 7, 9, 14}, -1},
		{"C69", 0, []int{0, 4, 7, 9, 14}, -1},
		{"C6/9/E", 0, []int{0, 4, 7, 9, 14}, 4},
		{"C6/9/Bb", 0, []int{0, 4, 7, 9, 14}, 10},
		{"C6/Bb", 0, []int{0, 4, 7, 9}, 10}, // a 6 chord over a flat-7 bass, not 6/9
		{"C69/E", 0, []int{0, 4, 7, 9, 14}, 4},
	}
	for _, tc := range tests {
		checkGapChord(t, tc)
	}
}

func TestParseChordSymbolsWithTooManyTonesAreRejected(t *testing.T) {
	for _, sym := range []string{"C13#5b9#11", "C7#5#9b5#11", "C13#5b9#11/E"} {
		if c, err := ParseChord(sym); err == nil {
			t.Errorf("%q: accepted as %v with %d tones", sym, c.Intervals[:c.Count], c.Count)
		}
	}
}

func TestParseChordInvalidInputsAreErrors(t *testing.T) {
	for _, sym := range []string{
		"", "   ", "\t\n",
		"H7", "h", "c7", "cmaj7", "bb", "X",
		"C/", "C/H", "C//", "C//E", "C/E/G", "C/9", "Cm7/",
		"Cxyz", "Cmaj77", "C7#", "C7b", "C7b4", "C7(", "C7#13", "Cadd11",
		"Bbbb", "Fbb",
	} {
		c, err := ParseChord(sym)
		if err == nil {
			t.Errorf("%q: accepted as %+v, want error", sym, c)
		}
	}
}

func TestParseChordWhitespaceHandling(t *testing.T) {
	// Surrounding whitespace is trimmed; the trimmed symbol is what is stored.
	c, err := ParseChord("  Dm9 ")
	if err != nil {
		t.Fatal(err)
	}
	if c.Symbol != "Dm9" {
		t.Errorf("symbol %q, want Dm9", c.Symbol)
	}
	if _, err := ParseChord(" "); err == nil {
		t.Error("non-breaking space accepted as a chord")
	}
}

func TestParseChordStringRoundTrip(t *testing.T) {
	for _, sym := range []string{"Dm9", "G13", "Cmaj9/E", "C6/9/E", "Bb7b9", "F#m7b5", "CΔ7", "C°7", "C7(b9)"} {
		c := MustParseChord(sym)
		if c.String() != sym {
			t.Errorf("String() = %q, want %q", c.String(), sym)
		}
		if again := MustParseChord(c.String()); again != c {
			t.Errorf("%q: re-parse differs", sym)
		}
	}
}

// FuzzParseChord checks that ParseChord never panics and that every accepted
// symbol satisfies the chord invariants.
func FuzzParseChord(f *testing.F) {
	for _, s := range []string{
		"C", "Dm9", "G13", "Cmaj7#11", "Bb7b9", "F#m7b5", "C6/9/E", "C/D", "CΔ7",
		"B♭7", "E♭maj7", "C7(b9)", "C13#11", "Am7/G", "Cø", "C°7", "C7#5#9",
		"", "C/", "H7", "c7", "C7#", "C13#5b9#11",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, sym string) {
		c, err := ParseChord(sym)
		if err != nil {
			return
		}
		checkParsedChordInvariants(t, sym, c)
	})
}
