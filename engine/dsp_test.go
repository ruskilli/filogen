package engine

import (
	"math"
	"testing"

	"github.com/ruskilli/filogen/theory"
)

func runFloat(n int, next func() float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = next()
	}
	return out
}

func peakOf(xs []float64) float64 {
	var p float64
	for _, x := range xs {
		p = math.Max(p, math.Abs(x))
	}
	return p
}

func requireFinite(t *testing.T, name string, xs []float64) {
	t.Helper()
	for i, x := range xs {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			t.Fatalf("%s: sample %d is %v", name, i, x)
		}
	}
}

func secs(s float64) int { return int(s * SampleRate) }

func TestDrumVoicesSoundThenFallSilent(t *testing.T) {
	full := DrumParams{KickLevel: 1, SnareLevel: 1, HatLevel: 1}
	cases := []struct {
		name    string
		trigger func(d *drums)
		active  func(d *drums) bool
		settle  float64 // seconds after which the voice must be silent and inactive
	}{
		{"kick", func(d *drums) { d.kick.trigger(1) }, func(d *drums) bool { return d.kick.active }, 2},
		{"snare", func(d *drums) { d.snare.trigger(1) }, func(d *drums) bool { return d.snare.active }, 1},
		{"hat", func(d *drums) { d.hat.trigger(1) }, func(d *drums) bool { return d.hat.active }, 0.5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := newDrums()
			c.trigger(d)
			head := runFloat(secs(0.2), func() float64 {
				l, _ := d.next(full)
				return l
			})
			requireFinite(t, c.name, head)
			if peakOf(head) < 0.01 {
				t.Fatalf("%s too quiet: peak %v", c.name, peakOf(head))
			}
			tail := runFloat(secs(c.settle), func() float64 {
				l, _ := d.next(full)
				return l
			})
			requireFinite(t, c.name, tail)
			if c.active(d) {
				t.Fatalf("%s still active after %v s", c.name, c.settle)
			}
			if peakOf(tail[secs(c.settle)-secs(0.1):]) != 0 {
				t.Fatalf("%s not silent in its final 0.1 s", c.name)
			}
		})
	}
}

func TestChordModesSoundThenReleaseToSilence(t *testing.T) {
	preset := theory.VoiceChord(theory.MustParseChord(ChordPresets()[0]), nil)
	for _, mode := range []ChordMode{ChordPad, ChordKeys} {
		t.Run(mode.String(), func(t *testing.T) {
			g, err := NewToneGen(mode.toneType())
			if err != nil {
				t.Fatal(err)
			}
			c := newChordLayer(g)
			c.trigger(&preset, 0, 0, 1)
			held := runFloat(secs(1), func() float64 {
				l, r := c.next()
				if math.IsNaN(l) || math.IsNaN(r) || math.IsInf(l, 0) || math.IsInf(r, 0) {
					t.Fatalf("%v chord produced non-finite output", mode)
				}
				return l
			})
			if peakOf(held) < 0.01 {
				t.Fatalf("%v chord too quiet: peak %v", mode, peakOf(held))
			}
			c.releaseAll()
			tail := runFloat(secs(6), func() float64 {
				l, _ := c.next()
				return l
			})
			requireFinite(t, mode.String(), tail)
			// The SVF state decays into denormals (about 1e-323), which is inaudible.
			if peakOf(tail[len(tail)-secs(0.5):]) > 1e-9 {
				t.Fatalf("%v chord not silent after release", mode)
			}
			for i := range c.slots {
				if c.slots[i].active {
					t.Fatalf("%v voice %d still active after release", mode, i)
				}
			}
		})
	}
}
