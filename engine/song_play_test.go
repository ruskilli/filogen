package engine

import (
	"math"
	"reflect"
	"sync"
	"testing"

	"github.com/ruskilli/filogen/engine/instruments/bass"
	"github.com/ruskilli/filogen/theory"
)

const (
	tKick = 1
	tBass = 2
	tKeys = 3
)

// testSong returns a dry song (no swing, no effects) with the given channel
// and row counts and a kick, a pure-sine bass and a chords instrument.
func testSong(channels, rows int) *Song {
	bassIn := NewInstrument(tBass, "bass", TypeBass)
	bassIn.Params = normalizeInstrumentParams(TypeBass, map[string]float64{
		"waveform": float64(Sine), "cutoff": 12000, "resonance": 0, "envAmount": 0,
		"decay": 3, "level": 1,
	})
	s := &Song{
		BPM: 80, RowsPerBeat: 4, SwingGrid: Swing16,
		Channels: make([]ChannelSettings, channels),
		Instruments: []Instrument{
			NewInstrument(tKick, "kick", TypeKick), bassIn, NewInstrument(tKeys, "keys", TypeChords),
		},
		Patterns: []*TrackPattern{NewTrackPattern(0, rows, channels)},
		Order:    []int{0},
	}
	return s
}

func put(s *Song, row, ch int, c Cell) { s.Patterns[0].Cells[row][ch] = c }

func noteOn(n int16, instr uint8, fx byte, param uint8) Cell {
	c := NoteCell(n, instr)
	c.Fx, c.FxParam = fx, param
	return c
}

func fxCell(fx byte, param uint8) Cell {
	c := EmptyCell()
	c.Fx, c.FxParam = fx, param
	return c
}

func render(t *testing.T, s *Song, frames int) [][2]float32 {
	t.Helper()
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.Play()
	return e.Render(frames)
}

func rowSamples(bpm float64) float64 { return 60 / bpm / 4 * SampleRate }

// freqOf estimates the frequency of out[from:to] (left channel) from its
// positive-going zero crossings.
func freqOf(out [][2]float32, from, to int) float64 {
	n := 0
	var first, last int
	for i := from + 1; i < to; i++ {
		if out[i-1][0] <= 0 && out[i][0] > 0 {
			if n == 0 {
				first = i
			}
			last = i
			n++
		}
	}
	if n < 2 {
		return 0
	}
	return float64(n-1) * SampleRate / float64(last-first)
}

func chPeak(out [][2]float32, from, to int, ch int) float64 {
	var p float64
	for i := from; i < to; i++ {
		p = math.Max(p, math.Abs(float64(out[i][ch])))
	}
	return p
}

func TestNoteStartsOnItsRowWithSwing(t *testing.T) {
	for _, row := range []int{4, 5} { // even and swung odd row
		s := testSong(1, 16)
		s.Swing = 0.6
		put(s, row, 0, Cell{Note: 60, Instr: tKick, Vol: VolNone})
		out := render(t, s, SampleRate)
		want := RowOffsetSamples(80, 4, row, 0.6, Swing16)
		got := -1
		for i, f := range out {
			if math.Abs(float64(f[0])) > 1e-3 {
				got = i
				break
			}
		}
		if got < 0 || math.Abs(float64(got)-want) > 40 {
			t.Fatalf("row %d: onset at %d, want about %.0f", row, got, want)
		}
	}
}

func TestNoteOffReleasesNote(t *testing.T) {
	mk := func(off bool) *Song {
		s := testSong(1, 16)
		put(s, 0, 0, NoteCell(57, tBass))
		if off {
			put(s, 4, 0, Cell{Note: NoteOff, Vol: VolNone})
		}
		return s
	}
	row := int(rowSamples(80))
	held, released := render(t, mk(false), 8*row), render(t, mk(true), 8*row)
	late := func(o [][2]float32) float64 { return chPeak(o, 6*row, 8*row, 0) }
	if late(held) < 0.05 || late(released) > 1e-3 {
		t.Fatalf("held tail %v, released tail %v", late(held), late(released))
	}
	if chPeak(held, 2*row, 3*row, 0) != 0 && math.Abs(chPeak(released, 2*row, 3*row, 0)-chPeak(held, 2*row, 3*row, 0)) > 1e-4 {
		t.Fatal("note differs before the NoteOff row")
	}
}

