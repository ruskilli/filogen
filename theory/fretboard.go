package theory

import "sync"

// Standard tunings as open-string MIDI notes, in string order (the order the
// strum plays them in: Voicing.Notes lists the sounding strings in this order).
var (
	// TuningGuitar is standard guitar tuning E2 A2 D3 G3 B3 E4.
	TuningGuitar = []int{40, 45, 50, 55, 59, 64}
	// TuningUkulele is re-entrant soprano/concert ukulele tuning G4 C4 E4 A4.
	TuningUkulele = []int{67, 60, 64, 69}
	// TuningBaritoneUke is baritone ukulele tuning D3 G3 B3 E4.
	TuningBaritoneUke = []int{50, 55, 59, 64}
)

// maxStrings is the most strings a FretboardVoicer handles.
const maxStrings = 8

// Muted marks a string that is not played in Shape.Frets.
const Muted int8 = -1

// Shape is one playable fingering: the fret of every string, or Muted.
type Shape struct {
	Frets   [maxStrings]int8
	Strings int // number of strings of the instrument
}

// FretboardVoicer voices chords as playable shapes on a fretted, strung
// instrument of any tuning. It implements Voicer.
//
// A shape has a fretted span of at most four frets, at most four fingers (a
// barre counts as one), only chord tones, and sounds a contiguous run of
// strings (mutes only at the ends). With a monotonic tuning (guitar) the
// lowest sounding string must hold the root or the slash bass; with a
// re-entrant tuning (ukulele) the lowest-pitched note only prefers it. Among
// the shapes the cheapest wins: complete chords, else dropping the fifth,
// then the root, then extensions (the order of ReduceChord); open strings in
// low positions; few fingers and mutes; and, when there is a previous
// voicing, shapes close to it. Ties go to the first shape found, so the
// result is deterministic.
//
// Results are cached per chord, voice limit and previous voicing, so calling
// Voice on every chord change is cheap after the first time. Voice is safe
// for concurrent use. Build one with NewFretboardVoicer or a preset.
type FretboardVoicer struct {
	name    string
	tuning  [maxStrings]int
	strings int
	maxFret int
	ascend  bool // open strings ascend in pitch (not re-entrant)

	mu    sync.Mutex
	cache map[fretKey]fretResult
}

type fretKey struct {
	root, count, bass int
	intervals         [MaxChordTones]int
	hasBass           bool
	maxNotes          int
	prev              Voicing
	hasPrev           bool
}

type fretResult struct {
	shape Shape
	v     Voicing
}

const fretCacheLimit = 8192

// NewFretboardVoicer builds a voicer for the given open-string notes (MIDI,
// in string order, at most 8) allowing frets up to maxFret (12 when
// maxFret <= 0).
func NewFretboardVoicer(name string, tuning []int, maxFret int) *FretboardVoicer {
	f := &FretboardVoicer{name: name, maxFret: maxFret, cache: map[fretKey]fretResult{}}
	if maxFret <= 0 {
		f.maxFret = 12
	}
	f.strings = min(len(tuning), maxStrings)
	copy(f.tuning[:], tuning[:f.strings])
	f.ascend = true
	for i := 1; i < f.strings; i++ {
		if f.tuning[i] < f.tuning[i-1] {
			f.ascend = false
		}
	}
	return f
}

// GuitarVoicer returns the standard-tuned guitar voicer.
func GuitarVoicer() *FretboardVoicer { return NewFretboardVoicer("guitar", TuningGuitar, 12) }

// UkuleleVoicer returns the re-entrant G C E A ukulele voicer.
func UkuleleVoicer() *FretboardVoicer { return NewFretboardVoicer("ukulele", TuningUkulele, 12) }

// BaritoneUkeVoicer returns the D G B E baritone ukulele voicer.
func BaritoneUkeVoicer() *FretboardVoicer {
	return NewFretboardVoicer("baritone", TuningBaritoneUke, 12)
}

// Name returns the instrument name given at construction.
func (f *FretboardVoicer) Name() string { return f.name }

// Strings returns the number of strings.
func (f *FretboardVoicer) Strings() int { return f.strings }

// Tuning returns the open-string MIDI notes.
func (f *FretboardVoicer) Tuning() []int { return append([]int(nil), f.tuning[:f.strings]...) }

// Voice implements Voicer: the best shape for c as notes in string order
// (muted strings omitted).
func (f *FretboardVoicer) Voice(c Chord, prev *Voicing, maxNotes int) Voicing {
	_, v := f.lookup(c, prev, maxNotes)
	return v
}

