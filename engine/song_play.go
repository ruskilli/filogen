package engine

import (
	"math"

	"github.com/ruskilli/filogen/engine/instruments/bass"
	"github.com/ruskilli/filogen/theory"
)

type instType uint8

const (
	itKick instType = iota
	itSnare
	itHat
	itBass
	itChords
	itDrumVoice
)

func instTypeOf(s string) instType {
	switch s {
	case TypeSnare:
		return itSnare
	case TypeHat:
		return itHat
	case TypeBass:
		return itBass
	case TypeChords:
		return itChords
	}
	if IsToneType(s) {
		return itChords
	}
	if isDrumVoiceType(s) {
		return itDrumVoice
	}
	return itKick
}

// voice is one instrument instance owned by one channel. Bass and drum
// voices are monophonic; a chords voice is polyphonic. Its output goes to the
// bus of its instrument (slot).
type voice struct {
	id    int
	typ   instType
	slot  int
	level float64 // drum level
	kick  *kick
	snare *snare
	hat   *hat
	bass  *bass.Synth
	chord *chordLayer
	drum  *drumPlayer // drum-voice instruments (clap, openhat, ...)
	tone  string      // tone type of a chord-layer voice
}

func newVoice(in *Instrument) *voice {
	v := &voice{id: in.ID, typ: instTypeOf(in.Type)}
	switch v.typ {
	case itKick:
		v.kick = &kick{noise: NewNoise(11)}
	case itSnare:
		v.snare = &snare{noise: NewNoise(22)}
		v.snare.bp.Set(1900, 0.5)
	case itHat:
		v.hat = &hat{noise: NewNoise(33)}
		v.hat.hp.Set(7000, 0.2)
	case itBass:
		v.bass = &bass.Synth{}
	case itDrumVoice:
		if v.drum = newDrumPlayer(in.Type); v.drum == nil {
			v.typ, v.kick = itKick, &kick{noise: NewNoise(11)} // unreachable for validated songs
		}
	case itChords:
		if g, err := NewToneGen(in.Type); err == nil {
			v.chord, v.tone = newChordLayer(g), in.Type
		} else {
			v.typ, v.kick = itKick, &kick{noise: NewNoise(11)} // unreachable for validated songs
		}
	}
	v.setParams(in)
	return v
}

func (v *voice) setParams(in *Instrument) {
	switch v.typ {
	case itBass:
		v.bass.SetParams(bassParamsOf(in.Params))
	case itChords:
		v.chord.setParams(in.Params)
	case itDrumVoice:
		v.drum.setParams(in.Params)
	default:
		v.level = in.Params["level"]
	}
}

// isMono reports whether the voice output is a mono source (equal-power pan)
// rather than a stereo one (balance).
func (v *voice) isMono() bool {
	return v.typ == itKick || v.typ == itSnare || v.typ == itBass || v.typ == itDrumVoice
}

func (v *voice) next() (l, r float64) {
	switch v.typ {
	case itKick:
		k := v.kick.next() * v.level * 0.9
		return k, k
	case itSnare:
		s := v.snare.next() * v.level * 0.8
		return s, s
	case itHat:
		h := v.hat.next() * v.level
		return h * 0.75, h
	case itBass:
		b := v.bass.Next()
		return b, b
	case itDrumVoice:
		return v.drum.next()
	}
	return v.chord.next()
}

func (v *voice) setVol(vol float64) {
	switch v.typ {
	case itKick:
		v.kick.vel = vol
	case itSnare:
		v.snare.vel = vol
	case itHat:
		v.hat.vel = vol
	case itBass:
		v.bass.SetVelocity(vol)
	case itChords:
		v.chord.volMul = math.Max(vol, 1e-9)
	}
}

func (v *voice) release() {
	switch v.typ {
	case itBass:
		v.bass.NoteOff()
	case itChords:
		v.chord.releaseAll()
	}
}