func TestVolumeColumnAndCxx(t *testing.T) {
	peak := func(c Cell) float64 {
		s := testSong(1, 16)
		put(s, 0, 0, c)
		return chPeak(render(t, s, 4000), 0, 4000, 0)
	}
	full := peak(Cell{Note: 60, Instr: tKick, Vol: VolNone})
	half := peak(Cell{Note: 60, Instr: tKick, Vol: 32})
	cxx := peak(noteOn(60, tKick, 'C', 0x20))
	if r := half / full; math.Abs(r-0.5) > 0.03 {
		t.Fatalf("vol 32/64 gave ratio %v", r)
	}
	if r := cxx / full; math.Abs(r-0.5) > 0.03 {
		t.Fatalf("C20 gave ratio %v", r)
	}
}

func TestVolumeSlideAxy(t *testing.T) {
	mk := func(slide bool) *Song {
		s := testSong(1, 16)
		put(s, 0, 0, NoteCell(57, tBass))
		if slide {
			for r := 1; r < 4; r++ {
				put(s, r, 0, fxCell('A', 0x04)) // down 4/64 per tick
			}
		}
		return s
	}
	row := int(rowSamples(80))
	flat, slid := render(t, mk(false), 6*row), render(t, mk(true), 6*row)
	// after 3 rows of 5 ticks the volume is 64-60=4 of 64
	r := chPeak(slid, 4*row, 5*row, 0) / chPeak(flat, 4*row, 5*row, 0)
	if r > 0.12 || r < 0.02 {
		t.Fatalf("volume after slide is %v of full", r)
	}
	up := testSong(1, 16)
	put(up, 0, 0, Cell{Note: 57, Instr: tBass, Vol: 8})
	put(up, 1, 0, fxCell('A', 0x40))
	put(up, 2, 0, fxCell('A', 0x40))
	o := render(t, up, 5*row)
	if chPeak(o, 3*row, 4*row, 0) < 3*chPeak(o, 0, row, 0) {
		t.Fatal("A4y should slide the volume up")
	}
}

func TestPitchEffectsMoveInRightDirection(t *testing.T) {
	row := int(rowSamples(80))
	pitch := func(fx byte, param uint8, rows int) (start, end float64) {
		s := testSong(1, 16)
		put(s, 0, 0, NoteCell(45, tBass)) // 110 Hz
		for r := 1; r <= rows; r++ {
			put(s, r, 0, fxCell(fx, param))
		}
		out := render(t, s, (rows+2)*row)
		return freqOf(out, row/4, row-row/8), freqOf(out, rows*row+row/2, (rows+1)*row-row/8)
	}
	if a, b := pitch('1', 0x20, 2); !(b > a*1.2) {
		t.Fatalf("1xx did not slide up: %v -> %v", a, b)
	}
	if a, b := pitch('2', 0x20, 2); !(b < a*0.85) {
		t.Fatalf("2xx did not slide down: %v -> %v", a, b)
	}
}

func TestTonePortamentoReachesTarget(t *testing.T) {
	row := int(rowSamples(80))
	s := testSong(1, 16)
	put(s, 0, 0, NoteCell(45, tBass))
	put(s, 1, 0, noteOn(57, tBass, '3', 0xFF)) // one octave up, fast
	out := render(t, s, 5*row)
	start, end := freqOf(out, row/4, row-row/8), freqOf(out, 3*row, 4*row)
	if math.Abs(start-110) > 6 || math.Abs(end-220) > 10 {
		t.Fatalf("portamento went %v -> %v Hz, want 110 -> 220", start, end)
	}
	// without a retrigger the amplitude envelope keeps going
	if chPeak(out, row, 2*row, 0) == 0 {
		t.Fatal("silent")
	}
}

