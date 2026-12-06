package engine

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// Analysis taps: lock-free level and waveform measurement of the master and
// each instrument bus. The audio goroutine only ever does atomic stores,
// compare-and-swap maxima and adds, once per block, and never allocates; the
// UI reads through Meters and Scope. Hooks in renderChunk are marked
// "analysis hook".

// MaxBuses is the number of bus taps. Bus i is the bus of the song's
// instrument i; instruments beyond MaxBuses are not metered.
const MaxBuses = 16

// ScopeFrames is the size of the waveform ring (power of two).
const ScopeFrames = 8192

// Meter ballistics.
const (
	meterRMSRelease  = 0.3  // seconds, time constant of the RMS bar fall
	meterPeakRelease = 0.15 // seconds, time constant of the peak line fall
	meterHoldTime    = 1.5  // seconds a peak-hold tick stays before falling
	meterHoldFall    = 0.25 // seconds, time constant of the hold tick fall
	// SilenceDB is reported for no signal.
	SilenceDB = -120.0
)

// tap measures one stereo signal, one block at a time.
type tap struct {
	peak  [2]atomic.Uint64 // float64 bits of the max |x| since the last Meters call
	rms   [2]atomic.Uint64 // float64 bits of the RMS of the last block
	clips atomic.Uint64    // total samples with |x| >= 1
}

// atomicMax raises a to v (v >= 0, whose float bits order like the values).
func atomicMax(a *atomic.Uint64, v float64) {
	b := math.Float64bits(v)
	for {
		old := a.Load()
		if old >= b || a.CompareAndSwap(old, b) {
			return
		}
	}
}

// observe measures a block and returns its largest |sample|.
func (t *tap) observe(buf [][2]float32) float64 {
	var pk, ss [2]float64
	var clips uint64
	for i := range buf {
		for c := 0; c < 2; c++ {
			x := float64(buf[i][c])
			a := math.Abs(x)
			if a > pk[c] {
				pk[c] = a
			}
			if a >= 1 {
				clips++
			}
			ss[c] += x * x
		}
	}
	n := float64(max(len(buf), 1))
	for c := 0; c < 2; c++ {
		rms := math.Sqrt(ss[c] / n)
		if rms != rms {
			rms = 0
		}
		t.rms[c].Store(math.Float64bits(rms))
		atomicMax(&t.peak[c], math.Min(pk[c], math.MaxFloat64))
	}
	if clips > 0 {
		t.clips.Add(clips)
	}
	return math.Max(pk[0], pk[1])
}

// silence marks the tap as carrying no signal this block.
func (t *tap) silence() {
	t.rms[0].Store(0)
	t.rms[1].Store(0)
}

// scopeRing is a single-producer ring of stereo frames. Each frame is one
// atomic uint64 (two float32 bit patterns) so concurrent reads are race-free
// by construction; the write counter is published after the slots (release),
// so a reader that sees counter w sees every frame below w. A frame the
// producer overwrites while the reader copies can only be a newer frame, and
// the reader detects and retries that case.
type scopeRing struct {
	slots [ScopeFrames]atomic.Uint64
	w     atomic.Uint64
}

func (r *scopeRing) push(buf [][2]float32) {
	w := r.w.Load()
	for i := range buf {
		r.slots[(w+uint64(i))&(ScopeFrames-1)].Store(
			uint64(math.Float32bits(buf[i][0]))<<32 | uint64(math.Float32bits(buf[i][1])))
	}
	r.w.Store(w + uint64(len(buf)))
}

// copyRecent fills dst with the newest len(dst) frames, oldest first, and
// returns how many it wrote (fewer only while the ring is still filling).
func (r *scopeRing) copyRecent(dst [][2]float32) int {
	n := min(len(dst), ScopeFrames/2)
	for try := 0; ; try++ {
		w := r.w.Load()
		m := min(uint64(n), w)
		start := w - m
		for i := uint64(0); i < m; i++ {
			v := r.slots[(start+i)&(ScopeFrames-1)].Load()
			dst[i] = [2]float32{math.Float32frombits(uint32(v >> 32)), math.Float32frombits(uint32(v))}
		}
		// Frames older than w'-ScopeFrames were overwritten during the copy.
		if r.w.Load()-start <= ScopeFrames || try == 2 {
			return int(m)
		}
	}
}

