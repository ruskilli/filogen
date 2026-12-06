package theory

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// fretString renders a shape as "x32010".
func fretString(s Shape) string {
	var b strings.Builder
	for i := 0; i < s.Strings; i++ {
		if s.Frets[i] < 0 {
			b.WriteByte('x')
		} else {
			if i > 0 && (s.Frets[i] > 9 || s.Frets[i-1] > 9) {
				b.WriteByte('-')
			}
			fmt.Fprint(&b, s.Frets[i])
		}
	}
	return b.String()
}

func pcSet(c Chord) map[int]bool {
	m := map[int]bool{}
	for i := 0; i < c.Count; i++ {
		m[PitchClass(c.Root+c.Intervals[i])] = true
	}
	return m
}

// checkPlayable verifies the invariants of a shape.
func checkPlayable(t *testing.T, f *FretboardVoicer, sym string, s Shape, v Voicing) {
	t.Helper()
	lo, hi, sounding, started, ended := 99, 0, 0, false, false
	for i := 0; i < f.Strings(); i++ {
		fr := int(s.Frets[i])
		switch {
		case fr < 0:
			if started {
				ended = true
			}
		case ended:
			t.Errorf("%s %s: gap in sounding strings", f.Name(), sym)
		default:
			started = true
			sounding++
			if fr > 0 {
				lo, hi = min(lo, fr), max(hi, fr)
			}
			if fr > 12 {
				t.Errorf("%s %s: fret %d beyond limit", f.Name(), sym, fr)
			}
		}
	}
	if hi-lo > 3 && hi > 0 {
		t.Errorf("%s %s: span %d-%d too wide", f.Name(), sym, lo, hi)
	}
	if v.Count != sounding {
		t.Errorf("%s %s: voicing has %d notes for %d sounding strings", f.Name(), sym, v.Count, sounding)
	}
}

func TestFretboardGuitarShapes(t *testing.T) {
	f := GuitarVoicer()
	cases := []struct{ sym, want string }{
		{"C", "x32010"},
		{"G", "320003"},
		{"Am", "x02210"},
		{"F", "133211"},
		{"Dm7", "xx0211"},
		{"G7", "320001"},
		{"Cmaj7", "x32000"},
		{"Em", "022000"},
		{"D", "xx0232"},
		{"E", "022100"},
		{"A", "x02220"},
	}
	for _, tc := range cases {
		c := MustParseChord(tc.sym)
		s := f.Shape(c, nil, 6)
		v := f.Voice(c, nil, 6)
		checkPlayable(t, f, tc.sym, s, v)
		got := fretString(s)
		t.Logf("%-6s %s %v", tc.sym, got, v.All())
		if got != tc.want {
			t.Errorf("%s: shape %s, want %s", tc.sym, got, tc.want)
		}
	}
}

func TestFretboardUkuleleShapes(t *testing.T) {
	f := UkuleleVoicer()
	cases := []struct{ sym, want string }{
		{"C", "0003"},
		{"Am", "2000"},
		{"F", "2010"},
		{"G7", "0212"},
	}
	for _, tc := range cases {
		c := MustParseChord(tc.sym)
		s := f.Shape(c, nil, 4)
		v := f.Voice(c, nil, 4)
		checkPlayable(t, f, tc.sym, s, v)
		got := fretString(s)
		t.Logf("%-6s %s %v", tc.sym, got, v.All())
		if got != tc.want {
			t.Errorf("%s: shape %s, want %s", tc.sym, got, tc.want)
		}
		if v.Count != 4 {
			t.Errorf("%s: %d notes, want 4", tc.sym, v.Count)
		}
	}
}

func TestFretboardChordsAreCompleteWhenTheyFit(t *testing.T) {
	g := GuitarVoicer()
	for _, sym := range []string{"C", "G", "Am", "F", "Dm7", "G7", "Cmaj7", "Em", "Bm", "Bb", "F#m7", "Cmaj9/E", "A7#5", "Dm9", "G13"} {
		c := MustParseChord(sym)
		v := g.Voice(c, nil, 6)
		have := map[int]bool{}
		for _, n := range v.All() {
			have[PitchClass(n)] = true
		}
		for pc := range have {
			if !pcSet(c)[pc] && !(c.HasBass && pc == c.Bass) {
				t.Errorf("%s: note pc %d is not a chord tone", sym, pc)
			}
		}
		// Guide tones (3rd/7th, whichever the chord has) must be present.
		for i := 0; i < c.Count; i++ {
			switch c.Intervals[i] % 12 {
			case 3, 4, 10, 11:
				if !have[PitchClass(c.Root+c.Intervals[i])] {
					t.Errorf("%s: guide tone %d missing in %v", sym, c.Intervals[i]%12, v.All())
				}
			}
		}
		if lowest := slices.Min(v.All()); PitchClass(lowest) != c.BassPC() {
			t.Errorf("%s: lowest note pc %d is not the bass %d", sym, PitchClass(lowest), c.BassPC())
		}
	}
}

