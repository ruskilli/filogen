package theory

import (
	"fmt"
	"slices"
	"strings"
)

// qualities maps a normalised quality string to chord intervals (semitones
// above the root; 13 = b9, 14 = 9, 15 = #9, 17 = 11, 18 = #11, 20 = b13,
// 21 = 13). Every entry has at most five tones.
var qualities = map[string][]int{
	"": {0, 4, 7}, "maj": {0, 4, 7}, "M": {0, 4, 7},
	"m": {0, 3, 7}, "min": {0, 3, 7}, "-": {0, 3, 7},
	"dim": {0, 3, 6}, "o": {0, 3, 6},
	"aug": {0, 4, 8}, "+": {0, 4, 8},
	"5": {0, 7},

	"sus": {0, 5, 7}, "sus4": {0, 5, 7}, "sus2": {0, 2, 7},
	"7sus": {0, 5, 7, 10}, "7sus4": {0, 5, 7, 10}, "7sus2": {0, 2, 7, 10},
	"9sus": {0, 5, 7, 10, 14}, "9sus4": {0, 5, 7, 10, 14},

	"6": {0, 4, 7, 9}, "maj6": {0, 4, 7, 9}, "M6": {0, 4, 7, 9},
	"m6": {0, 3, 7, 9}, "min6": {0, 3, 7, 9}, "-6": {0, 3, 7, 9},
	"69": {0, 4, 7, 9, 14}, "m69": {0, 3, 7, 9, 14},

	"7":    {0, 4, 7, 10},
	"maj7": {0, 4, 7, 11}, "M7": {0, 4, 7, 11}, "ma7": {0, 4, 7, 11},
	"m7": {0, 3, 7, 10}, "min7": {0, 3, 7, 10}, "-7": {0, 3, 7, 10},
	"mmaj7": {0, 3, 7, 11}, "mM7": {0, 3, 7, 11}, "minmaj7": {0, 3, 7, 11},
	"-maj7": {0, 3, 7, 11}, "-M7": {0, 3, 7, 11},
	"m7b5": {0, 3, 6, 10}, "dim7": {0, 3, 6, 9}, "o7": {0, 3, 6, 9},
	"+7": {0, 4, 8, 10}, "aug7": {0, 4, 8, 10}, "7+": {0, 4, 8, 10},

	"9":    {0, 4, 7, 10, 14},
	"maj9": {0, 4, 7, 11, 14}, "M9": {0, 4, 7, 11, 14},
	"m9": {0, 3, 7, 10, 14}, "min9": {0, 3, 7, 10, 14}, "-9": {0, 3, 7, 10, 14},
	"mmaj9": {0, 3, 7, 11, 14}, "mM9": {0, 3, 7, 11, 14},
	"add9": {0, 4, 7, 14}, "madd9": {0, 3, 7, 14}, "minadd9": {0, 3, 7, 14},

	// 11ths and 13ths are reduced to five tones.
	"11":    {0, 7, 10, 14, 17}, // dominant 11: drop the 3rd
	"maj11": {0, 7, 11, 14, 17}, // drop the 3rd
	"m11":   {0, 3, 10, 14, 17}, // drop the 5th
	"13":    {0, 4, 10, 14, 21}, // drop the 5th and 11th
	"maj13": {0, 4, 11, 14, 21}, // drop the 5th and 11th
	"m13":   {0, 3, 10, 14, 21}, // drop the 5th and 11th
}

func init() {
	for _, a := range [][2]string{{"min11", "m11"}, {"-11", "m11"}, {"min13", "m13"}, {"-13", "m13"}, {"M13", "maj13"}, {"M11", "maj11"}} {
		qualities[a[0]] = qualities[a[1]]
	}
}

// altSuffixes are alterations peeled off the end of a quality, longest first.
var altSuffixes = []string{"#11", "b13", "#5", "b5", "#9", "b9"}