type chanState struct {
	rms, peak, hold float64
	holdAt          time.Time
}

type tapState [2]chanState

// analysis is the zero-value-usable measurement state of an Engine.
type analysis struct {
	pre, post tap
	buses     [MaxBuses]tap
	reduction atomic.Uint64 // bits of the largest (1-gain) since the last Meters call
	clipLatch atomic.Bool
	clipPeak  atomic.Uint64 // bits of the largest pre-limiter |x| >= 1 since ResetClip
	ring      scopeRing

	mu          sync.Mutex // reader side only; serialises Meters callers
	last        time.Time
	preS, postS tapState
	busS        [MaxBuses]tapState
	grS         float64
	busNames    [MaxBuses]string
}

// observeBus is the tap after bus i's effect chain, before the sum.
func (a *analysis) observeBus(i int, buf [][2]float32) {
	if i >= 0 && i < MaxBuses {
		a.buses[i].observe(buf)
	}
}

// observePre is the tap after the master chain, before the limiter.
func (a *analysis) observePre(buf [][2]float32) {
	pk := a.pre.observe(buf)
	if pk >= 1 {
		a.clipLatch.Store(true)
		atomicMax(&a.clipPeak, pk)
	}
}

// observePost is the tap after the limiter (what is heard); reduction is
// the largest 1-gain the limiter applied during the block.
func (a *analysis) observePost(out [][2]float32, reduction float64) {
	a.post.observe(out)
	a.ring.push(out)
	if reduction > 0 {
		atomicMax(&a.reduction, reduction)
	}
}

// observeIdle is called for a block with no instrument signal.
func (a *analysis) observeIdle(out [][2]float32) {
	a.pre.silence()
	for i := range a.buses {
		a.buses[i].silence()
	}
	a.observePost(out, 0)
}

// Channel is one channel of a level meter, in dBFS.
type Channel struct {
	RMSDB  float64 // smoothed RMS: instant attack, ~300 ms release
	PeakDB float64 // peak line: instant attack, quick fall
	HoldDB float64 // peak-hold tick: held 1.5 s, then falls
}

// Level is a stereo meter reading.
type Level struct {
	L, R  Channel
	Clips uint64 // total samples with |x| >= 1 seen at this tap
}

// BusMeter is the reading of one named bus.
type BusMeter struct {
	Name string
	Level
}

// MeterSnapshot is one read of every meter.
type MeterSnapshot struct {
	MasterPre  Level // after the master chain, before the limiter; can exceed 0 dB
	MasterPost Level // after the limiter (what is heard)
	Buses      []BusMeter
	// GainReductionDB is the limiter's gain reduction (<= 0), smoothed.
	GainReductionDB float64
	// Clipped is the latch: true once the pre-limiter master reached 0 dBFS,
	// until ResetClip.
	Clipped bool
	// ClipCount is the total number of pre-limiter master samples >= 0 dBFS.
	ClipCount uint64
	// ClipPeakDB is the highest pre-limiter peak since ResetClip while
	// Clipped (SilenceDB otherwise).
	ClipPeakDB float64
}

// SetBusName names bus i for the meters ("" hides the bus). Bus i meters the
// instrument at index i of the song (the first MaxBuses); the engine names
// the buses after the instruments whenever the song changes, so call this
// only to override that.
func (e *Engine) SetBusName(i int, name string) {
	if i < 0 || i >= MaxBuses {
		return
	}
	e.an.mu.Lock()
	e.an.busNames[i] = name
	e.an.mu.Unlock()
}

// busName returns the name of bus i, "" for an unused bus.
func (a *analysis) busName(i int) string { return a.busNames[i] }