// Pan laws. Both leave a centred channel untouched (gain exactly 1), so a
// song with all channels centred sounds as it did before panning existed.
//
// Mono sources (kick, snare, bass) are placed equal-power: gains
// sqrt2*cos/sin((pan+1)*pi/4), -3 dB per side at the centre normalised so
// the centre gain is 1; hard left is +3 dB on the left and silent on the
// right. Stereo sources (hat, chords) use a balance control: the side away
// from the pan is attenuated by cos(|pan|*pi/2) and the other is untouched.
func monoPanGains(p float64) (l, r float64) {
	if p == 0 {
		return 1, 1
	}
	a := (p + 1) * math.Pi / 4
	return math.Cos(a) * math.Sqrt2, math.Sin(a) * math.Sqrt2
}

func balancePanGains(p float64) (l, r float64) {
	switch {
	case p > 0:
		return math.Cos(p * math.Pi / 2), 1
	case p < 0:
		return 1, math.Cos(-p * math.Pi / 2)
	}
	return 1, 1
}

// panCoef smooths pan changes with a ~5 ms one-pole ramp.
var panCoef = 1 - math.Exp(-1/(0.005*SampleRate))

// channel is the playback state of one song channel.
type channel struct {
	voices []*voice
	cur    *voice
	instID int

	vol     int // 0..64
	hasNote bool
	pitch   float64 // live MIDI pitch (slides)
	ref     float64 // pitch at trigger (reference for chord pitch ratio)
	target  float64 // tone portamento target
	porta   int     // tone portamento speed memory

	fx      byte
	fxp     uint8
	arpOn   bool
	arpPrev bool

	last    theory.Voicing
	hasLast bool

	defPan, pan, panTarget float64
	mgl, mgr, sgl, sgr     float64

	mg       float64 // smoothed mute/solo/volume gain (mute.go)
	gainWant float64 // its target
}

func newChannel(defPan float64) *channel {
	c := &channel{defPan: defPan, mg: 1, gainWant: 1}
	c.resetState()
	return c
}

// resetState prepares the channel for (re)starting playback; voices keep ringing.
func (c *channel) resetState() {
	c.cur, c.instID, c.vol = nil, 0, 64
	c.hasNote, c.porta = false, 0
	for _, v := range c.voices {
		if v.bass != nil {
			v.bass.Reset() // no glide from a stale pitch
		}
	}
	c.fx, c.fxp, c.arpOn, c.arpPrev = 0, 0, false, false
	c.hasLast = false
	c.pan, c.panTarget = c.defPan, c.defPan
	c.updatePanGains()
}

func (c *channel) updatePanGains() {
	c.mgl, c.mgr = monoPanGains(c.pan)
	c.sgl, c.sgr = balancePanGains(c.pan)
}

func (c *channel) stepPan() {
	if c.pan == c.panTarget {
		return
	}
	c.pan += (c.panTarget - c.pan) * panCoef
	if math.Abs(c.panTarget-c.pan) < 1e-5 {
		c.pan = c.panTarget
	}
	c.updatePanGains()
}

func (c *channel) voiceFor(in *Instrument, slot int) *voice {
	for _, v := range c.voices {
		if v.id == in.ID {
			return v
		}
	}
	v := newVoice(in)
	v.slot = slot
	c.voices = append(c.voices, v)
	return v
}

func (c *channel) releaseAll() {
	for _, v := range c.voices {
		v.release()
	}
}

func (c *channel) setVol(vol int) {
	c.vol = max(0, min(vol, int(VolMax)))
	if c.cur != nil {
		c.cur.setVol(float64(c.vol) / float64(VolMax))
	}
}

// channelPan maps the 8xx parameter to a pan position: 00 left, 80 centre, FF right.
func channelPan(x uint8) float64 {
	if x < 0x80 {
		return (float64(x) - 128) / 128
	}
	return (float64(x) - 128) / 127
}