func TestArpeggioCyclesThroughOffsets(t *testing.T) {
	row := int(rowSamples(80))
	s := testSong(1, 16)
	put(s, 0, 0, noteOn(57, tBass, '0', 0x47)) // A3 220 Hz, +4 and +7
	out := render(t, s, 2*row)
	tick := row / DefaultSpeed
	// skip the first few ms of each tick (the glide-free jump settles instantly)
	f := func(k int) float64 { return freqOf(out, k*tick+tick/5, (k+1)*tick-tick/10) }
	want := []float64{220, 220 * math.Exp2(4.0/12), 220 * math.Exp2(7.0/12)}
	for k := 0; k < 6; k++ {
		if got := f(k); math.Abs(got/want[k%3]-1) > 0.08 {
			t.Fatalf("tick %d: %v Hz, want %v", k, got, want[k%3])
		}
	}
}

// positions renders sample by sample and returns every distinct (order,row)
// position with the sample it first appeared at.
type posAt struct{ ord, row, at int }

func positions(e *Engine, samples int) []posAt {
	var out []posAt
	var one [1][2]float32
	last := posAt{-9, -9, 0}
	for i := 0; i < samples; i++ {
		e.renderChunk(one[:])
		o, _, r := e.Position()
		if o != last.ord || r != last.row {
			last = posAt{o, r, i}
			out = append(out, last)
		}
	}
	return out
}

func twoPatternSong() *Song {
	s := testSong(1, 16)
	s.Patterns = append(s.Patterns, NewTrackPattern(1, 16, 1))
	s.Order = []int{0, 1}
	return s
}

func TestPatternBreakAndOrderLoop(t *testing.T) {
	s := twoPatternSong()
	put(s, 3, 0, fxCell('D', 5))
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.Play()
	ps := positions(e, int(rowSamples(80)*40))
	want := [][2]int{{0, 0}, {0, 1}, {0, 2}, {0, 3}, {1, 5}, {1, 6}}
	for i, w := range want {
		if ps[i].ord != w[0] || ps[i].row != w[1] {
			t.Fatalf("position %d = (%d,%d), want %v (all %v)", i, ps[i].ord, ps[i].row, w, ps)
		}
	}
	// pattern 1 plays to its end and the order list loops back to 0/0
	var sawLoop bool
	for i := 1; i < len(ps); i++ {
		if ps[i-1].ord == 1 && ps[i-1].row == 15 && ps[i].ord == 0 && ps[i].row == 0 {
			sawLoop = true
		}
	}
	if !sawLoop {
		t.Fatalf("order list did not loop: %v", ps)
	}
	if _, pat, _ := e.Position(); pat != 0 && pat != 1 {
		t.Fatalf("pattern ID %d", pat)
	}
}

func TestPositionJumpBxx(t *testing.T) {
	s := twoPatternSong()
	put(s, 2, 1-1, fxCell('B', 1))
	e := New()
	_ = e.SetSong(s)
	e.Play()
	ps := positions(e, int(rowSamples(80)*6))
	if ps[3].ord != 1 || ps[3].row != 0 {
		t.Fatalf("B01 did not jump: %v", ps)
	}
}

func TestSetTempoFxx(t *testing.T) {
	s := testSong(1, 16)
	put(s, 0, 0, fxCell('F', 120))
	e := New()
	_ = e.SetSong(s)
	e.Play()
	ps := positions(e, int(rowSamples(120)*6))
	if d, want := float64(ps[2].at-ps[1].at), rowSamples(120); math.Abs(d-want) > 2 {
		t.Fatalf("row length %v after F78, want %v", d, want)
	}
	if got := e.Params().Tempo; got != 80 {
		t.Fatalf("Fxx must not change the song BPM, got %v", got)
	}
}

func TestAnyChannelCountRenders(t *testing.T) {
	for _, n := range []int{1, 12} {
		s := testSong(n, 16)
		for ch := 0; ch < n; ch++ {
			put(s, 0, ch, Cell{Note: 60, Instr: tKick, Vol: VolNone})
		}
		out := render(t, s, 4000)
		if p, _, finite := stats(out); !finite || p == 0 || p > 1 {
			t.Fatalf("%d channels: peak %v finite %v", n, p, finite)
		}
	}
}

