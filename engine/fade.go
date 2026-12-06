package engine

import (
	"math"
	"sync/atomic"
)

// Fade in / fade out.
//
// A master fade gain is applied after the limiter and before the metronome
// click is added, so the click is never faded. It is a position p in 0..1 that
// moves linearly in time (1/(seconds*SampleRate) per sample) and is mapped to
// a gain by FadeGain, a perceptual curve (see there).
//
// Requests (FadeIn, FadeOut, and the cancels done by Play and Stop) come from
// any goroutine: they publish an immutable request that the audio goroutine
// picks up at the start of its next chunk. Because the state is the position
// p, reversing a fade mid-way (FadeOut then FadeIn) continues from the
// current gain: there is no jump.
//
//   - FadeIn(s) from stopped starts playback with p=0 and ramps to unity over
//     s seconds. While already playing it ramps from the current gain.
//   - FadeOut(s) ramps to silence over s seconds while playback continues and
//     then stops the transport exactly as Stop does. A second FadeOut during a
//     fade-out stops immediately.
//   - Play and Stop cancel any fade. Play ramps the gain back to unity within
//     10 ms (no click); Stop holds the gain while the usual 0.3 s stop ramp
//     runs, and the next start begins at unity again.

// FadeMode is what the master fade is doing.
type FadeMode int

const (
	// FadeNone means no fade is running.
	FadeNone FadeMode = iota
	// FadeUp is a fade-in in progress.
	FadeUp
	// FadeDown is a fade-out in progress.
	FadeDown
)

// fadeFloorDB is the level of the fade curve just above p=0.
const fadeFloorDB = -60.0

// fadeFloor is the linear gain at the floor, subtracted so that FadeGain(0)
// is exactly 0.
var fadeFloor = math.Pow(10, fadeFloorDB/20)

// restoreSeconds is the ramp used when Play cancels a fade.
const restoreSeconds = 0.01

// FadeGain maps a fade position p in 0..1 to a linear gain. The curve is
// dB-linear (exponential): 60 dB of range, so equal time steps are equal
// loudness steps, which sounds like an even fade, unlike a linear ramp that
// seems to do nothing at first and rush at the end. The floor is subtracted
// and the result renormalised so FadeGain(0)=0 and FadeGain(1)=1 exactly. It
// is strictly increasing. Values outside 0..1 are clamped.
func FadeGain(p float64) float64 {
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	return (math.Pow(10, fadeFloorDB/20*(1-p)) - fadeFloor) / (1 - fadeFloor)
}

// ApplyFades multiplies frames by FadeGain, sample-accurately: a fade-in over
// the first fadeIn seconds (first sample exactly 0) and a fade-out over the
// last fadeOut seconds (last sample exactly 0). Lengths of 0 or less are off;
// a length beyond the buffer is clamped to it. Where the two overlap the
// gains multiply.
func ApplyFades(frames [][2]float32, fadeIn, fadeOut float64) {
	n := len(frames)
	nIn := min(n, int(math.Round(math.Max(fadeIn, 0)*SampleRate)))
	nOut := min(n, int(math.Round(math.Max(fadeOut, 0)*SampleRate)))
	for i := 0; i < nIn; i++ {
		g := float32(FadeGain(float64(i) / float64(nIn)))
		frames[i][0] *= g
		frames[i][1] *= g
	}
	for i := 0; i < nOut; i++ {
		j := n - 1 - i // i = 0 is the last sample
		g := float32(FadeGain(float64(i) / float64(nOut)))
		frames[j][0] *= g
		frames[j][1] *= g
	}
}

type fadeKind int

const (
	fadeReqIn fadeKind = iota
	fadeReqOut
	fadeReqHold    // Stop: freeze the gain
	fadeReqRestore // Play: back to unity, quickly
)

type fadeReq struct {
	kind fadeKind
	secs float64
}

type fadeState struct {
	req  atomic.Pointer[fadeReq]
	mode atomic.Int32  // FadeMode as seen by the UI; set by requests, cleared by the audio side
	pos  atomic.Uint64 // float64 bits of p, published once per chunk

	// audio goroutine only
	seen *fadeReq
	p    float64 // fade position, 0..1
	dir  int     // +1 up, -1 down, 0 idle
	step float64 // position change per sample
}

func (f *fadeState) init() { f.p = 1; f.pos.Store(math.Float64bits(1)) }

func fadeStep(secs float64) float64 {
	return 1 / (math.Max(secs, 1.0/SampleRate) * SampleRate)
}

// poll applies a pending request; running reports whether the transport is
// already running. Audio goroutine, once per chunk.
func (f *fadeState) poll(running bool) {
	r := f.req.Load()
	if r == f.seen {
		return
	}
	f.seen = r
	switch r.kind {
	case fadeReqIn:
		if !running {
			f.p = 0
		}
		f.dir, f.step = 1, fadeStep(r.secs)
	case fadeReqOut:
		f.dir, f.step = -1, fadeStep(r.secs)
	case fadeReqHold:
		f.dir = 0
	case fadeReqRestore:
		f.dir, f.step = 0, 0
		if f.p < 1 {
			f.dir, f.step = 1, fadeStep(restoreSeconds)
		}
	}
}