func TestFretboardUkuleleReducesBigChords(t *testing.T) {
	f := UkuleleVoicer()
	for _, sym := range []string{"Dm9", "G13", "Cmaj9", "A7#5", "C13", "Fmaj7"} {
		c := MustParseChord(sym)
		s := f.Shape(c, nil, 4)
		v := f.Voice(c, nil, 4)
		checkPlayable(t, f, sym, s, v)
		have := map[int]bool{}
		for _, n := range v.All() {
			have[PitchClass(n)] = true
		}
		t.Logf("%-6s %s %v", sym, fretString(s), v.All())
		for i := 0; i < c.Count; i++ {
			switch c.Intervals[i] % 12 {
			case 3, 4, 10, 11:
				if !have[PitchClass(c.Root+c.Intervals[i])] {
					t.Errorf("%s: guide tone %d lost in %s", sym, c.Intervals[i]%12, fretString(s))
				}
			}
		}
		if c.Count >= 5 && have[PitchClass(c.Root+7)] && sym == "Dm9" {
			t.Errorf("%s: kept the fifth: %s", sym, fretString(s))
		}
	}
}

func TestFretboardSlashBassOnLowestString(t *testing.T) {
	g := GuitarVoicer()
	for _, sym := range []string{"C/E", "C/G", "D/F#", "Am/G", "G/B", "Cmaj9/E", "F/C"} {
		c := MustParseChord(sym)
		s := g.Shape(c, nil, 6)
		v := g.Voice(c, nil, 6)
		checkPlayable(t, g, sym, s, v)
		if PitchClass(v.Notes[0]) != c.Bass {
			t.Errorf("%s: first note pc %d, want bass %d (%s)", sym, PitchClass(v.Notes[0]), c.Bass, fretString(s))
		}
		if v.Notes[0] != slices.Min(v.All()) {
			t.Errorf("%s: bass is not the lowest note: %v", sym, v.All())
		}
		t.Logf("%-8s %s", sym, fretString(s))
	}
	u := UkuleleVoicer()
	c := MustParseChord("C/E")
	v := u.Voice(c, nil, 4)
	if PitchClass(slices.Min(v.All())) != c.Bass {
		t.Errorf("uke C/E: lowest note is %v", v.All())
	}
}

func TestFretboardVoiceLeadingPicksNearerShape(t *testing.T) {
	g := GuitarVoicer()
	// After a high barre C (8th fret) Am should be the 5th-position shape;
	// after open C it should be the open shape.
	high := g.Voice(MustParseChord("C"), nil, 6)
	prevHigh := Voicing{Count: 6}
	copy(prevHigh.Notes[:], []int{60, 67, 72, 76, 79, 84}) // C at the 12th fret
	_ = high
	am := MustParseChord("Am")
	near := g.Shape(am, &prevHigh, 6)
	open := g.Voice(MustParseChord("C"), nil, 6)
	farShape := g.Shape(am, &open, 6)
	if fretString(near) == fretString(farShape) {
		t.Errorf("Am after high C = Am after open C = %s", fretString(near))
	}
	if got := fretString(farShape); got != "x02210" {
		t.Errorf("Am after open C = %s, want x02210", got)
	}
	t.Logf("Am after high C: %s", fretString(near))
	// Distance from the previous voicing really is smaller.
	nv := g.Voice(am, &prevHigh, 6)
	fv := g.Voice(am, nil, 6)
	if nearestDistance(nv.All(), prevHigh.All()) > nearestDistance(fv.All(), prevHigh.All()) {
		t.Errorf("voice-led Am %v is farther from %v than the default %v", nv.All(), prevHigh.All(), fv.All())
	}
}

func TestFretboardDeterministicCachedAndLimited(t *testing.T) {
	g := GuitarVoicer()
	c := MustParseChord("G13")
	a := g.Voice(c, nil, 6)
	b := GuitarVoicer().Voice(c, nil, 6)
	if a != b {
		t.Errorf("voicings differ between instances: %v vs %v", a.All(), b.All())
	}
	if g.Voice(c, nil, 6) != a {
		t.Error("cached voicing differs")
	}
	for n := 1; n <= 6; n++ {
		v := g.Voice(c, nil, n)
		if v.Count > n || v.Count < 1 {
			t.Errorf("maxNotes %d gave %d notes", n, v.Count)
		}
	}
	if v := g.Voice(Chord{}, nil, 6); v.Count != 0 {
		t.Errorf("empty chord voiced %d notes", v.Count)
	}
	allocs := testing.AllocsPerRun(50, func() { g.Voice(c, &a, 6) })
	g.Voice(c, &a, 6)
	if allocs != 0 {
		t.Errorf("cached Voice allocates %v", allocs)
	}
}

func TestFretboardEveryChordIsVoiced(t *testing.T) {
	for _, f := range []*FretboardVoicer{GuitarVoicer(), UkuleleVoicer(), BaritoneUkeVoicer()} {
		for root := 0; root < 12; root++ {
			for _, q := range []string{"", "m", "7", "maj7", "m7", "m9", "13", "sus4", "dim", "aug", "6", "7#5"} {
				c := MustParseChord(NoteName(root) + q)
				v := f.Voice(c, nil, f.Strings())
				if v.Count == 0 {
					t.Fatalf("%s %s: no voicing", f.Name(), c.Symbol)
				}
				checkPlayable(t, f, c.Symbol, f.Shape(c, nil, f.Strings()), v)
			}
		}
	}
}