// nameBuses names bus i after instrument i of s and clears the rest.
func (a *analysis) nameBuses(s *Song) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.busNames {
		a.busNames[i] = ""
		if i < len(s.Instruments) {
			a.busNames[i] = s.Instruments[i].Name
			if a.busNames[i] == "" {
				a.busNames[i] = s.Instruments[i].Type
			}
		}
	}
}

func toDB(v float64) float64 {
	if v != v || v < 1e-6 {
		return SilenceDB
	}
	return math.Min(20*math.Log10(v), 60)
}

func (s *chanState) update(rawPeak, rawRMS, dt float64, now time.Time) Channel {
	s.rms = math.Max(rawRMS, s.rms*math.Exp(-dt/meterRMSRelease))
	s.peak = math.Max(rawPeak, s.peak*math.Exp(-dt/meterPeakRelease))
	switch {
	case rawPeak >= s.hold:
		s.hold, s.holdAt = rawPeak, now
	case now.Sub(s.holdAt).Seconds() > meterHoldTime:
		s.hold = math.Max(s.peak, s.hold*math.Exp(-dt/meterHoldFall))
	}
	return Channel{RMSDB: toDB(s.rms), PeakDB: toDB(s.peak), HoldDB: toDB(s.hold)}
}

func (t *tap) read(s *tapState, dt float64, now time.Time) Level {
	var ch [2]Channel
	for c := 0; c < 2; c++ {
		pk := math.Float64frombits(t.peak[c].Swap(0))
		rms := math.Float64frombits(t.rms[c].Load())
		ch[c] = s[c].update(pk, rms, dt, now)
	}
	return Level{L: ch[0], R: ch[1], Clips: t.clips.Load()}
}

// Meters reads every meter and applies the ballistics. Peaks are the maxima
// since the previous call, so no overshoot between polls is missed. Safe for
// concurrent callers, but they share (and so split) the "since last call"
// peaks: poll from one place, the UI ticker.
func (e *Engine) Meters() MeterSnapshot { return e.MetersAt(time.Now()) }

// MetersAt is Meters with an explicit clock (for simulated time in tests).
func (e *Engine) MetersAt(now time.Time) MeterSnapshot {
	a := &e.an
	a.mu.Lock()
	defer a.mu.Unlock()
	dt := 0.0
	if !a.last.IsZero() {
		dt = math.Min(now.Sub(a.last).Seconds(), 1)
	}
	a.last = now

	snap := MeterSnapshot{
		MasterPre:  a.pre.read(&a.preS, dt, now),
		MasterPost: a.post.read(&a.postS, dt, now),
		Clipped:    a.clipLatch.Load(),
		ClipCount:  a.pre.clips.Load(),
		ClipPeakDB: SilenceDB,
	}
	for i := range a.buses {
		lv := a.buses[i].read(&a.busS[i], dt, now)
		if name := a.busName(i); name != "" {
			snap.Buses = append(snap.Buses, BusMeter{Name: name, Level: lv})
		}
	}
	if snap.Clipped {
		snap.ClipPeakDB = toDB(math.Float64frombits(a.clipPeak.Load()))
	}
	red := math.Float64frombits(a.reduction.Swap(0))
	a.grS = math.Max(red, a.grS*math.Exp(-dt/meterRMSRelease))
	if a.grS > 1e-4 {
		snap.GainReductionDB = math.Max(20*math.Log10(math.Max(1-a.grS, 1e-6)), -60)
	}
	return snap
}

// ResetClip clears the clip latch and the remembered over level.
func (e *Engine) ResetClip() {
	e.an.clipLatch.Store(false)
	e.an.clipPeak.Store(0)
}

// MasterClipped reports whether the pre-limiter master has reached 0 dBFS
// since the last ResetClip.
func (e *Engine) MasterClipped() bool { return e.an.clipLatch.Load() }

// Scope copies the most recent post-limiter master frames into dst (oldest
// first) without blocking the audio goroutine, and returns how many it
// wrote. At most ScopeFrames/2 frames are available.
func (e *Engine) Scope(dst [][2]float32) int { return e.an.ring.copyRecent(dst) }
