package engine

import (
	"encoding/binary"
	"math"
	"sync"
	"sync/atomic"

	"github.com/ruskilli/filogen/theory"
)

// Params holds all continuous controls.
type Params struct {
	Tempo float64 // BPM
	Swing float64 // 0..1; off-beat position p = 0.5+0.25*Swing of its pair (see StepOffsetSamples)
	// SwingGrid chooses whether 16th pairs or 8th notes are swung.
	SwingGrid SwingGrid
	// Metronome is a monitor-only click, excluded from RenderBars and exports.
	Metronome MetronomeParams
	Master    float64 // 0..1
	Drums     DrumParams
	Bass      BassParams
	Chords    ChordParams
}

// DefaultParams returns the default lo-fi sound.
func DefaultParams() Params {
	return Params{
		Tempo:     80,
		Swing:     0.6,
		Metronome: MetronomeParams{Level: 0.5},
		Master:    0.65,
		Drums:     DrumParams{KickLevel: 0.9, SnareLevel: 0.7, HatLevel: 0.6},
		Bass: BassParams{Waveform: Saw, Cutoff: 420, Resonance: 0.25, EnvAmount: 0.4,
			Decay: 0.3, Level: 0.7, Glide: 0.02},
		Chords: ChordDefaults(ChordKeys),
	}
}

func (p *Params) sanitize() {
	p.Tempo = clamp(p.Tempo, 40, 200)
	p.Swing = clamp(p.Swing, 0, SwingMax)
	if p.SwingGrid != Swing8 {
		p.SwingGrid = Swing16
	}
	p.Metronome.Level = clamp(p.Metronome.Level, 0, 1)
	p.Master = clamp(p.Master, 0, 1)
	p.Drums.KickLevel = clamp(p.Drums.KickLevel, 0, 1)
	p.Drums.SnareLevel = clamp(p.Drums.SnareLevel, 0, 1)
	p.Drums.HatLevel = clamp(p.Drums.HatLevel, 0, 1)
	b := &p.Bass
	b.Cutoff = clamp(b.Cutoff, 30, 12000)
	b.Resonance = clamp(b.Resonance, 0, 1)
	b.EnvAmount = clamp(b.EnvAmount, 0, 1)
	b.Decay = clamp(b.Decay, 0.02, 3)
	b.Level = clamp(b.Level, 0, 1)
	b.Glide = clamp(b.Glide, 0.0005, 0.5)
	c := &p.Chords
	c.Cutoff = clamp(c.Cutoff, 100, 12000)
	c.Attack = clamp(c.Attack, 0.001, 3)
	c.Release = clamp(c.Release, 0.01, 4)
	c.Level = clamp(c.Level, 0, 1)
}

const chunkFrames = 256

// Engine owns the sequencer, instruments and effect chains. Parameter and pattern
// setters, Play, Stop and the status getters are safe to call from any
// goroutine. Read and Render must be called from a single goroutine at a time.
type Engine struct {
	mu      sync.Mutex
	params  Params
	pattern Pattern

	playing  atomic.Bool
	step     atomic.Int32
	bar      atomic.Int32
	counting atomic.Bool

	// audio-goroutine state
	snapParams  Params
	snapPattern Pattern
	running     bool
	gain        float64
	seq         sequencer
	countSeq    sequencer // straight 16th clock used for the count-in bar
	countSteps  int       // count-in steps already fired
	click       click
	drums       *drums
	bass        bass
	chords      chords
	chainMu     sync.Mutex // guards chainSpecs; never taken on the audio goroutine
	chainSpecs  [numTargets]ChainSpec
	chains      [numTargets]atomic.Pointer[Chain]
	lim         limiter
	an          analysis // meters and scope taps (analysis.go)
	bassGate    int
	chordGate   int
	voicings    [BarsPerLoop]theory.Voicing
	voicedFor   [BarsPerLoop]theory.Chord
	voiced      bool
	scratch     [chunkFrames][2]float32
	instBuf     [numTargets][chunkFrames][2]float32 // Master slot doubles as the mix bus
	gainBuf     [chunkFrames]float64
	clickBuf    [chunkFrames]float64
	pend        [BytesPerFrame]byte
	pendOff     int
	pendLen     int
}

