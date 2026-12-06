package engine

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	"github.com/ruskilli/filogen/theory"
)

// Params is the convenience view of the song-wide controls that the
// original UI edits. Tempo, Swing and SwingGrid are the Song's BPM, Swing and
// SwingGrid; Drums, Bass and Chords are the parameters of the first kick,
// snare, hat, bass and chords instruments; Master and Metronome belong to the
// session and are not part of the Song.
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
		Master:    0.53,
		Drums:     DrumParams{KickLevel: 0.9, SnareLevel: 0.7, HatLevel: 0.6},
		Bass: BassParams{Waveform: Saw, Cutoff: 420, Resonance: 0.25, EnvAmount: 0.4,
			Decay: 0.3, Level: 0.7, GlideTime: 0.08},
		Chords: ChordDefaults(ChordKeys),
	}
}

func (p *Params) sanitize() {
	p.Tempo = clamp(p.Tempo, TempoMin, TempoMax)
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
	b.Glide = GlideMode(clamp(float64(b.Glide), 0, float64(GlideAlways)))
	b.GlideTime = clamp(b.GlideTime, 0.005, 1)
	c := &p.Chords
	c.Cutoff = clamp(c.Cutoff, 100, 12000)
	c.Attack = clamp(c.Attack, 0.001, 3)
	c.Release = clamp(c.Release, 0.01, 4)
	c.Level = clamp(c.Level, 0, 1)
}

const chunkFrames = 256

// session holds the monitor-only settings that are not part of a Song.
type session struct {
	Master    float64
	Metronome MetronomeParams
}

// Engine plays a Song. All methods are safe to call from any goroutine,
// except Read and Render, which must be called from a single goroutine at a
// time. The song is held as an immutable snapshot: every edit publishes a new
// one that the audio goroutine picks up at its next chunk, so edits never
// glitch or block it.
type Engine struct {
	writeMu    sync.Mutex // serialises read-modify-write edits
	mu         sync.Mutex // guards the fields below, held briefly
	song       *Song
	sess       session
	gridProg   [BarsPerLoop]theory.Chord
	firstChord theory.Chord

	playing   atomic.Bool
	counting  atomic.Bool
	step      atomic.Int32
	bar       atomic.Int32
	posOrd    atomic.Int32
	posPat    atomic.Int32
	posRow    atomic.Int32
	lastChord atomic.Pointer[theory.Chord]

	chainMu    sync.Mutex // guards chainSpecs; never taken on the audio goroutine
	chainSpecs map[int]ChainSpec
	chainOff   map[int]bool                   // whole-chain bypass by key; guarded by chainMu
	chainTab   atomic.Pointer[map[int]*Chain] // key 0 = master, else instrument ID
	mute       muteState                      // per-channel mute/solo, see mute.go

	// audio-goroutine state
	snapSong    *Song
	snapSess    session
	bound       *Song
	instByID    map[int]*Instrument
	slotByID    map[int]int
	patByID     map[int]*TrackPattern
	chans       []*channel
	buses       [][chunkFrames][2]float32
	running     bool
	gain        float64
	countSeq    sequencer // straight 16th clock used for the count-in bar
	countSteps  int       // count-in steps already fired
	click       click
	clock       rowClock
	ordIdx, row int
	bpm         float64 // runtime tempo (Fxx may change it); follows Song.BPM edits
	boundBPM    float64
	speed       int
	jumpOrd     int
	breakRow    int
	started     bool
	beatRow     int // rows fired since Play, for the metronome
	wraps       int
	sampleCount int64
	wrapSample  int64
	lim         limiter
	fade        fadeState // master fade, see fade.go
	fadeBuf     [chunkFrames]float32
	ringOut     bool     // offline tail: keep the output open after the transport stopped
	an          analysis // meters and scope taps (analysis.go)
	scratch     [chunkFrames][2]float32
	mix         [chunkFrames][2]float32
	gainBuf     [chunkFrames]float64
	clickBuf    [chunkFrames]float64
	pend        [BytesPerFrame]byte
	pendOff     int
	pendLen     int
}

