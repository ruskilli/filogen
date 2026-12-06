package engine

import (
	"math"
	"testing"
)

// glideBass is a sine bass voice with a flat filter and a long decay, so that
// zero crossings measure the pitch.
func glideBass(mode GlideMode, glideTime float64) *bass {
	b := &bass{}
	b.setParams(BassParams{Waveform: Sine, Cutoff: 12000, EnvAmount: 0, Decay: 0.05,
		Level: 1, Glide: mode, GlideTime: glideTime})
	return b
}

// pitchTrack returns the MIDI pitch measured over each cycle of x (rising
// zero crossings) with the time, in seconds, of the end of that cycle.
func pitchTrack(x []float64) (at, midi []float64) {
	last := -1.0
	for i := 1; i < len(x); i++ {
		if x[i-1] < 0 && x[i] >= 0 {
			pos := float64(i-1) + -x[i-1]/(x[i]-x[i-1])
			if last >= 0 {
				f := SampleRate / (pos - last)
				at = append(at, pos/SampleRate)
				midi = append(midi, 69+12*math.Log2(f/440))
			}
			last = pos
		}
	}
	return
}

func TestGlideOffJumps(t *testing.T) {
	b := glideBass(GlideOff, 0.2)
	b.noteOn(45, 1, true)
	runFloat(secs(0.3), b.next)
	b.noteOn(57, 1, true)
	_, m := pitchTrack(runFloat(secs(0.1), b.next))
	if len(m) < 5 || math.Abs(m[0]-57) > 0.2 {
		t.Fatalf("first cycle after the jump at MIDI %v, want 57 (%v)", m[:min(len(m), 3)], len(m))
	}
}

func TestGlideAlwaysIsMonotonicAndTakesGlideTime(t *testing.T) {
	const gt = 0.2
	for _, c := range []struct{ from, to int }{{45, 57}, {57, 45}, {45, 48}, {40, 64}} {
		b := glideBass(GlideAlways, gt)
		b.noteOn(c.from, 1, true)
		runFloat(secs(0.3), b.next)
		b.noteOn(c.to, 1, true)
		at, m := pitchTrack(runFloat(secs(0.5), b.next))
		dir := math.Copysign(1, float64(c.to-c.from))
		reached := -1.0
		for i := range m {
			if i > 0 && dir*(m[i]-m[i-1]) < -0.15 {
				t.Fatalf("%d->%d: pitch not monotonic at %.3fs: %v then %v", c.from, c.to, at[i], m[i-1], m[i])
			}
			// 4% of the interval short of the target, but at least 0.3 st
			margin := math.Max(0.3, 0.04*math.Abs(float64(c.to-c.from)))
			if reached < 0 && dir*(float64(c.to)-m[i]) <= margin {
				reached = at[i]
			}
		}
		if math.Abs(m[0]-float64(c.from)) > 0.25*math.Abs(float64(c.to-c.from))+0.3 {
			t.Fatalf("%d->%d: starts at %v", c.from, c.to, m[0])
		}
		if reached < gt*0.8 || reached > gt*1.1 {
			t.Fatalf("%d->%d: reached the target after %.3fs, want %.2fs +-10%%", c.from, c.to, reached, gt)
		}
		if b.ampEnv.stage != envAttack && b.ampEnv.stage != envDecay {
			t.Fatalf("envelope stage %v", b.ampEnv.stage)
		}
	}
}

// Large and small intervals take the same time (constant time glide).
func TestGlideIsConstantTimeNotConstantRate(t *testing.T) {
	cross := func(to int) float64 {
		b := glideBass(GlideAlways, 0.2)
		b.noteOn(40, 1, true)
		runFloat(secs(0.2), b.next)
		b.noteOn(to, 1, true)
		at, m := pitchTrack(runFloat(secs(0.5), b.next))
		half := 40 + float64(to-40)/2
		for i := range m {
			if m[i] >= half {
				return at[i]
			}
		}
		return -1
	}
	small, large := cross(44), cross(64)
	if math.Abs(small-large) > 0.03 || small < 0.07 || small > 0.13 {
		t.Fatalf("halfway after %.3fs (4 st) and %.3fs (24 st), want both about 0.1s", small, large)
	}
}

