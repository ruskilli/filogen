package engine

import (
	"math"
	"testing"
)

func kickSong() *Song {
	s := testSong(1, 16)
	put(s, 0, 0, Cell{Note: 60, Instr: tKick, Vol: VolNone})
	return s
}

func TestPanLawsAreConsistent(t *testing.T) {
	if l, r := monoPanGains(0); l != 1 || r != 1 {
		t.Fatalf("centre must be unity gain, got %v %v", l, r)
	}
	for p := -1.0; p <= 1; p += 0.125 {
		l, r := monoPanGains(p)
		if math.Abs(l*l+r*r-2) > 1e-12 {
			t.Fatalf("pan %v: power %v, want constant 2 (centre-normalised)", p, l*l+r*r)
		}
	}
	if l, r := balancePanGains(-1); l != 1 || r > 1e-12 {
		t.Fatalf("balance hard left: %v %v", l, r)
	}
}

func TestHardLeftSilencesRightOfMonoSource(t *testing.T) {
	s := kickSong()
	s.Channels[0].Pan = -1
	out := render(t, s, 8000)
	if chPeak(out, 0, len(out), 1) != 0 {
		t.Fatalf("right channel not silent: %v", chPeak(out, 0, len(out), 1))
	}
	if chPeak(out, 0, len(out), 0) < 0.05 {
		t.Fatal("left channel silent")
	}
}

func TestCentrePanMatchesUnpannedLoudness(t *testing.T) {
	a := render(t, kickSong(), 8000)
	for i, f := range a {
		if f[0] != f[1] {
			t.Fatalf("centred mono source should be identical on both sides (frame %d)", i)
		}
	}
	s := kickSong()
	s.Channels[0].Pan = 0.5
	b := render(t, s, 8000)
	_, ra, _ := stats(a)
	_, rb, _ := stats(b)
	// equal power: the sum of both sides keeps its energy, up to the limiter
	if math.Abs(20*math.Log10(rb/ra)) > 1.0 {
		t.Fatalf("panned loudness %.2f dB off", 20*math.Log10(rb/ra))
	}
}

func TestStereoSourceUsesBalance(t *testing.T) {
	s := testSong(1, 16)
	put(s, 0, 0, Cell{Chord: mustChord("Cmaj7"), Instr: tKeys, Vol: VolNone})
	s.Channels[0].Pan = 1
	out := render(t, s, 20000)
	if chPeak(out, 0, len(out), 0) > 1e-6 || chPeak(out, 0, len(out), 1) < 0.01 {
		t.Fatal("hard-right balance should silence the left side only")
	}
}

func TestPanEffect8xxChangesPanAtItsRow(t *testing.T) {
	row := int(rowSamples(80))
	s := testSong(1, 16)
	put(s, 0, 0, Cell{Note: 60, Instr: tKick, Vol: VolNone})
	put(s, 4, 0, noteOn(60, tKick, '8', 0xFF)) // hard right from row 4
	put(s, 8, 0, noteOn(60, tKick, '8', 0x00)) // and back hard left
	out := render(t, s, 12*row)
	l0, r0 := chPeak(out, 0, 3*row, 0), chPeak(out, 0, 3*row, 1)
	if math.Abs(l0-r0) > 1e-6 {
		t.Fatalf("before 8xx the kick should be centred: %v %v", l0, r0)
	}
	lm, rm := chPeak(out, 4*row+3000, 7*row, 0), chPeak(out, 4*row+3000, 7*row, 1)
	if lm > 0.01*rm || rm < 0.05 {
		t.Fatalf("after 8FF: left %v right %v", lm, rm)
	}
	le, re := chPeak(out, 8*row+3000, 11*row, 0), chPeak(out, 8*row+3000, 11*row, 1)
	if re > 1e-9 || le < 0.05 {
		t.Fatalf("after 800: left %v right %v", le, re)
	}
	// persists until changed, resets to the channel default on restart
	e := New()
	_ = e.SetSong(s)
	e.Play()
	e.Render(6 * row)
	if e.chans[0].panTarget != 1 {
		t.Fatalf("pan target %v", e.chans[0].panTarget)
	}
	e.Stop()
	e.Render(SampleRate)
	e.Play()
	e.Render(10)
	if e.chans[0].pan != 0 {
		t.Fatalf("pan not reset on restart: %v", e.chans[0].pan)
	}
}

func TestPanChangesAreSmoothed(t *testing.T) {
	row := int(rowSamples(80))
	s := testSong(1, 16)
	put(s, 0, 0, NoteCell(57, tBass))
	put(s, 4, 0, fxCell('8', 0xFF))
	put(s, 8, 0, fxCell('8', 0x00))
	out := render(t, s, 12*row)
	peak := chPeak(out, 0, len(out), 0)
	var maxStep float64
	for i := 3 * row; i < len(out); i++ {
		maxStep = math.Max(maxStep, math.Abs(float64(out[i][0]-out[i-1][0])))
	}
	// a 220 Hz sine moves at most 2*pi*220/44100 of its amplitude per sample;
	// an unsmoothed full-scale pan jump would step by about the amplitude.
	if maxStep > 0.15*peak {
		t.Fatalf("pan step %v of peak %v (zipper noise)", maxStep, peak)
	}
	if chPeak(out, 6*row, 7*row, 0) > 0.01*peak {
		t.Fatal("pan did not move to the right")
	}
}

func TestPanSlidePxy(t *testing.T) {
	row := int(rowSamples(80))
	s := testSong(1, 16)
	put(s, 0, 0, NoteCell(57, tBass))
	for r := 1; r < 8; r++ {
		put(s, r, 0, fxCell('P', 0x80))
	}
	e := New()
	_ = e.SetSong(s)
	e.Play()
	e.Render(8 * row)
	if p := e.chans[0].panTarget; p < 0.9 {
		t.Fatalf("pan slide reached only %v", p)
	}
}

func TestSongChannelPanComesFromSettings(t *testing.T) {
	s := DefaultSong()
	if s.Channels[ChanHat].Pan <= 0 {
		t.Fatal("default song should give the hat a subtle spread")
	}
	out := render(t, s, 30000)
	if chPeak(out, 0, len(out), 0) == chPeak(out, 0, len(out), 1) {
		t.Fatal("default song should not be perfectly centred")
	}
}