// New returns a stopped engine with DefaultSong loaded.
func New() *Engine {
	e := &Engine{
		sess: session{Master: DefaultParams().Master, Metronome: DefaultParams().Metronome},
		lim:  newLimiter(),
	}
	e.fade.init()
	e.step.Store(-1)
	e.bar.Store(-1)
	e.posOrd.Store(-1)
	e.posPat.Store(-1)
	e.posRow.Store(-1)
	e.gridProg = DefaultPattern().Progression
	if err := e.SetSong(DefaultSong()); err != nil {
		panic(err)
	}
	return e
}

// Play starts the song from the top (after one bar of metronome clicks when
// Metronome.CountIn is set).
func (e *Engine) Play() {
	e.cancelFade(fadeReqRestore)
	e.playing.Store(true)
}

// Stop halts playback; the output fades to silence within ~0.3 s.
func (e *Engine) Stop() {
	e.cancelFade(fadeReqHold)
	e.playing.Store(false)
}

// IsPlaying reports whether playback has been requested.
func (e *Engine) IsPlaying() bool { return e.playing.Load() }

// IsCountingIn reports whether the count-in bar is currently sounding. While
// it is true CurrentStep is -1 and no row has fired yet.
func (e *Engine) IsCountingIn() bool { return e.counting.Load() }

// CurrentStep returns the position of the most recently fired row within its
// bar (row modulo RowsPerBeat*BeatsPerBar, 0..15 by default), or -1 when stopped.
func (e *Engine) CurrentStep() int { return int(e.step.Load()) }

// CurrentBar returns the bar of the most recently fired row within its pattern.
func (e *Engine) CurrentBar() int { return int(e.bar.Load()) }

// Position returns the playhead: the index in the order list, the ID of the
// pattern and the row most recently fired. All three are -1 when stopped.
func (e *Engine) Position() (orderIdx, patternID, row int) {
	return int(e.posOrd.Load()), int(e.posPat.Load()), int(e.posRow.Load())
}

// CurrentChord returns the chord most recently played on any chords channel,
// or, while stopped, the first chord of the song. Instruments and UI that
// need "the chord now" (an arpeggiator, fills, a lead) should use this.
func (e *Engine) CurrentChord() theory.Chord {
	e.mu.Lock()
	first := e.firstChord
	e.mu.Unlock()
	if e.step.Load() < 0 {
		return first
	}
	if c := e.lastChord.Load(); c != nil {
		return *c
	}
	return first
}

// Meter returns the song's rows per beat and beats per bar, which views use
// to group rows.
func (e *Engine) Meter() (rowsPerBeat, beatsPerBar int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.song.RowsPerBeat, e.song.BeatsPerBar
}

// ---- song ----

// SetSong replaces the song with a validated copy. Values are clamped to
// their ranges; structural problems (see Song.Validate) return an error and
// change nothing. Effect chains with unchanged structure are updated in
// place without resetting effect state. Playback continues from its current
// position.
func (e *Engine) SetSong(s *Song) error {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	return e.setSongLocked(s)
}

func (e *Engine) setSongLocked(s *Song) error {
	c := s.Clone()
	c.normalize()
	if err := c.Validate(); err != nil {
		return err
	}
	specs := map[int]ChainSpec{0: c.Master}
	off := map[int]bool{0: c.MasterBypass}
	for _, in := range c.Instruments {
		specs[in.ID] = in.Chain
		off[in.ID] = in.ChainBypass
	}
	e.chainMu.Lock()
	e.chainOff = off
	e.chainMu.Unlock()
	norm, err := e.updateChains(specs, true)
	if err != nil {
		return err
	}
	e.applyChainOff()
	c.Master = norm[0]
	for i := range c.Instruments {
		c.Instruments[i].Chain = norm[c.Instruments[i].ID]
	}
	e.mu.Lock()
	e.publishLocked(c)
	e.mu.Unlock()
	return nil
}

// publishLocked installs a validated snapshot; e.mu must be held.
func (e *Engine) publishLocked(c *Song) {
	e.song = c
	e.firstChord = firstChordOf(c)
	e.gridProg = gridProgression(c, e.gridProg)
	syncGridHints(c, e.gridProg)
	e.an.nameBuses(c)
}

func firstChordOf(s *Song) theory.Chord {
	for _, id := range s.Order {
		p := s.Pattern(id)
		for _, row := range p.Cells {
			for _, c := range row {
				if c.HasChord() {
					return c.Chord
				}
			}
		}
	}
	return theory.Chord{}
}

