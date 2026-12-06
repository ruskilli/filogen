package engine

// SwingGrid selects which note pairs are swung.
type SwingGrid int

const (
	// Swing16 swings consecutive 16th notes: within each pair of steps
	// (2k, 2k+1) the odd step lands at fraction p of the pair.
	Swing16 SwingGrid = iota
	// Swing8 swings 8th notes: within each beat the off-beat 8th (step 2 of
	// the beat) lands at fraction p of the beat and the 16ths around it are
	// stretched proportionally (piecewise-linear time warp of the beat).
	Swing8
)

func (g SwingGrid) String() string {
	if g == Swing8 {
		return "8th"
	}
	return "16th"
}

// ParseSwingGrid converts "8th" or "16th" to a SwingGrid.
func ParseSwingGrid(s string) (SwingGrid, bool) {
	switch s {
	case "8th":
		return Swing8, true
	case "16th":
		return Swing16, true
	}
	return Swing16, false
}

// swingFraction maps the 0..1 swing knob to the position p of the swung
// off-beat inside its pair: 0 -> 0.5 (straight), 2/3 -> 2/3 (triplet),
// 1 -> 0.75 (3:1 dotted). This is the MPC 50-75% range on a 0-100% knob.
func swingFraction(swing float64) float64 { return 0.5 + 0.25*swing }

// StepOffsetSamples returns the start time, in samples, of the given step
// counted from step 0 of bar 0 (step may exceed one bar; it is not wrapped).
// Beats (every 4 steps) always land exactly on the grid, so swing never
// changes bar length or beat starts.
//
// Swing16: pair index n = step/2; offset = (n + (step%2)*p) * 2 sixteenths.
// Swing8: within a beat, x = (step%4)/4 maps to x/0.5*p for x < 0.5 and to
// p + (x-0.5)/0.5*(1-p) otherwise; offset = (beat + warped x) * beat length.
func StepOffsetSamples(bpm float64, step int, swing float64, grid SwingGrid) float64 {
	p := swingFraction(swing)
	sixteenth := 60 / bpm / 4 * SampleRate
	if grid == Swing8 {
		beat, k := step/4, step%4
		x := float64(k) / 4
		w := x / 0.5 * p
		if x >= 0.5 {
			w = p + (x-0.5)/0.5*(1-p)
		}
		return (float64(beat) + w) * 4 * sixteenth
	}
	pair, k := step/2, step%2
	return (float64(pair) + float64(k)*p) * 2 * sixteenth
}

// StepDurationSamples returns the length in samples from the start of step
// to the start of the following step under the given swing.
func StepDurationSamples(bpm float64, step int, swing float64, grid SwingGrid) float64 {
	return StepOffsetSamples(bpm, step+1, swing, grid) - StepOffsetSamples(bpm, step, swing, grid)
}

// sequencer produces step events with swing and tempo-change tolerance.
type sequencer struct {
	untilNext float64 // samples until the next step fires
	next      int     // index (0..63) of the next step to fire
}

func (s *sequencer) reset() { *s = sequencer{} }

// tick advances one sample and reports a step index (0..63) when one fires.
func (s *sequencer) tick(bpm, swing float64, grid SwingGrid) (int, bool) {
	fired := false
	idx := 0
	if s.untilNext <= 0 {
		idx, fired = s.next, true
		s.untilNext += StepDurationSamples(bpm, idx, swing, grid)
		s.next = (s.next + 1) % (StepsPerBar * BarsPerLoop)
	}
	s.untilNext--
	return idx, fired
}