func TestChordCellsAndStrum(t *testing.T) {
	s := testSong(1, 16)
	put(s, 0, 0, Cell{Chord: theory.MustParseChord("Dm9"), Instr: tKeys, Vol: VolNone, Fx: 'S', FxParam: 20})
	e := New()
	_ = e.SetSong(s)
	e.Play()
	e.Render(2000)
	v := e.chans[0].voices[0].chord
	var delays []int
	for i := range v.slots {
		if v.slots[i].active {
			delays = append(delays, v.slots[i].delay)
		}
	}
	if len(delays) != 5 {
		t.Fatalf("Dm9 has %d sounding notes, want 5", len(delays))
	}
	if c := e.CurrentChord().String(); c != "Dm9" {
		t.Fatalf("CurrentChord = %q", c)
	}
}

func TestChordPushPlaysNextBarChordInGridView(t *testing.T) {
	var pat Pattern
	pat.Progression = DefaultPattern().Progression
	pat.ChordSteps[15] = ChordStep{On: true, Length: 1, Push: true}
	e := chordOnlyEngine(pat)
	e.UpdateParams(func(p *Params) { p.Swing = 0 })
	e.Render(15*int(60/e.Params().Tempo/4*SampleRate) + 2000) // just past step 15
	if c := e.CurrentChord().String(); c != "G13" {
		t.Fatalf("push played %q, want bar 2's chord G13", c)
	}
}

func TestBassFollowsSlashBass(t *testing.T) {
	var pat Pattern
	pat.Bass[0] = BassStep{On: true}
	pat.Progression[0] = theory.MustParseChord("Cmaj7/G")
	e := New()
	e.SetPattern(pat)
	e.Play()
	e.Render(1000)
	b := e.chans[ChanBass].voices[0].bass
	if want := 36.0 + 7; bassField(b, "tgt") != want {
		t.Fatalf("bass target %v, want G (%v)", bassField(b, "tgt"), want)
	}
}

func TestFilterCutoffL(t *testing.T) {
	s := testSong(1, 16)
	put(s, 0, 0, noteOn(45, tBass, 'L', 0x00))
	e := New()
	_ = e.SetSong(s)
	e.Play()
	e.Render(100)
	if c := reflect.ValueOf(e.chans[0].voices[0].bass).Elem().FieldByName("p").FieldByName("Cutoff").Float(); math.Abs(c-60) > 0.01 {
		t.Fatalf("L00 cutoff %v, want 60", c)
	}
}

func TestRowOffsetGeneralisesToRowsPerBeat(t *testing.T) {
	// 8 rows per beat: Swing16 delays odd rows within the pair
	u := 60.0 / 100 / 8 * SampleRate
	if got := RowOffsetSamples(100, 8, 1, 1, Swing16); math.Abs(got-1.5*u) > 1e-6 {
		t.Fatalf("got %v want %v", got, 1.5*u)
	}
	if got := RowOffsetSamples(100, 8, 8, 0.7, Swing8); math.Abs(got-8*u) > 1e-6 {
		t.Fatalf("beat start moved: %v", got)
	}
	if got, want := StepOffsetSamples(90, 7, 0.4, Swing8), RowOffsetSamples(90, 4, 7, 0.4, Swing8); got != want {
		t.Fatalf("%v != %v", got, want)
	}
}

func TestRenderSongRendersWholeLoops(t *testing.T) {
	s := twoPatternSong()
	e := New()
	_ = e.SetSong(s)
	one, two := e.RenderSong(1), e.RenderSong(2)
	want := 32 * rowSamples(80)
	if math.Abs(float64(len(one))-want) > 2 || math.Abs(float64(len(two))-2*want) > 3 {
		t.Fatalf("lengths %d, %d, want about %.0f and %.0f", len(one), len(two), want, 2*want)
	}
}