// Song returns a deep copy of the current song, including live effect chains.
func (e *Engine) Song() *Song {
	e.mu.Lock()
	s := e.song.shallowClone()
	e.mu.Unlock()
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	s.Master = e.chainSpecs[0].Clone()
	for i := range s.Instruments {
		s.Instruments[i].Chain = e.chainSpecs[s.Instruments[i].ID].Clone()
	}
	for i, p := range s.Patterns {
		s.Patterns[i] = p.Clone()
	}
	return s
}

// UpdateSong applies fn to a copy of the song and installs the result if it
// is valid. It is the way to edit anything but single cells.
func (e *Engine) UpdateSong(fn func(*Song)) error {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	s := e.Song()
	fn(s)
	return e.setSongLocked(s)
}

// EditCell replaces one cell without disturbing playback. Only the edited
// pattern is copied.
func (e *Engine) EditCell(patternID, row, channel int, cell Cell) error {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	e.mu.Lock()
	cur := e.song
	e.mu.Unlock()
	pi := -1
	for i, p := range cur.Patterns {
		if p.ID == patternID {
			pi = i
		}
	}
	if pi < 0 {
		return fmt.Errorf("engine: no pattern %02X", patternID)
	}
	p := cur.Patterns[pi]
	if row < 0 || row >= p.Rows || channel < 0 || channel >= p.Channels {
		return fmt.Errorf("engine: cell (row %d, channel %d) outside pattern %02X (%d rows, %d channels)", row, channel, patternID, p.Rows, p.Channels)
	}
	ids := map[int]bool{}
	for _, in := range cur.Instruments {
		ids[in.ID] = true
	}
	if cell.Vol > VolMax {
		cell.Vol = VolMax
	}
	if cell.HasChord() {
		cell.Chord = cell.Chord.Sanitized()
	}
	if err := validateCell(cell, ids); err != nil {
		return fmt.Errorf("engine: %w", err)
	}
	np := p.Clone()
	np.Cells[row][channel] = cell
	ns := cur.shallowClone()
	ns.Patterns[pi] = np
	e.mu.Lock()
	e.publishLocked(ns)
	e.mu.Unlock()
	return nil
}

// ---- compatibility views: Params and Pattern ----

func paramsOf(s *Song, sess session) Params {
	p := Params{Tempo: s.BPM, Swing: s.Swing, SwingGrid: s.SwingGrid, Metronome: sess.Metronome, Master: sess.Master}
	if in := s.firstOfType(TypeKick); in != nil {
		p.Drums.KickLevel = in.Params["level"]
	}
	if in := s.firstOfType(TypeSnare); in != nil {
		p.Drums.SnareLevel = in.Params["level"]
	}
	if in := s.firstOfType(TypeHat); in != nil {
		p.Drums.HatLevel = in.Params["level"]
	}
	if in := s.firstOfType(TypeBass); in != nil {
		p.Bass = bassParamsOf(in.Params)
	}
	if in := s.firstOfType(TypeChords); in != nil {
		p.Chords = chordParamsOf(in)
	}
	return p
}

func writeParams(s *Song, p Params) {
	s.BPM, s.Swing, s.SwingGrid = p.Tempo, p.Swing, p.SwingGrid
	set := func(typ string, m map[string]float64) {
		if in := s.firstOfType(typ); in != nil {
			in.Params = normalizeInstrumentParams(typ, m)
		}
	}
	set(TypeKick, map[string]float64{"level": p.Drums.KickLevel})
	set(TypeSnare, map[string]float64{"level": p.Drums.SnareLevel})
	set(TypeHat, map[string]float64{"level": p.Drums.HatLevel})
	set(TypeBass, bassParamMap(p.Bass))
	if in := s.firstOfType(TypeChords); in != nil {
		writeChordParams(in, p.Chords)
	}
}

// Params returns a copy of the current parameters.
func (e *Engine) Params() Params {
	e.mu.Lock()
	defer e.mu.Unlock()
	return paramsOf(e.song, e.sess)
}

// SetParams replaces all parameters (values are clamped to valid ranges).
func (e *Engine) SetParams(p Params) {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	e.setParamsLocked(p)
}

func (e *Engine) setParamsLocked(p Params) {
	p.sanitize()
	e.mu.Lock()
	ns := e.song.shallowClone()
	writeParams(ns, p)
	ns.normalize()
	e.song = ns
	e.sess = session{Master: p.Master, Metronome: p.Metronome}
	e.mu.Unlock()
}