func TestGlideAlwaysRetriggersEnvelopes(t *testing.T) {
	b := glideBass(GlideAlways, 0.05)
	b.noteOn(45, 1, true)
	runFloat(secs(0.8), b.next) // decay 0.05 s: long settled into sustain
	if b.ampEnv.stage != envDecay {
		t.Fatalf("stage %v, want decay (sustain)", b.ampEnv.stage)
	}
	b.noteOn(57, 1, true)
	if b.ampEnv.stage != envAttack || b.fEnv.stage != envAttack {
		t.Fatal("Always must retrigger the envelopes")
	}
}

func TestGlideLegatoOnlyGlidesOverlappingNotes(t *testing.T) {
	// overlapping: glides, envelopes untouched
	b := glideBass(GlideLegato, 0.2)
	b.noteOn(45, 1, true)
	runFloat(secs(0.8), b.next)
	level := b.ampEnv.level
	b.noteOn(57, 1, true)
	if b.ampEnv.stage != envDecay || b.ampEnv.level != level {
		t.Fatalf("legato note retriggered: stage %v level %v -> %v", b.ampEnv.stage, level, b.ampEnv.level)
	}
	at, m := pitchTrack(runFloat(secs(0.5), b.next))
	if math.Abs(m[0]-45) > 4 {
		t.Fatalf("legato glide starts at %v, want near 45", m[0])
	}
	for i := 1; i < len(m); i++ {
		if m[i]-m[i-1] < -0.15 {
			t.Fatalf("not monotonic at %v", at[i])
		}
	}
	if math.Abs(m[len(m)-1]-57) > 0.1 {
		t.Fatalf("ends at %v", m[len(m)-1])
	}

	// released first: a plain jump with a fresh attack
	b = glideBass(GlideLegato, 0.2)
	b.noteOn(45, 1, true)
	runFloat(secs(0.3), b.next)
	b.noteOff()
	runFloat(secs(0.001), b.next)
	b.noteOn(57, 1, true)
	if b.ampEnv.stage != envAttack {
		t.Fatal("a note after a release must retrigger")
	}
	_, m = pitchTrack(runFloat(secs(0.1), b.next))
	if math.Abs(m[0]-57) > 0.2 {
		t.Fatalf("note after release starts at %v, want 57", m[0])
	}
}

func TestGlideFirstNoteAfterResetDoesNotGlide(t *testing.T) {
	b := glideBass(GlideAlways, 0.2)
	b.noteOn(45, 1, true)
	runFloat(secs(0.1), b.next)
	b.reset()
	b.noteOn(57, 1, true)
	_, m := pitchTrack(runFloat(secs(0.1), b.next))
	if math.Abs(m[0]-57) > 0.2 {
		t.Fatalf("first note after reset starts at %v, want 57", m[0])
	}
	// and a fresh voice
	b = glideBass(GlideAlways, 0.2)
	b.noteOn(57, 1, true)
	_, m = pitchTrack(runFloat(secs(0.1), b.next))
	if math.Abs(m[0]-57) > 0.2 {
		t.Fatalf("first note starts at %v", m[0])
	}
}

// ---- through the tracker ----

func glideSong(mode GlideMode, ms float64) *Song {
	s := testSong(1, 16)
	in := s.Instrument(tBass)
	in.Params["glide"], in.Params["glidetime"] = float64(mode), ms
	return s
}

// leftPitch renders frames of the song from sample 0 and tracks the pitch of
// the left channel.
func leftPitch(t *testing.T, e *Engine, frames int) (at, midi []float64) {
	t.Helper()
	out := e.Render(frames)
	x := make([]float64, len(out))
	for i, f := range out {
		x[i] = float64(f[0])
	}
	return pitchTrack(x)
}