func TestSongEditsWhileRenderingAreRaceFree(t *testing.T) {
	e := New()
	e.Play()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			c := EmptyCell()
			if i%2 == 0 {
				c = Cell{Note: int16(36 + i%24), Instr: InstBass, Vol: VolNone, Fx: '1', FxParam: 8}
			}
			if err := e.EditCell(0, i%64, ChanBass, c); err != nil {
				t.Error(err)
				return
			}
			if i%7 == 0 {
				if err := e.UpdateSong(func(s *Song) {
					s.BPM = 60 + float64(i%60)
					s.Channels[ChanHat].Pan = float64(i%3-1) / 2
					if i%21 == 0 {
						s.Instruments = append(s.Instruments[:5:5], NewInstrument(9, "x", TypeSnare))
					}
				}); err != nil {
					t.Error(err)
					return
				}
			}
			_ = e.Song()
			_, _, _ = e.Position()
		}
	}()
	for i := 0; i < 200; i++ {
		if _, _, finite := stats(e.Render(512)); !finite {
			t.Fatal("non-finite output while editing")
		}
	}
	close(stop)
	wg.Wait()
}

func TestEditCellValidation(t *testing.T) {
	e := New()
	if e.EditCell(0, 99999, 0, EmptyCell()) == nil || e.EditCell(7, 0, 0, EmptyCell()) == nil ||
		e.EditCell(0, 0, 9, EmptyCell()) == nil || e.EditCell(0, 0, 0, Cell{Instr: 99, Vol: VolNone}) == nil ||
		e.EditCell(0, 0, 0, Cell{Note: 5, Vol: VolNone}) == nil {
		t.Fatal("bad edits must be rejected")
	}
	c := NoteCell(40, InstBass)
	if err := e.EditCell(0, 1, ChanBass, c); err != nil {
		t.Fatal(err)
	}
	if got := e.Song().Patterns[0].Cells[1][ChanBass]; got != c {
		t.Fatalf("edit not applied: %+v", got)
	}
}

func TestSongValidationAndChannelHelper(t *testing.T) {
	s := DefaultSong()
	s.Channels = s.Channels[:3]
	if err := New().SetSong(s); err == nil {
		t.Fatal("pattern/channel mismatch must be an error")
	}
	if err := s.SetChannelCount(3); err != nil {
		t.Fatal(err)
	}
	if err := New().SetSong(s); err != nil {
		t.Fatalf("after SetChannelCount: %v", err)
	}
	if s.SetChannelCount(0) == nil {
		t.Fatal("0 channels must be rejected")
	}
	bad := DefaultSong()
	bad.Order = []int{9}
	if err := New().SetSong(bad); err == nil {
		t.Fatal("missing order pattern must be an error")
	}
	bad = DefaultSong()
	bad.Master = ChainSpec{{Type: "nope"}}
	if err := New().SetSong(bad); err == nil {
		t.Fatal("unknown effect must be an error")
	}
}

func TestGridViewRoundTrip(t *testing.T) {
	comp := DefaultPattern()
	comp.ChordSteps = [StepsPerBar]ChordStep{}
	comp.ChordSteps[0] = ChordStep{On: true, Length: 5, Strum: 12}
	comp.ChordSteps[6] = ChordStep{On: true, Length: 2}
	comp.ChordSteps[10] = ChordStep{On: true, Length: 3, Strum: 8}
	comp.ChordSteps[15] = ChordStep{On: true, Length: 1, Push: true}
	comp.Transpose = 3
	for _, p := range []Pattern{DefaultPattern(), comp, {Progression: DefaultPattern().Progression}} {
		e := New()
		e.SetPattern(p)
		p.sanitize()
		if got := e.Pattern(); got != p {
			t.Fatalf("grid view round trip:\n got %+v\nwant %+v", got, p)
		}
	}
}