// UpdateParams applies fn to the parameters atomically.
func (e *Engine) UpdateParams(fn func(*Params)) {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	p := e.Params()
	fn(&p)
	e.setParamsLocked(p)
}

// Pattern returns the grid view of the song (see gridview.go).
func (e *Engine) Pattern() Pattern {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.gridProg = gridProgression(e.song, e.gridProg)
	return gridPattern(e.song, e.gridProg)
}

// SetPattern writes a grid-view Pattern into the song (see gridview.go).
func (e *Engine) SetPattern(p Pattern) {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	e.setPatternLocked(p)
}

func (e *Engine) setPatternLocked(p Pattern) {
	p.sanitize()
	e.mu.Lock()
	ns := e.song.shallowClone()
	applyGridPattern(ns, p)
	ns.normalize()
	e.song = ns
	e.gridProg = p.Progression
	e.firstChord = firstChordOf(ns)
	e.an.nameBuses(ns)
	e.mu.Unlock()
}

// UpdatePattern applies fn to the grid view atomically.
func (e *Engine) UpdatePattern(fn func(*Pattern)) {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	p := e.Pattern()
	fn(&p)
	e.setPatternLocked(p)
}

// ---- audio ----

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

// offlineCopy returns a private engine holding this engine's song and
// effects, with the metronome (including its count-in) forced off: it is a
// monitoring aid and must never end up in WAV exports or offline renders.
func (e *Engine) offlineCopy() *Engine {
	c := New()
	if err := c.SetSong(e.Song()); err != nil {
		panic(err) // the live song was validated
	}
	e.mu.Lock()
	sess := e.sess
	e.mu.Unlock()
	sess.Metronome = MetronomeParams{Level: sess.Metronome.Level}
	c.sess = sess
	c.mute.tab.Store(e.mute.tab.Load()) // exports hear what the user hears
	return c
}

func fadeTail(out [][2]float32) {
	fade := min(len(out), SampleRate/20)
	for i := 0; i < fade; i++ {
		g := float32(fade-i) / float32(fade)
		out[len(out)-fade+i][0] *= g
		out[len(out)-fade+i][1] *= g
	}
}

// RenderBars renders a fresh copy of the current song for the given number
// of bars (4 beats each, from the top of the song) on a private engine, so
// it is safe to call while the live engine is playing. A short fade-out
// avoids a click. The metronome is never included; use RenderMetronomeBars
// to audition the click itself.
func (e *Engine) RenderBars(bars int) [][2]float32 {
	c := e.offlineCopy()
	c.Play()
	frames := int(float64(bars*StepsPerBar) * 60 / c.Params().Tempo / 4 * SampleRate)
	out := c.Render(frames)
	fadeTail(out)
	return out
}

// maxRenderSongFrames caps RenderSong at one hour.
const maxRenderSongFrames = 3600 * SampleRate

// RenderSong renders the song from the top through its order list the given
// number of times (loops >= 1), ending exactly at the loop point, with the
// same isolation as RenderBars. Tempo changes made by Fxx are honoured.
func (e *Engine) RenderSong(loops int) [][2]float32 {
	c := e.offlineCopy()
	c.Play()
	var out [][2]float32
	for len(out) < maxRenderSongFrames {
		out = append(out, c.Render(chunkFrames)...)
		if c.wraps >= loops {
			break
		}
	}
	if c.wraps >= loops {
		out = out[:min(int(c.wrapSample), len(out))]
	}
	fadeTail(out)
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
	c.SetPattern(Pattern{})
	c.Play()
	return c.Render((bars + 1) * int(float64(StepsPerBar)*60/p.Tempo/4*SampleRate))
}