// cutoffForL maps the Lxx parameter onto an instrument's useful cutoff range.
func cutoffForL(typ instType, x uint8) float64 {
	t := float64(x) / 255
	if typ == itBass {
		return 60 * math.Pow(4000.0/60, t)
	}
	return 200 * math.Pow(10000.0/200, t)
}

// ---- engine side (audio goroutine) ----

// rebind adapts the runtime to a new song snapshot.
func (e *Engine) rebind(s *Song) {
	e.bound = s
	e.instByID = make(map[int]*Instrument, len(s.Instruments))
	e.slotByID = make(map[int]int, len(s.Instruments))
	for i := range s.Instruments {
		e.instByID[s.Instruments[i].ID] = &s.Instruments[i]
		e.slotByID[s.Instruments[i].ID] = i
	}
	e.patByID = make(map[int]*TrackPattern, len(s.Patterns))
	for _, p := range s.Patterns {
		e.patByID[p.ID] = p
	}
	if len(e.buses) < len(s.Instruments) {
		e.buses = make([][chunkFrames][2]float32, len(s.Instruments))
	}
	for len(e.chans) < len(s.Channels) {
		e.chans = append(e.chans, newChannel(0))
	}
	for i := len(s.Channels); i < len(e.chans); i++ {
		e.chans[i].releaseAll()
	}
	e.chans = e.chans[:len(s.Channels)]
	for i, ch := range e.chans {
		if def := s.Channels[i].Pan; def != ch.defPan {
			ch.defPan = def
			ch.panTarget = def
			if !e.running {
				ch.pan = def
				ch.updatePanGains()
			}
		}
		kept := ch.voices[:0]
		for _, v := range ch.voices {
			in := e.instByID[v.id]
			if in == nil || instTypeOf(in.Type) != v.typ || (v.typ == itChords && in.Type != v.tone) {
				v.release()
				if ch.cur == v {
					ch.cur = nil
				}
				continue
			}
			v.slot = e.slotByID[v.id]
			v.setParams(in)
			kept = append(kept, v)
		}
		ch.voices = kept
	}
	if s.BPM != e.boundBPM {
		e.bpm, e.boundBPM = s.BPM, s.BPM
	}
	if e.ordIdx >= len(s.Order) {
		e.ordIdx, e.row = 0, 0
	}
}

// startPlayback resets the song position and channel state.
func (e *Engine) startPlayback() {
	e.clock.reset()
	e.ordIdx, e.row = 0, 0
	e.speed = DefaultSpeed
	e.bpm, e.boundBPM = e.snapSong.BPM, e.snapSong.BPM
	e.started = false
	e.wraps = 0
	e.beatRow = 0
	for _, ch := range e.chans {
		ch.resetState()
	}
}

func (e *Engine) stopPlayback() {
	for _, ch := range e.chans {
		ch.releaseAll()
	}
}

