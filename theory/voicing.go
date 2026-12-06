package theory

import "math"

// Voicing register: the upper structure lives in roughly C3..C5 and a slash
// bass sits in C2..B2, always below it.
const (
	upperLow  = 48 // lowest allowed bottom note of the upper structure (C3)
	upperTop  = 72 // soft ceiling for the top note (C5)
	bassBase  = 36 // slash bass pitch class 0 (C2)
	voiceMid  = 61.0
	maxVoices = MaxChordTones + 1
)

// Voicing is a chord rendered as concrete MIDI notes, ascending. When HasBass
// is set, Notes[0] is the slash bass and the rest is the upper structure.
type Voicing struct {
	Notes   [maxVoices]int
	Count   int
	HasBass bool
}

// All returns the sounding notes, lowest first.
func (v *Voicing) All() []int { return v.Notes[:v.Count] }

// Upper returns the notes above the slash bass (all notes if there is none).
func (v *Voicing) Upper() []int {
	if v.HasBass {
		return v.Notes[1:v.Count]
	}
	return v.Notes[:v.Count]
}

// VoiceChord voices c in a mid register. prev, when non-nil, is the previous
// voicing: among all inversions and octaves the one with the least total
// movement from prev wins. Without prev the voicing nearest the register
// centre is chosen. The result is deterministic.
func VoiceChord(c Chord, prev *Voicing) Voicing {
	c = c.Sanitized()
	var out Voicing
	n := c.Count
	if n == 0 {
		return out
	}
	var prevUp []int
	if prev != nil {
		prevUp = prev.Upper()
	}
	best := math.Inf(1)
	var cand [MaxChordTones]int
	for r := 0; r < n; r++ {
		low := PitchClass(c.Root + c.Intervals[r])
		start := upperLow + PitchClass(low-upperLow)
		for _, shift := range [2]int{0, 12} {
			cand[0] = start + shift
			for j := 1; j < n; j++ {
				pc := PitchClass(c.Root + c.Intervals[(r+j)%n])
				d := PitchClass(pc - cand[j-1])
				if d == 0 {
					d = 12
				}
				cand[j] = cand[j-1] + d
			}
			cost := voicingCost(cand[:n], prevUp)
			if cost < best {
				best = cost
				copy(out.Notes[:], cand[:n])
				out.Count = n
			}
		}
	}
	if c.HasBass {
		copy(out.Notes[1:], out.Notes[:out.Count])
		out.Notes[0] = bassBase + c.Bass
		out.Count++
		out.HasBass = true
	}
	return out
}

func voicingCost(notes, prev []int) float64 {
	sum := 0
	for _, x := range notes {
		sum += x
	}
	cost := 0.15 * math.Abs(float64(sum)/float64(len(notes))-voiceMid)
	if top := notes[len(notes)-1]; top > upperTop {
		cost += 4 * float64(top-upperTop)
	}
	if len(prev) == 0 {
		return cost
	}
	return cost + nearestDistance(notes, prev) + nearestDistance(prev, notes)
}

// nearestDistance sums, for every note in a, the distance to the closest note in b.
func nearestDistance(a, b []int) float64 {
	total := 0
	for _, x := range a {
		m := 1 << 30
		for _, y := range b {
			d := x - y
			if d < 0 {
				d = -d
			}
			m = min(m, d)
		}
		total += m
	}
	return float64(total)
}

// VoiceLoop voices a looping progression into dst (len(dst) >= len(chords)),
// leading each chord from the previous one and the first from the last, so the
// loop point is as smooth as the rest. It does not allocate.
func VoiceLoop(dst []Voicing, chords []Chord) {
	n := len(chords)
	if n == 0 {
		return
	}
	var prev *Voicing
	for pass := 0; pass < 2; pass++ {
		for i, c := range chords {
			dst[i] = VoiceChord(c, prev)
			prev = &dst[i]
		}
	}
}

// Voicer turns a chord symbol into concrete MIDI notes for one kind of
// instrument. It is the hook that lets non-keyboard instruments (guitar,
// ukulele, mallets) bring their own voicings: the engine's chord layer asks
// the tone generator's Voicer for the notes and plays them in order.
//
// Contract of Voice:
//   - at most maxNotes notes (Voicing.Count <= maxNotes), deterministic and
//     allocation-free;
//   - Voicing.Notes lists the notes in strum order: the lowest-sounding
//     string first. A keyboard voicing is therefore ascending; a re-entrant
//     ukulele voicing may not be (G C E A). The engine strums Notes[0] first
//     for a down-strum and Notes[Count-1] first for an up-strum, and spreads
//     the notes left to right in the same order;
//   - prev is the previous voicing this instrument played (nil for the
//     first): use it for voice leading or for staying in one fret position.
type Voicer interface {
	Name() string
	Voice(c Chord, prev *Voicing, maxNotes int) Voicing
}

// KeyboardVoicer is the keyboard voicing: VoiceChord with voice leading,
// after reducing the chord to maxNotes with ReduceChord.
type KeyboardVoicer struct{}

// Name returns "keyboard".
func (KeyboardVoicer) Name() string { return "keyboard" }

// Voice voices c in the keyboard register using at most maxNotes notes
// (the slash bass counts as one).
func (KeyboardVoicer) Voice(c Chord, prev *Voicing, maxNotes int) Voicing {
	c = c.Sanitized()
	maxNotes = max(1, maxNotes)
	if c.HasBass && maxNotes == 1 {
		c.HasBass, c.Root, c.Count = false, c.Bass, 1
		c.Intervals = [MaxChordTones]int{}
	}
	upper := maxNotes
	if c.HasBass {
		upper--
	}
	return VoiceChord(ReduceChord(c, upper), prev)
}

// reduceOrder lists the intervals above the root (semitones mod 12) in the
// order ReduceChord drops them: perfect fifth, root, 9th/sus2, 11th/sus4,
// 13th/6th, tritone, #5/b13, b9, minor 7th, major 7th, minor 3rd, major 3rd.
var reduceOrder = [12]int{7, 0, 2, 5, 9, 6, 8, 1, 10, 11, 3, 4}

// ReduceChord returns c with at most maxTones chord tones. Tones are dropped
// by interval above the root, in this order, until the chord fits: perfect
// fifth, root, 9th/sus2, 11th/sus4, 13th/6th, tritone, #5/b13, b9, then
// the sevenths and finally the thirds. The guide tones (3rd and 7th) therefore
// survive longest. maxTones 1 keeps only the root. The slash bass is not touched.
func ReduceChord(c Chord, maxTones int) Chord {
	c = c.Sanitized()
	maxTones = max(1, maxTones)
	if c.Count <= maxTones {
		return c
	}
	if maxTones == 1 {
		c.Intervals = [MaxChordTones]int{}
		c.Count = 1
		return c
	}
	for _, drop := range reduceOrder {
		for c.Count > maxTones {
			idx := -1
			for i := 0; i < c.Count; i++ {
				if c.Intervals[i]%12 == drop {
					idx = i
					break
				}
			}
			if idx < 0 {
				break
			}
			copy(c.Intervals[idx:c.Count], c.Intervals[idx+1:c.Count])
			c.Count--
			c.Intervals[c.Count] = 0
		}
		if c.Count <= maxTones {
			break
		}
	}
	return c
}
