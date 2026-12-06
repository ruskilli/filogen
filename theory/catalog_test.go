package theory

import (
	"slices"
	"testing"
)

func TestRootsChromatic(t *testing.T) {
	want := []string{"C", "C♯/D♭", "D", "D♯/E♭", "E", "F", "F♯/G♭", "G", "G♯/A♭", "A", "A♯/B♭", "B"}
	rs := Roots()
	for i, r := range rs {
		if r.PC != i || r.Label != want[i] {
			t.Errorf("root %d = %+v, want label %q", i, r, want[i])
		}
		for _, sp := range []string{r.Sharp, r.Flat} {
			if pc, ok := ParseNote(sp); !ok || pc != i {
				t.Errorf("%q does not parse to %d", sp, i)
			}
		}
	}
	if rs[1].Sharp != "C#" || rs[1].Flat != "Db" {
		t.Errorf("root 1 spellings = %+v", rs[1])
	}
}

func TestSpellRoot(t *testing.T) {
	if SpellRoot(10, true) != "Bb" || SpellRoot(10, false) != "A#" || SpellRoot(-2, true) != "Bb" {
		t.Error("SpellRoot wrong")
	}
	for pc, want := range map[int]string{1: "Db", 3: "Eb", 6: "F#", 8: "Ab", 10: "Bb", 0: "C"} {
		if got := DefaultRootSpelling(pc); got != want {
			t.Errorf("DefaultRootSpelling(%d) = %q, want %q", pc, got, want)
		}
	}
}

func TestQualityGroupsParseOnEveryRoot(t *testing.T) {
	names := []string{"Major", "Minor", "Dominant", "Diminished / augmented", "Suspended"}
	gs := QualityGroups()
	if len(gs) != len(names) {
		t.Fatalf("groups = %d", len(gs))
	}
	for gi, g := range gs {
		if g.Name != names[gi] {
			t.Errorf("group %d = %q", gi, g.Name)
		}
		for _, q := range g.Qualities {
			for _, r := range Roots() {
				for _, root := range []string{r.Sharp, r.Flat} {
					c, err := ParseChord(root + q.Suffix)
					if err != nil {
						t.Fatalf("%s%s: %v", root, q.Suffix, err)
					}
					if c.Root != r.PC {
						t.Errorf("%s%s root = %d", root, q.Suffix, c.Root)
					}
				}
			}
		}
	}
	if q := gs[2].Qualities[5]; q.Suffix != "7b9" || q.Label != "7♭9" {
		t.Errorf("quality = %+v", q)
	}
	if q := gs[0].Qualities[0]; q.Suffix != "" || q.Label != "maj" {
		t.Errorf("quality = %+v", q)
	}
	if q := gs[3].Qualities[1]; q.Label != "dim7" {
		t.Errorf("quality = %+v", q)
	}
}

func TestSortChordSymbols(t *testing.T) {
	in := []string{"Bm7", "Zzz", "Bbmaj7", "Cmaj9/E", "Dm7b5", "Cmaj7/G", "G7", "A#maj7", "Dm7", "D/F#", "Cm7", "Cdim7", "Cmaj9", "C", "Cmaj7", "Fmaj7"}
	exp := []string{"C", "Cmaj7", "Cmaj7/G", "Cmaj9", "Cmaj9/E", "Cm7", "Cdim7", "D/F#", "Dm7", "Dm7b5", "Fmaj7", "G7", "A#maj7", "Bbmaj7", "Bm7", "Zzz"}
	slices.Reverse(in)
	SortChordSymbols(in)
	if !slices.Equal(in, exp) {
		t.Errorf("got  %v\nwant %v", in, exp)
	}
}

func TestCommonChordSymbolsChromatic(t *testing.T) {
	syms := CommonChordSymbols()
	if len(syms) != len(commonChordSymbols) {
		t.Fatalf("len = %d", len(syms))
	}
	last := -1
	for _, s := range syms {
		c, err := ParseChord(s)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if c.Root < last {
			t.Errorf("%s breaks chromatic order in %v", s, syms)
		}
		last = c.Root
	}
	t.Log(syms)
}