// New returns a stopped engine with the default song loaded.
func New() *Engine {
	e := &Engine{
		params:  DefaultParams(),
		pattern: DefaultPattern(),
		drums:   newDrums(),
		lim:     newLimiter(),
	}
	e.step.Store(-1)
	if err := e.SetChain(Master, DefaultMasterChain()); err != nil {
		panic(err)
	}
	return e
}

// Play starts the sequencer from the top of the loop (after one bar of
// metronome clicks when Metronome.CountIn is set).
func (e *Engine) Play() { e.playing.Store(true) }

// Stop halts the sequencer; the output fades to silence within ~0.3 s.
func (e *Engine) Stop() { e.playing.Store(false) }

// IsPlaying reports whether playback has been requested.
func (e *Engine) IsPlaying() bool { return e.playing.Load() }

// IsCountingIn reports whether the count-in bar is currently sounding. While
// it is true CurrentStep is -1 and no pattern step has fired yet.
func (e *Engine) IsCountingIn() bool { return e.counting.Load() }

// CurrentStep returns the most recently triggered step (0..15), or -1 when stopped.
func (e *Engine) CurrentStep() int { return int(e.step.Load()) }

// CurrentBar returns the bar (0..3) of the most recently triggered step.
func (e *Engine) CurrentBar() int { return int(e.bar.Load()) }

// CurrentChord returns the chord of the bar most recently triggered, or the
// first chord of the progression while stopped. Instruments and UI that need
// "the chord now" (an arpeggiator, fills, a lead) should use this.
func (e *Engine) CurrentChord() theory.Chord {
	bar := int(e.bar.Load())
	if e.step.Load() < 0 || bar < 0 || bar >= BarsPerLoop {
		bar = 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pattern.Progression[bar]
}

// Params returns a copy of the current parameters.
func (e *Engine) Params() Params {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.params
}

// SetParams replaces all parameters (values are clamped to valid ranges).
func (e *Engine) SetParams(p Params) {
	p.sanitize()
	e.mu.Lock()
	e.params = p
	e.mu.Unlock()
}

// UpdateParams applies fn to the parameters atomically.
func (e *Engine) UpdateParams(fn func(*Params)) {
	e.mu.Lock()
	fn(&e.params)
	e.params.sanitize()
	e.mu.Unlock()
}

// Pattern returns a copy of the current pattern.
func (e *Engine) Pattern() Pattern {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pattern
}

// SetPattern replaces the pattern.
func (e *Engine) SetPattern(p Pattern) {
	p.sanitize()
	e.mu.Lock()
	e.pattern = p
	e.mu.Unlock()
}

// UpdatePattern applies fn to the pattern atomically.
func (e *Engine) UpdatePattern(fn func(*Pattern)) {
	e.mu.Lock()
	fn(&e.pattern)
	e.pattern.sanitize()
	e.mu.Unlock()
}

// Read implements io.Reader, producing interleaved little-endian float32
// stereo frames. It never returns an error and always fills p.
func (e *Engine) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if e.pendOff < e.pendLen {
			c := copy(p[n:], e.pend[e.pendOff:e.pendLen])
			n += c
			e.pendOff += c
			continue
		}
		whole := (len(p) - n) / BytesPerFrame
		if whole == 0 {
			e.renderChunk(e.scratch[:1])
			putFrame(e.pend[:], e.scratch[0])
			e.pendOff, e.pendLen = 0, BytesPerFrame
			continue
		}
		whole = min(whole, chunkFrames)
		e.renderChunk(e.scratch[:whole])
		for i := 0; i < whole; i++ {
			putFrame(p[n+i*BytesPerFrame:], e.scratch[i])
		}
		n += whole * BytesPerFrame
	}
	return n, nil
}

func putFrame(b []byte, f [2]float32) {
	binary.LittleEndian.PutUint32(b, math.Float32bits(f[0]))
	binary.LittleEndian.PutUint32(b[4:], math.Float32bits(f[1]))
}