func pitchNear(at, midi []float64, tm float64) float64 {
	for i := range at {
		if at[i] >= tm {
			return midi[i]
		}
	}
	return math.NaN()
}

func rowSec(s *Song) float64 { return 60 / s.BPM / float64(s.RowsPerBeat) }

func TestTrackerPortamentoOverridesInstrumentGlide(t *testing.T) {
	s := glideSong(GlideAlways, 1000) // a very slow instrument glide
	put(s, 0, 0, noteOn(45, tBass, 0, 0))
	put(s, 1, 0, noteOn(57, tBass, '3', 0xFF)) // explicit 3xx: held note, tone portamento
	e := New()
	_ = e.SetSong(s)
	e.Play()
	at, m := leftPitch(t, e, secs(2*rowSec(s)))
	rs := rowSec(s)
	// by the end of row 1 the 3xx (8 st per tick) has arrived, the 1 s glide has not
	if got := pitchNear(at, m, 2*rs-0.01); math.Abs(got-57) > 0.3 {
		t.Fatalf("3xx pitch %v at the end of the row, want 57", got)
	}

	// a 3xx note that has nothing to glide from is a plain note, even with Always
	s = glideSong(GlideAlways, 1000)
	put(s, 0, 0, noteOn(45, tBass, 0, 0))
	put(s, 1, 0, Cell{Note: NoteOff, Vol: VolNone})
	put(s, 2, 0, noteOn(57, tBass, '3', 0x10))
	e = New()
	_ = e.SetSong(s)
	e.Play()
	at, m = leftPitch(t, e, secs(3*rs))
	if got := pitchNear(at, m, 2*rs+0.05); math.Abs(got-57) > 0.2 {
		t.Fatalf("3xx note after a release at %v, want 57 (no instrument glide)", got)
	}

	// the same cell without the 3xx glides slowly
	s = glideSong(GlideAlways, 1000)
	put(s, 0, 0, noteOn(45, tBass, 0, 0))
	put(s, 1, 0, Cell{Note: NoteOff, Vol: VolNone})
	put(s, 2, 0, noteOn(57, tBass, 0, 0))
	e = New()
	_ = e.SetSong(s)
	e.Play()
	at, m = leftPitch(t, e, secs(3*rs))
	if got := pitchNear(at, m, 2*rs+0.05); got > 50 {
		t.Fatalf("instrument glide at %v after 50 ms of a 1 s glide, want a slow start", got)
	}
}

func TestSlideEffectsStillWorkWithGlide(t *testing.T) {
	s := glideSong(GlideAlways, 80)
	put(s, 0, 0, noteOn(45, tBass, '1', 0x20)) // 1xx slide up
	e := New()
	_ = e.SetSong(s)
	e.Play()
	at, m := leftPitch(t, e, secs(rowSec(s)))
	if got := pitchNear(at, m, rowSec(s)-0.01); got < 45.5 {
		t.Fatalf("1xx slide only reached %v", got)
	}
}

func TestFirstNoteAfterStopStartDoesNotGlide(t *testing.T) {
	s := glideSong(GlideAlways, 1000)
	put(s, 0, 0, noteOn(57, tBass, 0, 0))
	put(s, 8, 0, noteOn(45, tBass, 0, 0))
	e := New()
	_ = e.SetSong(s)
	e.Play()
	e.Render(secs(16 * rowSec(s) * 0.9)) // ends on the low note
	e.Stop()
	e.Render(secs(0.3))
	e.Play()
	at, m := leftPitch(t, e, secs(0.1))
	if len(m) < 5 || math.Abs(m[0]-57) > 0.3 || math.Abs(pitchNear(at, m, 0.08)-57) > 0.3 {
		t.Fatalf("first note after restart glided from the stale pitch: %v", m[:min(len(m), 4)])
	}
}
