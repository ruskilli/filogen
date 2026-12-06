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