// Render produces the next frames of audio as [left, right] pairs.
func (e *Engine) Render(frames int) [][2]float32 {
	out := make([][2]float32, frames)
	for i := 0; i < frames; i += chunkFrames {
		e.renderChunk(out[i:min(i+chunkFrames, frames)])
	}
	return out
}

// RenderBars renders a fresh copy of the current song for the given number
// of bars (from the top of the loop) on a private engine, so it is safe to
// call while the live engine is playing. A short fade-out avoids a click.
//
// The metronome (including its count-in) is always forced off here: it is a
// monitoring aid and must never end up in WAV exports or offline renders.
// Use RenderMetronomeBars to audition the click itself.
func (e *Engine) RenderBars(bars int) [][2]float32 {
	c := New()
	p := e.Params()
	p.Metronome = MetronomeParams{Level: p.Metronome.Level}
	c.SetParams(p)
	c.SetPattern(e.Pattern())
	for t := Master; t < numTargets; t++ {
		if err := c.SetChain(t, e.Chain(t)); err != nil {
			panic(err) // the spec was built from live effects
		}
	}
	c.Play()
	frames := int(float64(bars*StepsPerBar) * 60 / c.params.Tempo / 4 * SampleRate)
	out := c.Render(frames)
	fade := min(frames, SampleRate/20)
	for i := 0; i < fade; i++ {
		g := float32(fade-i) / float32(fade)
		out[frames-fade+i][0] *= g
		out[frames-fade+i][1] *= g
	}
	return out
}

// RenderMetronomeBars renders only the metronome: one count-in bar followed
// by the given number of bars, at the current tempo and metronome level, on a
// private engine with every instrument silent and every effect chain empty. It is the
// only offline path that contains the click and exists for auditioning.
func (e *Engine) RenderMetronomeBars(bars int) [][2]float32 {
	c := New()
	p := e.Params()
	p.Metronome.On, p.Metronome.CountIn = true, true
	c.SetParams(p)
	_ = c.SetChain(Master, nil)
	c.SetPattern(Pattern{})
	c.Play()
	return c.Render((bars + 1) * int(float64(StepsPerBar)*60/c.params.Tempo/4*SampleRate))
}