var qualityNormalizer = strings.NewReplacer(
	"♯", "#", "♭", "b", "−", "-", "–", "-", "(", "", ")", "", " ", "",
	"Δ7", "maj7", "°7", "dim7", "ø7", "m7b5", "ø", "m7b5", "°", "dim",
	"Maj", "maj", "MAJ", "maj", "Min", "min", "MIN", "min", "Dim", "dim",
	"Aug", "aug", "Sus", "sus", "Add", "add",
)

func normalizeQuality(q string) string {
	q = qualityNormalizer.Replace(q)
	if i := strings.Index(q, "Δ"); i >= 0 {
		rest := q[i+len("Δ"):]
		if rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			q = q[:i] + "maj" + rest // Δ9 -> maj9
		} else {
			q = q[:i] + "maj7" + rest // Δ, Δ#11 -> maj7, maj7#11
		}
	}
	return q
}

// ParseChord parses a chord symbol such as "Dm9", "G13", "Cmaj7#11",
// "Bb7b9", "F#m7b5" or "Cmaj9/E". Roots take an optional #, b, sharp or flat
// sign; a trailing /X names the bass note. Errors name the offending part.
func ParseChord(sym string) (Chord, error) {
	orig := strings.TrimSpace(sym)
	if orig == "" {
		return Chord{}, fmt.Errorf("empty chord symbol")
	}
	s := strings.ReplaceAll(orig, "6/9", "69")
	root, n, ok := parseNoteAt(s)
	if !ok {
		return Chord{}, fmt.Errorf("invalid root note in %q", orig)
	}
	c := Chord{Symbol: orig, Root: root}
	rest := s[n:]
	if i := strings.LastIndex(rest, "/"); i >= 0 {
		bass, ok := ParseNote(rest[i+1:])
		if !ok {
			return Chord{}, fmt.Errorf("invalid bass note %q in %q", rest[i+1:], orig)
		}
		c.HasBass, c.Bass = true, bass
		rest = rest[:i]
	}
	iv, ok := parseQuality(rest)
	if !ok {
		return Chord{}, fmt.Errorf("unknown chord quality %q in %q", rest, orig)
	}
	if len(iv) > MaxChordTones {
		return Chord{}, fmt.Errorf("too many chord tones in %q", orig)
	}
	c.Count = copy(c.Intervals[:], iv)
	return c, nil
}

// MustParseChord is ParseChord for known-good symbols; it panics on error.
func MustParseChord(sym string) Chord {
	c, err := ParseChord(sym)
	if err != nil {
		panic(err)
	}
	return c
}

func parseQuality(raw string) ([]int, bool) {
	depth := 0
	for _, r := range raw {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth < 0 {
			return nil, false
		}
	}
	if depth != 0 {
		return nil, false
	}
	q := normalizeQuality(raw)
	var alts []string
	for {
		if base, ok := qualities[q]; ok {
			iv := slices.Clone(base)
			for i := len(alts) - 1; i >= 0; i-- {
				iv = alter(iv, alts[i])
			}
			return reduce(iv), true
		}
		peeled := false
		for _, a := range altSuffixes {
			if strings.HasSuffix(q, a) {
				alts = append(alts, a)
				q = q[:len(q)-len(a)]
				peeled = true
				break
			}
		}
		if !peeled {
			return nil, false
		}
	}
}

func without(iv []int, vals ...int) []int {
	return slices.DeleteFunc(iv, func(v int) bool { return slices.Contains(vals, v) })
}

func alter(iv []int, a string) []int {
	switch a {
	case "b5":
		iv = append(without(iv, 7), 6)
	case "#5":
		iv = append(without(iv, 7), 8)
	case "b9":
		iv = append(without(iv, 13, 14), 13)
	case "#9":
		iv = append(without(iv, 14, 15), 15)
	case "#11":
		iv = append(without(iv, 17, 18), 18)
	case "b13":
		iv = append(without(iv, 20, 21), 20)
	}
	slices.Sort(iv)
	return slices.Compact(iv)
}

// reduce drops the perfect 5th, then the natural 9th, until five tones remain.
func reduce(iv []int) []int {
	for _, drop := range []int{7, 14} {
		if len(iv) > MaxChordTones {
			iv = without(iv, drop)
		}
	}
	return iv
}