// next advances one sample and returns the gain. finished is +1 when a
// fade-in reached unity and -1 when a fade-out reached silence on this
// sample.
func (f *fadeState) next() (gain float64, finished int) {
	if f.dir != 0 {
		f.p += float64(f.dir) * f.step
		switch {
		case f.dir > 0 && f.p >= 1:
			f.p, f.dir, finished = 1, 0, 1
		case f.dir < 0 && f.p <= 0:
			f.p, f.dir, finished = 0, 0, -1
		}
	}
	if f.p >= 1 {
		return 1, finished
	}
	return FadeGain(f.p), finished
}

// FadeIn starts playback from silence and ramps up to full level over the
// given number of seconds (see FadeGain for the curve). If the song is
// already playing (or fading out) the ramp starts at the current gain.
func (e *Engine) FadeIn(seconds float64) {
	e.fade.mode.Store(int32(FadeUp))
	e.fade.req.Store(&fadeReq{kind: fadeReqIn, secs: seconds})
	e.playing.Store(true)
}

// FadeOut ramps the output down to silence over the given number of seconds
// while playback continues, then stops the transport as Stop does. It does
// nothing when stopped, and stops immediately when a fade-out is already
// running.
func (e *Engine) FadeOut(seconds float64) {
	if !e.playing.Load() {
		return
	}
	if FadeMode(e.fade.mode.Load()) == FadeDown {
		e.Stop()
		return
	}
	e.fade.mode.Store(int32(FadeDown))
	e.fade.req.Store(&fadeReq{kind: fadeReqOut, secs: seconds})
}

// FadeState reports the running fade and how far it has come, 0..1: for a
// fade-in the position of the ramp, for a fade-out how much of it has played.
func (e *Engine) FadeState() (FadeMode, float64) {
	m := FadeMode(e.fade.mode.Load())
	p := math.Float64frombits(e.fade.pos.Load())
	switch m {
	case FadeDown:
		return m, 1 - p
	case FadeUp:
		return m, p
	}
	return FadeNone, 0
}

// IsFading reports whether a fade-in or fade-out is running.
func (e *Engine) IsFading() bool { return FadeMode(e.fade.mode.Load()) != FadeNone }

// cancelFade clears the fade state for Play (restore) or Stop (hold).
func (e *Engine) cancelFade(kind fadeKind) {
	e.fade.mode.Store(int32(FadeNone))
	e.fade.req.Store(&fadeReq{kind: kind})
}

// fadeFinished runs on the audio goroutine when a ramp ends. A completed
// fade-out stops the transport, unless a newer request replaced it meanwhile.
func (e *Engine) fadeFinished(kind int) {
	switch kind {
	case 1:
		e.fade.mode.CompareAndSwap(int32(FadeUp), int32(FadeNone))
	case -1:
		if e.fade.mode.CompareAndSwap(int32(FadeDown), int32(FadeNone)) {
			e.playing.Store(false)
		}
	}
}

// RenderOptions are the optional extras of RenderBarsOpts. Zero values change
// nothing.
type RenderOptions struct {
	// FadeIn is the length in seconds of a fade-in over the start.
	FadeIn float64
	// FadeOut is the length in seconds of a fade-out that ends at the very
	// last sample (after the tail, if any).
	FadeOut float64
	// Tail is extra seconds rendered after the last bar. The transport is
	// stopped at the end of the last bar (notes are released, nothing new
	// fires) but the output stays open, so releases, reverb and delay ring out.
	Tail float64
}

// RenderBarsOpts is RenderBars with fades and a tail. The result is
// bars*4 beats plus Tail seconds long. Fades use the live FadeGain curve,
// applied to the finished buffer: that is sample-accurate (the first sample
// is exactly 0, the last exactly 0 with a fade-out), independent of chunking
// and tempo, and needs no transport tricks offline. It sits after the limiter,
// as live. With no fade-out the usual 50 ms end click guard still applies.
func (e *Engine) RenderBarsOpts(bars int, o RenderOptions) [][2]float32 {
	c := e.offlineCopy()
	c.Play()
	frames := int(float64(bars*StepsPerBar) * 60 / c.Params().Tempo / 4 * SampleRate)
	out := c.Render(frames)
	if tail := int(math.Round(math.Max(o.Tail, 0) * SampleRate)); tail > 0 {
		c.ringOut = true
		c.Stop()
		out = append(out, c.Render(tail)...)
	}
	if o.FadeOut <= 0 {
		fadeTail(out)
	}
	ApplyFades(out, o.FadeIn, o.FadeOut)
	return out
}