func (e *Engine) renderChunk(out [][2]float32) {
	e.mu.Lock()
	e.snapParams = e.params
	e.snapPattern = e.pattern
	e.mu.Unlock()
	p := &e.snapParams
	if !e.voiced || e.snapPattern.Progression != e.voicedFor {
		e.voicedFor = e.snapPattern.Progression
		theory.VoiceLoop(e.voicings[:], e.voicedFor[:])
		e.voiced = true
	}

	want := e.playing.Load()
	if want && !e.running {
		e.seq.reset()
		e.countSeq.reset()
		e.countSteps = 0
		e.counting.Store(p.Metronome.CountIn)
		e.running = true
	} else if !want && e.running {
		e.chords.releaseAll()
		e.bass.noteOff()
		e.bassGate = 0
		e.chordGate = 0
		e.running = false
		e.counting.Store(false)
		e.step.Store(-1)
	}

	e.bass.setParams(p.Bass)
	e.chords.setParams(p.Chords)

	const up = 1.0 / (0.005 * SampleRate)
	const down = 1.0 / (0.3 * SampleRate)
	n := len(out)
	active := false
	for i := 0; i < n; i++ {
		if e.running {
			if e.counting.Load() {
				if _, ok := e.countSeq.tick(p.Tempo, 0, Swing16); ok {
					if e.countSteps == StepsPerBar {
						e.counting.Store(false)
					} else {
						if e.countSteps%4 == 0 {
							e.click.trigger(e.countSteps == 0, p.Metronome.Level)
						}
						e.countSteps++
					}
				}
			}
			if !e.counting.Load() {
				if idx, ok := e.seq.tick(p.Tempo, p.Swing, p.SwingGrid); ok {
					e.fire(idx)
				}
			}
			e.gain = math.Min(1, e.gain+up)
		} else {
			e.gain = math.Max(0, e.gain-down)
		}
		// The click bypasses master level and effects: monitor only.
		e.clickBuf[i] = e.click.next()
		e.gainBuf[i] = e.gain
		if e.gain == 0 {
			e.instBuf[Drums][i], e.instBuf[Bass][i], e.instBuf[Chords][i] = [2]float32{}, [2]float32{}, [2]float32{}
			continue
		}
		active = true
		if e.bassGate > 0 {
			if e.bassGate--; e.bassGate == 0 {
				e.bass.noteOff()
			}
		}
		if e.chordGate > 0 {
			if e.chordGate--; e.chordGate == 0 {
				e.chords.releaseAll()
			}
		}
		dl, dr := e.drums.next(p.Drums)
		bv := e.bass.next()
		cl, cr := e.chords.next()
		e.instBuf[Drums][i] = [2]float32{float32(dl), float32(dr)}
		e.instBuf[Bass][i] = [2]float32{float32(bv), float32(bv)}
		e.instBuf[Chords][i] = [2]float32{float32(cl), float32(cr)}
	}
	if !active {
		for i := range out {
			c := float32(e.clickBuf[i])
			out[i] = [2]float32{c, c}
		}
		e.an.observeIdle(out) // analysis hook
		return
	}
	// Each instrument runs through its own chain, the sum through the master chain.
	mixBus := e.instBuf[Master][:n]
	master := float32(p.Master)
	for i := 0; i < n; i++ {
		mixBus[i] = [2]float32{}
	}
	for t := Drums; t < numTargets; t++ {
		buf := e.instBuf[t][:n]
		if c := e.chains[t].Load(); c != nil {
			c.Process(buf)
		}
		e.an.observeBus(int(t)-1, buf) // analysis hook: bus tap after its chain
		for i := range buf {
			mixBus[i][0] += buf[i][0]
			mixBus[i][1] += buf[i][1]
		}
	}
	for i := range mixBus {
		g := master * float32(e.gainBuf[i])
		mixBus[i][0] *= g
		mixBus[i][1] *= g
	}
	if c := e.chains[Master].Load(); c != nil {
		c.Process(mixBus)
	}
	e.an.observePre(mixBus) // analysis hook: pre-limiter master tap
	for i := range mixBus {
		l, r := e.lim.process(float64(mixBus[i][0]), float64(mixBus[i][1]))
		c := e.clickBuf[i]
		out[i] = [2]float32{float32(l + c), float32(r + c)}
	}
	e.an.observePost(out, e.lim.takeReduction()) // analysis hook: post-limiter tap + scope ring
}

// fire triggers everything scheduled on the given step index (0..63).
func (e *Engine) fire(idx int) {
	pat := &e.snapPattern
	step, bar := idx%StepsPerBar, idx/StepsPerBar
	e.step.Store(int32(step))
	e.bar.Store(int32(bar))
	chord := &pat.Progression[bar]
	if m := e.snapParams.Metronome; m.On && step%4 == 0 {
		e.click.trigger(step == 0, m.Level)
	}

	if cs := pat.ChordSteps[step]; cs.On {
		voicing := bar
		if cs.Push {
			voicing = (bar + 1) % BarsPerLoop
		}
		e.chords.releaseAll()
		e.chords.trigger(&e.voicings[voicing], pat.Transpose, cs.Strum)
		e.chordGate = int(float64(cs.Length) * 60 / e.snapParams.Tempo / 4 * SampleRate)
	}
	if pat.Kick[step] {
		e.drums.kick.trigger(1)
	}
	if pat.Snare[step] {
		e.drums.snare.trigger(1)
	}
	if pat.Hat[step] {
		vel := 0.4
		switch {
		case step%4 == 0:
			vel = 1
		case step%2 == 0:
			vel = 0.65
		}
		e.drums.hat.trigger(vel)
	}
	if bs := pat.Bass[step]; bs.On {
		pc := theory.PitchClass(chord.BassPC() + pat.Transpose)
		e.bass.noteOn(36+pc+bs.Semitone, 1)
		gate := 1
		for j := step + 1; j < StepsPerBar && j-step < 4 && !pat.Bass[j].On; j++ {
			gate++
		}
		e.bassGate = int(float64(gate) * 60 / e.snapParams.Tempo / 4 * SampleRate * 0.92)
	}
}