func TestDefaultSongMatchesOriginalEngine(t *testing.T) {
	// The goldens were measured on the engine before the tracker model
	// (4-bar RenderBars) at Params.Master 0.65, where the default song peaked
	// at about +0.8 dB before the limiter. The old peak (0.98) and the per-bar
	// RMS were flattened by that limiter. The default master was lowered to
	// 0.53 (-1.77 dB) so the song peaks near -1 dB pre-limiter and no longer
	// clips; the goldens below are re-measured at 0.53, where the limiter is
	// idle (overall RMS is 0.65 -> 0.53 scaled, within 0.2 dB). Tolerances are
	// unchanged.
	type golden struct {
		peak, rms float64
		bars      [4]float64
	}
	lofi := golden{0.8923, 0.162333, [4]float64{0.158300, 0.167274, 0.166402, 0.157094}}
	dry := golden{0.8838, 0.127372, [4]float64{0.124022, 0.131823, 0.130497, 0.122909}}
	check := func(name string, g golden, master ChainSpec) {
		e := New()
		if err := e.UpdateSong(func(s *Song) {
			s.Master = master
			for i := range s.Channels {
				s.Channels[i].Pan = 0
			}
		}); err != nil {
			t.Fatal(err)
		}
		out := e.RenderBars(4)
		peak, rms, _ := stats(out)
		db := func(a, b float64) float64 { return 20 * math.Log10(a/b) }
		if math.Abs(db(peak, g.peak)) > 0.5 || math.Abs(db(rms, g.rms)) > 0.5 {
			t.Fatalf("%s: peak %.4f (%.2f dB) rms %.4f (%.2f dB) vs old %v", name, peak, db(peak, g.peak), rms, db(rms, g.rms), g)
		}
		n := len(out) / 4
		for q := 0; q < 4; q++ {
			_, r, _ := stats(out[q*n : (q+1)*n])
			if d := db(r, g.bars[q]); math.Abs(d) > 0.5 {
				t.Fatalf("%s: bar %d rms %.4f is %.2f dB off the old engine", name, q+1, r, d)
			}
		}
		t.Logf("%s: peak %.4f rms %.4f (old %.4f / %.4f)", name, peak, rms, g.peak, g.rms)
	}
	check("dry", dry, nil)
	check("lofi", lofi, LofiClassicChain())
}

// TestDefaultSongHasHeadroom guards the default Params.Master: the default
// song must stay clear of 0 dBFS before the limiter, so the clip banner is
// not lit on a fresh start.
func TestDefaultSongHasHeadroom(t *testing.T) {
	e := New()
	e.Play()
	bar := int(float64(SampleRate) * 60 / 80 * 4)
	pre, gr := math.Inf(-1), 0.0
	for i := 0; i < 8*bar; i += 512 {
		e.Render(512)
		m := e.Meters()
		pre = math.Max(pre, math.Max(m.MasterPre.L.PeakDB, m.MasterPre.R.PeakDB))
		gr = math.Min(gr, m.GainReductionDB)
	}
	if pre > -0.5 || pre < -2 {
		t.Fatalf("default song pre-limiter peak %.2f dB over 8 bars, want about -1 dB", pre)
	}
	if gr < -0.1 || e.MasterClipped() {
		t.Fatalf("limiter works on the default song: GR %.2f dB, clipped %v", gr, e.MasterClipped())
	}
}

func TestDefaultSongHasNoEffects(t *testing.T) {
	s := New().Song()
	if len(s.Master) != 0 {
		t.Fatalf("default master chain has %d effects", len(s.Master))
	}
	for _, in := range s.Instruments {
		if len(in.Chain) != 0 {
			t.Fatalf("instrument %s has a default chain", in.Name)
		}
	}
	if len(LofiClassicChain()) != 5 {
		t.Fatal("LofiClassicChain should keep the original five effects")
	}
}

func TestInstrumentChainAPI(t *testing.T) {
	e := New()
	spec := ChainSpec{{Type: "saturation", Params: map[string]float64{"drive": 0.8}}}
	if err := e.SetInstrumentChain(InstBass, spec); err != nil {
		t.Fatal(err)
	}
	if got := e.Song().Instrument(InstBass).Chain; len(got) != 1 || got[0].Params["drive"] != 0.8 {
		t.Fatalf("chain not in song: %+v", got)
	}
	if e.SetInstrumentChain(77, spec) == nil {
		t.Fatal("unknown instrument must fail")
	}
	if len(e.Chain(Drums)) != 0 || len(e.Chain(Bass)) != 1 {
		t.Fatal("target mapping wrong")
	}
}

// bassField reads an unexported float field of the bass synth (the synth lives
// in package bass), e.g. its pitch target.
func bassField(b *bass.Synth, name string) float64 {
	return reflect.ValueOf(b).Elem().FieldByName(name).Float()
}