// fireRow plays the cells of the current row and moves the position on.
func (e *Engine) fireRow() {
	s := e.snapSong
	pat := e.patByID[s.Order[e.ordIdx]]
	if e.row >= pat.Rows {
		e.row = 0
	}
	row := e.row
	rpb := s.RowsPerBeat
	if e.ordIdx == 0 && row == 0 {
		if e.started {
			e.wraps++
			e.wrapSample = e.sampleCount
		}
	}
	e.started = true
	e.posOrd.Store(int32(e.ordIdx))
	e.posPat.Store(int32(pat.ID))
	e.posRow.Store(int32(row))
	e.step.Store(int32(row % (rpb * s.BeatsPerBar)))
	e.bar.Store(int32(row / (rpb * s.BeatsPerBar)))
	// The beat phase is continuous across patterns of any length (rows are
	// counted globally since Play, as FastTracker does), not reset per pattern.
	bar := rpb * s.BeatsPerBar
	if m := e.snapSess.Metronome; m.On && e.beatRow%rpb == 0 {
		e.click.trigger(e.beatRow%bar == 0, m.Level)
	}
	e.beatRow++

	e.jumpOrd, e.breakRow = -1, -1
	cells := pat.Cells[row]
	for i, ch := range e.chans {
		e.playCell(ch, cells[i])
	}

	swing := s.Swing
	if rpb%2 == 1 {
		swing = 0 // a triplet grid is itself the shuffle
	}
	dur := rowDuration(e.bpm, rpb, row, pat.Rows, swing, s.SwingGrid)
	e.clock.startRow(dur, e.speed)

	nextOrd, nextRow := e.ordIdx, row+1
	switch {
	case e.jumpOrd >= 0 || e.breakRow >= 0:
		nextOrd = e.ordIdx + 1
		if e.jumpOrd >= 0 {
			nextOrd = e.jumpOrd
		}
		nextRow = max(e.breakRow, 0)
	case nextRow >= pat.Rows:
		nextOrd, nextRow = e.ordIdx+1, 0
	}
	nextOrd = ((nextOrd % len(s.Order)) + len(s.Order)) % len(s.Order)
	if np := e.patByID[s.Order[nextOrd]]; nextRow >= np.Rows {
		nextRow = 0
	}
	e.ordIdx, e.row = nextOrd, nextRow
}

func (e *Engine) playCell(ch *channel, c Cell) {
	s := e.snapSong
	ch.fx, ch.fxp = c.Fx, c.FxParam
	ch.arpPrev, ch.arpOn = ch.arpOn, c.Fx == '0' && c.FxParam != 0
	if c.Instr != 0 {
		if in := e.instByID[int(c.Instr)]; in != nil {
			ch.instID = in.ID
			for _, v := range ch.voices {
				if v.id == in.ID {
					v.setParams(in) // also clears any Lxx override
				}
			}
		}
	}
	vol := -1
	if c.Vol >= 0 {
		vol = int(c.Vol)
	}
	if c.Fx == 'C' {
		vol = int(c.FxParam)
	}
	if c.Fx == '3' && c.FxParam != 0 {
		ch.porta = int(c.FxParam)
	}
	melodic := ch.cur != nil && (ch.cur.typ == itBass || ch.cur.typ == itChords)
	switch {
	case c.Note == NoteOff:
		ch.releaseAll()
		ch.hasNote = false
	case c.Fx == '3' && ch.hasNote && melodic && c.Note >= NoteMin && !c.HasChord():
		ch.target = float64(c.Note)
		if vol >= 0 {
			ch.setVol(vol)
		}
	case c.Triggers():
		if vol < 0 {
			vol = int(VolMax)
		}
		e.trigger(ch, c, vol)
	case vol >= 0:
		ch.setVol(vol)
	}
	if ch.hasNote && (ch.arpOn || ch.arpPrev) {
		e.applyPitch(ch, 0, true)
	}
	switch c.Fx {
	case 'F':
		switch p := int(c.FxParam); {
		case p >= 0x20:
			e.bpm = clamp(float64(p), TempoMin, TempoMax)
		case p > 0:
			e.speed = p
		}
	case 'B':
		e.jumpOrd = int(c.FxParam)
	case 'D':
		e.breakRow = int(c.FxParam)
	case '8':
		ch.panTarget = channelPan(c.FxParam)
	case 'L':
		if v := ch.cur; v != nil {
			switch v.typ {
			case itBass:
				v.bass.SetCutoff(cutoffForL(v.typ, c.FxParam))
			case itChords:
				v.chord.setCutoff(cutoffForL(v.typ, c.FxParam))
			}
		}
	}
	_ = s
}

