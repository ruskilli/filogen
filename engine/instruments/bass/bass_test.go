package bass

import (
	"math"
	"testing"

	"github.com/ruskilli/filogen/engine/dsp"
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

func secs(s float64) int { return int(s * dsp.SampleRate) }

// pitchTrack returns the MIDI pitch measured over each cycle of x (rising
// zero crossings) with the time, in seconds, of the end of that cycle.
func pitchTrack(x []float64) (at, midi []float64) {
	last := -1.0
	for i := 1; i < len(x); i++ {
		if x[i-1] < 0 && x[i] >= 0 {
			pos := float64(i-1) + -x[i-1]/(x[i]-x[i-1])
			if last >= 0 {
				f := dsp.SampleRate / (pos - last)
				at = append(at, pos/dsp.SampleRate)
				midi = append(midi, 69+12*math.Log2(f/440))
			}
			last = pos
		}
	}
	return
}
func TestBassEachWaveformSoundsThenReleases(t *testing.T) {
	for _, w := range dsp.Waveforms() {
		t.Run(w.String(), func(t *testing.T) {
			var b Synth
			b.SetParams(Params{Waveform: w, Cutoff: 800, Resonance: 0.25, EnvAmount: 0.4,
				Decay: 0.3, Level: 0.7, GlideTime: 0.02})
			b.NoteOn(45, 1, true)
			held := runFloat(secs(0.5), b.Next)
			requireFinite(t, w.String(), held)
			if peakOf(held) < 0.05 {
				t.Fatalf("%v bass too quiet: peak %v", w, peakOf(held))
			}
			b.NoteOff()
			tail := runFloat(secs(2), b.Next)
			requireFinite(t, w.String(), tail)
			if b.ampEnv.Active() {
				t.Fatal("bass amp envelope still active 2 s after note off")
			}
			if peakOf(tail[len(tail)-secs(0.5):]) != 0 {
				t.Fatal("bass not silent in final 0.5 s")
			}
		})
	}
}

// glideBass is a sine bass voice with a flat filter and a long decay, so that
// zero crossings measure the pitch.
func glideBass(mode GlideMode, glideTime float64) *Synth {
	b := &Synth{}
	b.SetParams(Params{Waveform: dsp.Sine, Cutoff: 12000, EnvAmount: 0, Decay: 0.05,
		Level: 1, Glide: mode, GlideTime: glideTime})
	return b
}

func TestGlideOffJumps(t *testing.T) {
	b := glideBass(GlideOff, 0.2)
	b.NoteOn(45, 1, true)
	runFloat(secs(0.3), b.Next)
	b.NoteOn(57, 1, true)
	_, m := pitchTrack(runFloat(secs(0.1), b.Next))
	if len(m) < 5 || math.Abs(m[0]-57) > 0.2 {
		t.Fatalf("first cycle after the jump at MIDI %v, want 57 (%v)", m[:min(len(m), 3)], len(m))
	}
}

func TestGlideAlwaysIsMonotonicAndTakesGlideTime(t *testing.T) {
	const gt = 0.2
	for _, c := range []struct{ from, to int }{{45, 57}, {57, 45}, {45, 48}, {40, 64}} {
		b := glideBass(GlideAlways, gt)
		b.NoteOn(c.from, 1, true)
		runFloat(secs(0.3), b.Next)
		b.NoteOn(c.to, 1, true)
		at, m := pitchTrack(runFloat(secs(0.5), b.Next))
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
		if b.ampEnv.Stage() != dsp.StageAttack && b.ampEnv.Stage() != dsp.StageDecay {
			t.Fatalf("envelope stage %v", b.ampEnv.Stage())
		}
	}
}

// Large and small intervals take the same time (constant time glide).
func TestGlideIsConstantTimeNotConstantRate(t *testing.T) {
	cross := func(to int) float64 {
		b := glideBass(GlideAlways, 0.2)
		b.NoteOn(40, 1, true)
		runFloat(secs(0.2), b.Next)
		b.NoteOn(to, 1, true)
		at, m := pitchTrack(runFloat(secs(0.5), b.Next))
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
	b.NoteOn(45, 1, true)
	runFloat(secs(0.8), b.Next) // decay 0.05 s: long settled into sustain
	if b.ampEnv.Stage() != dsp.StageDecay {
		t.Fatalf("stage %v, want decay (sustain)", b.ampEnv.Stage())
	}
	b.NoteOn(57, 1, true)
	if b.ampEnv.Stage() != dsp.StageAttack || b.fEnv.Stage() != dsp.StageAttack {
		t.Fatal("Always must retrigger the envelopes")
	}
}

func TestGlideLegatoOnlyGlidesOverlappingNotes(t *testing.T) {
	// overlapping: glides, envelopes untouched
	b := glideBass(GlideLegato, 0.2)
	b.NoteOn(45, 1, true)
	runFloat(secs(0.8), b.Next)
	level := b.ampEnv.Level()
	b.NoteOn(57, 1, true)
	if b.ampEnv.Stage() != dsp.StageDecay || b.ampEnv.Level() != level {
		t.Fatalf("legato note retriggered: stage %v level %v -> %v", b.ampEnv.Stage(), level, b.ampEnv.Level())
	}
	at, m := pitchTrack(runFloat(secs(0.5), b.Next))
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
	b.NoteOn(45, 1, true)
	runFloat(secs(0.3), b.Next)
	b.NoteOff()
	runFloat(secs(0.001), b.Next)
	b.NoteOn(57, 1, true)
	if b.ampEnv.Stage() != dsp.StageAttack {
		t.Fatal("a note after a release must retrigger")
	}
	_, m = pitchTrack(runFloat(secs(0.1), b.Next))
	if math.Abs(m[0]-57) > 0.2 {
		t.Fatalf("note after release starts at %v, want 57", m[0])
	}
}

func TestGlideFirstNoteAfterResetDoesNotGlide(t *testing.T) {
	b := glideBass(GlideAlways, 0.2)
	b.NoteOn(45, 1, true)
	runFloat(secs(0.1), b.Next)
	b.Reset()
	b.NoteOn(57, 1, true)
	_, m := pitchTrack(runFloat(secs(0.1), b.Next))
	if math.Abs(m[0]-57) > 0.2 {
		t.Fatalf("first note after reset starts at %v, want 57", m[0])
	}
	// and a fresh voice
	b = glideBass(GlideAlways, 0.2)
	b.NoteOn(57, 1, true)
	_, m = pitchTrack(runFloat(secs(0.1), b.Next))
	if math.Abs(m[0]-57) > 0.2 {
		t.Fatalf("first note starts at %v", m[0])
	}
}

// ---- through the tracker ----