func (e *Engine) renderChunk(out [][2]float32) {
	e.mu.Lock()
	e.snapSong = e.song
	e.snapSess = e.sess
	e.mu.Unlock()
	s, sess := e.snapSong, &e.snapSess
	if s != e.bound {
		e.rebind(s)
	}

	e.fade.poll(e.running)
	want := e.playing.Load()
	if want && !e.running {
		e.startPlayback()
		e.countSeq.reset()
		e.countSteps = 0
		e.counting.Store(sess.Metronome.CountIn)
		e.running = true
	} else if !want && e.running {
		e.stopPlayback()
		e.running = false
		e.counting.Store(false)
		e.step.Store(-1)
		e.bar.Store(-1)
		e.posOrd.Store(-1)
		e.posPat.Store(-1)
		e.posRow.Store(-1)
	}

	const up = 1.0 / (0.005 * SampleRate)
	const down = 1.0 / (0.3 * SampleRate)
	n := len(out)
	for slot := range s.Instruments {
		clear(e.buses[slot][:n])
	}
	active := false
	muteTab := e.mute.tab.Load()
	for i, ch := range e.chans {
		ch.gainWant = 0
		if muteTab.audible(i) && i < len(s.Channels) {
			ch.gainWant = s.Channels[i].Gain()
		}
	}
	for i := 0; i < n; i++ {
		if e.running {
			if e.counting.Load() {
				if _, ok := e.countSeq.tick(e.bpm, 0, Swing16); ok {
					if e.countSteps == 4*s.BeatsPerBar {
						e.counting.Store(false)
					} else {
						if e.countSteps%4 == 0 {
							e.click.trigger(e.countSteps == 0, sess.Metronome.Level)
						}
						e.countSteps++
					}
				}
			}
			if !e.counting.Load() {
				if e.clock.rowDue() {
					e.fireRow()
				}
				for e.clock.tickDue() {
					t := e.clock.tickNo
					e.clock.tickFired()
					e.runTick(t)
				}
				e.clock.advance()
			}
			e.gain = math.Min(1, e.gain+up)
		} else if !e.ringOut {
			e.gain = math.Max(0, e.gain-down)
		}
		fg, done := e.fade.next()
		e.fadeBuf[i] = float32(fg)
		if done != 0 {
			e.fadeFinished(done)
		}
		e.sampleCount++
		// The click bypasses master level and effects: monitor only.
		e.clickBuf[i] = e.click.next()
		e.gainBuf[i] = e.gain
		if e.gain == 0 {
			continue
		}
		active = true
		for _, ch := range e.chans {
			ch.stepPan()
			mg := ch.stepMute() // mute/solo ramp, see mute.go
			for _, v := range ch.voices {
				l, r := v.next()
				l, r = l*mg, r*mg
				if v.isMono() {
					l, r = l*ch.mgl, r*ch.mgr
				} else {
					l, r = l*ch.sgl, r*ch.sgr
				}
				b := &e.buses[v.slot][i]
				b[0] += float32(l)
				b[1] += float32(r)
			}
		}
	}
	e.fade.pos.Store(math.Float64bits(e.fade.p))
	if !active {
		for i := range out {
			c := float32(e.clickBuf[i])
			out[i] = [2]float32{c, c}
		}
		e.an.observeIdle(out) // analysis hook
		return
	}
	// Each instrument runs through its own chain, the sum through the master chain.
	tab := e.chainTab.Load()
	mixBus := e.mix[:n]
	for i := range mixBus {
		mixBus[i] = [2]float32{}
	}
	for slot := range s.Instruments {
		buf := e.buses[slot][:n]
		if tab != nil {
			if c := (*tab)[s.Instruments[slot].ID]; c != nil {
				c.Process(buf)
			}
		}
		e.an.observeBus(slot, buf) // analysis hook: bus tap after its chain (first MaxBuses instruments)
		for i := range buf {
			mixBus[i][0] += buf[i][0]
			mixBus[i][1] += buf[i][1]
		}
	}
	master := float32(sess.Master)
	for i := range mixBus {
		g := master * float32(e.gainBuf[i])
		mixBus[i][0] *= g
		mixBus[i][1] *= g
	}
	if tab != nil {
		if c := (*tab)[0]; c != nil {
			c.Process(mixBus)
		}
	}
	e.an.observePre(mixBus) // analysis hook: pre-limiter master tap, after the master chain
	for i := range mixBus {
		l, r := e.lim.process(float64(mixBus[i][0]), float64(mixBus[i][1]))
		c := e.clickBuf[i]
		// The master fade comes after the limiter; the click is never faded.
		fg := float64(e.fadeBuf[i])
		out[i] = [2]float32{float32(l*fg + c), float32(r*fg + c)}
	}
	e.an.observePost(out, e.lim.takeReduction()) // analysis hook: post-limiter tap + scope ring
}
