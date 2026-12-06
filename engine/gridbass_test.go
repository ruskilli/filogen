package engine

import (
	"testing"

	"github.com/ruskilli/filogen/theory"
)

// TestGridBassSemitoneRoundTrip checks that every bass offset the UI offers
// survives step -> tracker note -> step on plain, minor and slash chords.
func TestGridBassSemitoneRoundTrip(t *testing.T) {
	semis := []int{-12, -5, -2, -1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 14, 19}
	for _, sym := range []string{"C", "Am7", "F#m", "Bb", "B", "C/E", "G/B", "D/F#"} {
		chord := theory.MustParseChord(sym)
		// 16 steps per bar: run the offsets in chunks.
		for from := 0; from < len(semis); from += gridSteps {
			chunk := semis[from:min(from+gridSteps, len(semis))]
			e := New()
			p := DefaultPattern()
			for i := range p.Progression {
				p.Progression[i] = chord
			}
			for i := range p.Bass {
				p.Bass[i] = BassStep{}
			}
			for i, s := range chunk {
				p.Bass[i] = BassStep{On: true, Semitone: s}
			}
			e.SetPattern(p)
			got := e.Pattern()
			song := e.Song()
			pat := song.Patterns[gridPatternIndex(song)]
			for i, s := range chunk {
				if got.Bass[i] != (BassStep{On: true, Semitone: s}) {
					t.Errorf("%s step %d: got %+v, want semitone %d", sym, i, got.Bass[i], s)
				}
				if want := 36 + chord.BassPC() + s; int(pat.Cells[i][ChanBass].Note) != want {
					t.Errorf("%s step %d: tracker note %d, want %d", sym, i, pat.Cells[i][ChanBass].Note, want)
				}
			}
		}
	}
}