// Shape returns the fingering Voice would use: the fret of every string
// (Muted for silent ones), so a caller can keep string indices.
func (f *FretboardVoicer) Shape(c Chord, prev *Voicing, maxNotes int) Shape {
	s, _ := f.lookup(c, prev, maxNotes)
	return s
}

func (f *FretboardVoicer) lookup(c Chord, prev *Voicing, maxNotes int) (Shape, Voicing) {
	c = c.Sanitized()
	maxNotes = max(1, min(maxNotes, f.strings))
	k := fretKey{root: c.Root, count: c.Count, bass: c.Bass, intervals: c.Intervals, hasBass: c.HasBass, maxNotes: maxNotes}
	if prev != nil {
		k.prev, k.hasPrev = *prev, true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if r, ok := f.cache[k]; ok {
		return r.shape, r.v
	}
	var r fretResult
	if c.Count > 0 {
		r.shape = f.search(c, k.prev.All(), maxNotes)
		for s := 0; s < f.strings; s++ {
			if fr := r.shape.Frets[s]; fr >= 0 {
				r.v.Notes[r.v.Count] = f.tuning[s] + int(fr)
				r.v.Count++
			}
		}
	} else {
		r.shape.Strings = f.strings
		for i := range r.shape.Frets {
			r.shape.Frets[i] = Muted
		}
	}
	if len(f.cache) >= fretCacheLimit {
		clear(f.cache)
	}
	f.cache[k] = r
	return r.shape, r.v
}

// toneWeight is the cost of leaving out a chord tone, by interval above the
// root (mod 12), in ReduceChord's drop order: fifth first, thirds last.
var toneWeight = [12]float64{
	0: 8, 1: 34, 2: 14, 3: 50, 4: 50, 5: 18, 6: 26, 7: 4, 8: 30, 9: 22, 10: 38, 11: 42,
}

// fretSearch is the state of one shape search.
type fretSearch struct {
	f        *FretboardVoicer
	maxNotes int
	prev     []int
	allowed  [12]bool    // pitch class is a chord tone or the slash bass
	ival     [12]int     // interval above the root of pitch class pc (chord tones)
	need     [12]float64 // weight of each chord tone that should be present
	bassPC   int
	slash    bool
	relax    bool // bass rule is a cost, not a requirement

	cur     [maxStrings]int8
	best    Shape
	bestC   float64
	found   bool
	options [maxStrings][24]int8
	nopt    [maxStrings]int
}

func (f *FretboardVoicer) search(c Chord, prev []int, maxNotes int) Shape {
	s := &fretSearch{f: f, maxNotes: maxNotes, prev: prev, bassPC: c.BassPC()}
	s.slash = c.HasBass && PitchClass(c.Bass) != PitchClass(c.Root)
	for i := 0; i < c.Count; i++ {
		iv := c.Intervals[i] % 12
		pc := PitchClass(c.Root + iv)
		s.allowed[pc] = true
		s.ival[pc] = iv
		s.need[pc] = toneWeight[iv]
	}
	if c.HasBass {
		s.allowed[s.bassPC] = true
	}
	s.prepare()
	for s.relax = false; ; s.relax = true {
		s.dfs(0, 0, 0, 99, 0)
		if s.found || s.relax {
			break
		}
	}
	if !s.found {
		for i := range s.best.Frets {
			s.best.Frets[i] = Muted
		}
	}
	s.best.Strings = f.strings
	return s.best
}

// prepare lists, per string, the frets whose note is allowed (plus Muted).
func (s *fretSearch) prepare() {
	f := s.f
	for i := 0; i < f.strings; i++ {
		n := 0
		s.options[i][n] = Muted
		n++
		for fr := 0; fr <= f.maxFret && n < len(s.options[i]); fr++ {
			if s.allowed[PitchClass(f.tuning[i]+fr)] {
				s.options[i][n] = int8(fr)
				n++
			}
		}
		s.nopt[i] = n
	}
	for i := range s.cur {
		s.cur[i] = Muted
	}
}

// dfs picks a fret for string i. phase: 0 before the first sounding string,
// 1 while sounding, 2 after the run ended. lo/hi bound the fretted frets
// (lo = 99 when none); sounding counts sounding strings so far.
func (s *fretSearch) dfs(i, phase, sounding, lo, hi int) {
	if i == s.f.strings {
		if sounding > 0 {
			s.eval()
		}
		return
	}
	for k := 0; k < s.nopt[i]; k++ {
		fr := s.options[i][k]
		if fr == Muted {
			s.cur[i] = Muted
			np := phase
			if phase == 1 {
				np = 2
			}
			s.dfs(i+1, np, sounding, lo, hi)
			continue
		}
		if phase == 2 || sounding >= s.maxNotes {
			break
		}
		nlo, nhi := lo, hi
		if fr > 0 {
			nlo, nhi = min(lo, int(fr)), max(hi, int(fr))
			if nhi-nlo > 3 {
				continue
			}
		}
		s.cur[i] = fr
		s.dfs(i+1, 1, sounding+1, nlo, nhi)
	}
	s.cur[i] = Muted
}

// eval costs the complete shape in s.cur and keeps it when it is the best.
func (s *fretSearch) eval() {
	f := s.f
	var (
		present  [12]int
		notes    [maxStrings]int
		sounding int
		fretted  int
		open     int
		muted    int
		minFret  = 99
		lowPitch = 1 << 30
		cost     float64
	)
	for i := 0; i < f.strings; i++ {
		fr := int(s.cur[i])
		if fr < 0 {
			muted++
			continue
		}
		p := f.tuning[i] + fr
		notes[sounding] = p
		sounding++
		present[PitchClass(p)]++
		lowPitch = min(lowPitch, p)
		if fr == 0 {
			open++
		} else {
			fretted++
			minFret = min(minFret, fr)
		}
	}

	// Fingers: one per fretted note, except that the notes on the lowest
	// fret can be barred when no open string lies between the outermost of
	// them. A barre is only used when it saves fingers; two notes on one
	// fret with an open string between them are unplayable in practice.
	if fretted > 0 {
		atMin, barreLo, barreHi := 0, -1, -1
		for i := 0; i < f.strings; i++ {
			if int(s.cur[i]) == minFret {
				atMin++
				if barreLo < 0 {
					barreLo = i
				}
				barreHi = i
			}
		}
		openBetween := false
		for i := barreLo; i <= barreHi; i++ {
			if s.cur[i] == 0 {
				openBetween = true
			}
		}
		fingers := fretted
		switch {
		case atMin >= 2 && openBetween:
			cost += 6
		case atMin >= 2 && fingers > 4:
			fingers = fretted - atMin + 1
			cost += 1.5
		}
		if fingers > 4 {
			return
		}
		cost += 0.5*float64(minFret) + 0.3*float64(fretted)
	}
	if minFret <= 5 {
		cost -= 0.6 * float64(open)
	}
	cost += 1.3 * float64(muted)

	// Bass rule: the lowest sounding pitch holds the root or the slash bass.
	if PitchClass(lowPitch) != s.bassPC {
		switch {
		case f.ascend && !s.relax:
			return
		case f.ascend:
			cost += 15
		case s.slash:
			cost += 8
		default:
			cost += 1.5
		}
	}

	// Missing chord tones, doubled guide tones and unisons.
	for pc := 0; pc < 12; pc++ {
		if s.need[pc] > 0 && present[pc] == 0 {
			cost += s.need[pc]
		}
		if present[pc] > 1 {
			if iv := s.ival[pc]; s.allowedTone(pc) && f.ascend && (iv == 3 || iv == 4 || iv == 10 || iv == 11) {
				cost += 0.8 * float64(present[pc]-1)
			}
		}
	}
	unison := 3.0
	if !f.ascend {
		unison = 0.3 // re-entrant tunings double notes by design
	}
	for a := 0; a < sounding; a++ {
		for b := a + 1; b < sounding; b++ {
			if notes[a] == notes[b] {
				cost += unison
			}
		}
	}

	// Voice leading: stay near the previous voicing.
	if len(s.prev) > 0 {
		cost += 0.12 * (nearestDistance(notes[:sounding], s.prev) + nearestDistance(s.prev, notes[:sounding]))
	}
	// Tie-break toward lower frets, deterministically.
	for i := 0; i < f.strings; i++ {
		if s.cur[i] > 0 {
			cost += 0.001 * float64(s.cur[i])
		}
	}
	if !s.found || cost < s.bestC-1e-9 {
		s.found, s.bestC = true, cost
		for i := range s.best.Frets {
			s.best.Frets[i] = Muted
		}
		copy(s.best.Frets[:], s.cur[:f.strings])
	}
}

// allowedTone reports whether pc is a chord tone (not just the slash bass).
func (s *fretSearch) allowedTone(pc int) bool { return s.need[pc] > 0 }