func (e *Engine) trigger(ch *channel, c Cell, vol int) {
	s := e.snapSong
	in := e.instByID[ch.instID]
	if in == nil {
		return
	}
	v := ch.voiceFor(in, e.slotByID[in.ID])
	melodic := v.typ == itBass || v.typ == itChords
	if v.typ == itDrumVoice && c.Note < NoteMin {
		return // drum voices need a note
	}
	if melodic && !c.HasChord() && c.Note < NoteMin {
		return
	}
	if v.typ == itBass && c.HasChord() {
		return
	}
	ch.cur = v
	ch.vol = vol
	vel := float64(vol) / float64(VolMax)
	switch v.typ {
	case itKick:
		v.kick.trigger(vel)
	case itSnare:
		v.snare.trigger(vel)
	case itHat:
		v.hat.trigger(vel)
		e.chokeGroup(int(math.Round(in.Params[chokeParam])))
	case itBass:
		v.bass.SetVelocity(vel)
		// An explicit 3xx on the cell overrides the instrument glide.
		v.bass.NoteOn(int(c.Note)+s.Transpose, vel, c.Fx != '3')
		ch.hasNote, ch.pitch, ch.ref, ch.target = true, float64(c.Note), float64(c.Note), float64(c.Note)
	case itDrumVoice:
		v.drum.trigger(vel, float64(c.Note-DrumVoiceRefNote))
	case itChords:
		var voicing theory.Voicing
		if c.HasChord() {
			var prev *theory.Voicing
			if ch.hasLast {
				prev = &ch.last
			}
			voicing = v.chord.voicing(c.Chord, prev)
			ch.last, ch.hasLast = voicing, true
			cc := c.Chord
			e.lastChord.Store(&cc)
			ch.pitch, ch.ref = 60, 60
		} else {
			voicing.Notes[0], voicing.Count = int(c.Note), 1
			ch.pitch, ch.ref = float64(c.Note), float64(c.Note)
		}
		ch.target = ch.pitch
		v.chord.releaseAll()
		v.chord.volMul = math.Max(vel, 1e-9)
		strum := 0
		if c.Fx == 'S' {
			strum = int(c.FxParam)
		}
		v.chord.trigger(&voicing, s.Transpose, strum, vel)
		ch.hasNote = true
	}
}

// applyPitch moves the live pitch of a channel's current voice to ch.pitch+off.
func (e *Engine) applyPitch(ch *channel, off float64, direct bool) {
	v := ch.cur
	if v == nil {
		return
	}
	switch v.typ {
	case itBass:
		v.bass.SetPitch(ch.pitch+off+float64(e.snapSong.Transpose), direct)
	case itChords:
		v.chord.setPitchOffset(ch.pitch + off - ch.ref)
	}
}

// runTick applies the continuous effects of tick t (1..speed-1) of the row.
func (e *Engine) runTick(t int) {
	for _, ch := range e.chans {
		x, y := float64(ch.fxp>>4), float64(ch.fxp&15)
		switch ch.fx {
		case '0':
			if ch.fxp != 0 && ch.hasNote {
				e.applyPitch(ch, [3]float64{0, x, y}[t%3], true)
			}
		case '1', '2':
			if ch.hasNote {
				d := float64(ch.fxp) / 32
				if ch.fx == '2' {
					d = -d
				}
				ch.pitch = clamp(ch.pitch+d, 0, 135)
				e.applyPitch(ch, 0, false)
			}
		case '3':
			if ch.hasNote && ch.pitch != ch.target {
				d := float64(ch.porta) / 32
				switch {
				case ch.pitch < ch.target:
					ch.pitch = math.Min(ch.pitch+d, ch.target)
				default:
					ch.pitch = math.Max(ch.pitch-d, ch.target)
				}
				e.applyPitch(ch, 0, false)
			}
		case 'A':
			if ch.fxp>>4 != 0 {
				ch.setVol(ch.vol + int(ch.fxp>>4))
			} else {
				ch.setVol(ch.vol - int(ch.fxp&15))
			}
		case 'P':
			if ch.fxp>>4 != 0 {
				ch.panTarget = clamp(ch.panTarget+float64(ch.fxp>>4)/32, -1, 1)
			} else {
				ch.panTarget = clamp(ch.panTarget-float64(ch.fxp&15)/32, -1, 1)
			}
		}
	}
}
