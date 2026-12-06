package theory

import (
	"slices"
	"strings"
)

// RootName is one chromatic root with both of its spellings.
type RootName struct {
	PC    int    // pitch class 0..11
	Sharp string // "C#" (equal to Flat for white keys)
	Flat  string // "Db" (equal to Sharp for white keys)
	Label string // display label: "C" or "C♯/D♭"
}

// Quality is one chord quality as typed after the root.
type Quality struct {
	Suffix string // as typed, e.g. "maj7"; empty for a plain major triad
	Label  string // display text, e.g. "7♭9"
}

// QualityGroup is a named, ordered family of qualities.
type QualityGroup struct {
	Name      string
	Qualities []Quality
}

var sharpNames = [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
var flatNames = [12]string{"C", "Db", "D", "Eb", "E", "F", "Gb", "G", "Ab", "A", "Bb", "B"}

// Roots returns the twelve roots in chromatic order, C up to B.
func Roots() []RootName {
	out := make([]RootName, 12)
	for pc := range out {
		r := RootName{PC: pc, Sharp: sharpNames[pc], Flat: flatNames[pc], Label: sharpNames[pc]}
		if r.Sharp != r.Flat {
			r.Label = r.Sharp + "/" + r.Flat
		}
		out[pc] = r
	}
	return out
}

// Accidentals selects how black-key note names are written.
type Accidentals int

// Note-name styles.
const (
	// Both writes black keys as "C#/Db"; it is the UI default. A root picked
	// from the menus then uses the DefaultRootSpelling convention.
	Both Accidentals = iota
	Sharps
	Flats
)

// String returns the preference value: "both", "sharps" or "flats".
func (a Accidentals) String() string {
	switch a {
	case Sharps:
		return "sharps"
	case Flats:
		return "flats"
	}
	return "both"
}

// ParseAccidentals parses a String value; unknown input gives Both, false.
func ParseAccidentals(s string) (Accidentals, bool) {
	switch s {
	case "both":
		return Both, true
	case "sharps":
		return Sharps, true
	case "flats":
		return Flats, true
	}
	return Both, false
}

// SpellRoot names a pitch class for display: "C#" (Sharps), "Db" (Flats) or
// "C#/Db" (Both). White keys always have a single name.
func SpellRoot(pc int, a Accidentals) string {
	pc = PitchClass(pc)
	switch {
	case sharpNames[pc] == flatNames[pc]:
		return sharpNames[pc]
	case a == Sharps:
		return sharpNames[pc]
	case a == Flats:
		return flatNames[pc]
	}
	return sharpNames[pc] + "/" + flatNames[pc]
}

// PickSpelling is the single spelling stored for a root picked from a menu:
// sharps for Sharps, flats for Flats, and the DefaultRootSpelling convention
// (Db Eb F# Ab Bb) for Both.
func PickSpelling(pc int, a Accidentals) string {
	switch a {
	case Sharps:
		return sharpNames[PitchClass(pc)]
	case Flats:
		return flatNames[PitchClass(pc)]
	}
	return DefaultRootSpelling(pc)
}

// DefaultRootSpelling uses the common jazz/pop convention: flats for Db Eb Ab
// Bb and a sharp for F#.
func DefaultRootSpelling(pc int) string {
	switch PitchClass(pc) {
	case 1, 3, 8, 10:
		return flatNames[PitchClass(pc)]
	}
	return sharpNames[PitchClass(pc)]
}

// flatSharpLabel swaps ASCII accidentals for ♭/♯. A "b" counts only directly
// before a digit, so words such as "sus" and "dim" are left alone.
func flatSharpLabel(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '#':
			b.WriteString("♯")
		case s[i] == 'b' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':
			b.WriteString("♭")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func makeQualities(suffixes ...string) []Quality {
	out := make([]Quality, len(suffixes))
	for i, s := range suffixes {
		label := flatSharpLabel(s)
		if s == "" {
			label = "maj"
		}
		out[i] = Quality{Suffix: s, Label: label}
	}
	return out
}

var qualityGroups = []QualityGroup{
	{"Major", makeQualities("", "maj7", "maj9", "6", "6/9", "add9", "maj7#11", "maj13")},
	{"Minor", makeQualities("m", "m7", "m9", "m11", "m6", "mMaj7")},
	{"Dominant", makeQualities("7", "9", "13", "7sus4", "9sus4", "7b9", "7#9", "7#5", "7b5", "7#11", "13#11")},
	{"Diminished / augmented", makeQualities("dim", "dim7", "m7b5", "aug", "aug7")},
	{"Suspended", makeQualities("sus2", "sus4")},
}

// QualityGroups returns the chord qualities grouped and ordered for display.
// The result is a copy.
func QualityGroups() []QualityGroup {
	out := make([]QualityGroup, len(qualityGroups))
	for i, g := range qualityGroups {
		out[i] = QualityGroup{Name: g.Name, Qualities: slices.Clone(g.Qualities)}
	}
	return out
}

// commonChordSymbols is the curated lo-fi list (unsorted source).
var commonChordSymbols = []string{
	"Dm9", "Dm7", "Dm11", "G13", "G7", "G7sus4", "G7b9",
	"Cmaj9", "Cmaj7", "Cmaj9/E", "Cmaj7/G", "C6/9", "Cadd9", "Csus2",
	"Am7", "Am9", "Am7/G", "A7#5", "A7b9",
	"Fmaj7", "Fmaj9", "Fmaj7#11", "Fsus4",
	"Em7", "E7", "E7#9", "D/F#", "Dm7b5",
	"Bbmaj7", "Bbmaj9", "Ebmaj7", "Abmaj7", "Cdim7", "Caug",
}

// CommonChordSymbols returns common lo-fi chord symbols in chromatic order
// (see SortChordSymbols). Any symbol accepted by ParseChord can also be used.
func CommonChordSymbols() []string {
	out := slices.Clone(commonChordSymbols)
	SortChordSymbols(out)
	return out
}

// SplitChordSymbol splits a chord symbol into its root spelling, quality
// suffix and slash-bass spelling ("Cmaj7/G" gives "C", "maj7", "G"; "C6/9"
// gives "C", "6/9", ""). ok is false when sym does not parse.
func SplitChordSymbol(sym string) (root, suffix, bass string, ok bool) {
	c, err := ParseChord(sym)
	if err != nil {
		return "", "", "", false
	}
	s := strings.TrimSpace(sym)
	_, n, _ := parseNoteAt(s)
	root, suffix = s[:n], s[n:]
	if c.HasBass {
		i := strings.LastIndex(suffix, "/")
		suffix, bass = suffix[:i], suffix[i+1:]
	}
	return root, suffix, bass, true
}

type chordSortKey struct {
	root, group, quality, bass int // bass is -1 for a non-slash chord
}

func sortKey(sym string) chordSortKey {
	k := chordSortKey{root: 12, group: len(qualityGroups), bass: -1}
	c, err := ParseChord(sym)
	if err != nil {
		return k
	}
	k.root = c.Root
	if c.HasBass {
		k.bass = c.Bass
	}
	_, suffix, _, _ := SplitChordSymbol(sym)
	for gi, g := range qualityGroups {
		for qi, q := range g.Qualities {
			if q.Suffix == suffix {
				k.group, k.quality = gi, qi
				return k
			}
		}
	}
	return k
}

// SortChordSymbols sorts symbols in place chromatically by root pitch class,
// then by quality group and quality order (see QualityGroups), then with
// slash chords after their plain parent (by bass pitch class). Enharmonic
// spellings of the same chord order by spelling; unparseable symbols go last.
func SortChordSymbols(syms []string) {
	slices.SortStableFunc(syms, func(a, b string) int {
		ka, kb := sortKey(a), sortKey(b)
		for _, d := range [...][2]int{{ka.root, kb.root}, {ka.group, kb.group}, {ka.quality, kb.quality}, {ka.bass, kb.bass}} {
			if d[0] != d[1] {
				return d[0] - d[1]
			}
		}
		return strings.Compare(a, b)
	})
}
