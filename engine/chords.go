package engine

import (
	"math"

	"github.com/ruskilli/filogen/theory"
)

// ChordMode selects the sound of the legacy Params.Chords view: it maps to
// the tone types "pad" and "keys".
type ChordMode int

// Chord instrument modes.
const (
	ChordPad ChordMode = iota
	ChordKeys
)

// String returns the mode name.
func (m ChordMode) String() string {
	if m == ChordKeys {
		return "Keys"
	}
	return "Pad"
}

// toneType returns the tone type of the mode.
func (m ChordMode) toneType() string {
	if m == ChordKeys {
		return "keys"
	}
	return "pad"
}

// ChordParams is the legacy parameter view of the first tonal instrument.
type ChordParams struct {
	Mode    ChordMode
	Cutoff  float64 // low-pass cutoff in Hz
	Attack  float64 // seconds
	Release float64 // seconds
	Level   float64 // 0..1
}

// ChordDefaults returns sensible starting parameters for a mode.
func ChordDefaults(m ChordMode) ChordParams {
	if m == ChordPad {
		return ChordParams{Mode: ChordPad, Cutoff: 1600, Attack: 0.3, Release: 0.9, Level: 0.5}
	}
	return ChordParams{Mode: ChordKeys, Cutoff: 3500, Attack: 0.005, Release: 0.4, Level: 0.5}
}

// maxToneVoices is the voice pool of one chord layer.
const maxToneVoices = 16

// Strum directions of the "strumdir" parameter: below strumLow is a down-strum
// (lowest note first), above strumHigh an up-strum (highest first), in between
// the direction alternates on every chord.
const (
	strumLow  = 1.0 / 3
	strumHigh = 2.0 / 3
)

// toneSlot is one preallocated voice of the layer.
type toneSlot struct {
	v          ToneVoice
	active     bool // allocated: waiting to start or sounding
	started    bool
	base       float64 // MIDI pitch without live pitch offset
	vel        float64
	panL, panR float64
	age        uint64
	delay      int // samples before the voice starts (strum)
}

// chordLayer is the polyphonic instrument shared by all tone generators:
// chords and single notes are mapped onto the generator's voices.
type chordLayer struct {
	gen      ToneGen
	bus      ToneBus
	style    VoicingStyle
	slots    [maxToneVoices]toneSlot
	lpL, lpR SVF

	cutoff   float64
	level    float64
	strumDir float64
	maxNotes int

	counter  uint64
	flip     bool    // next alternating strum is an up-strum
	pitchOff float64 // live pitch offset in semitones from effects
	volMul   float64 // live volume from the tracker volume column; 0 means 1

	scratch [1][2]float32
	one     [1][2]float32
}

func newChordLayer(gen ToneGen) *chordLayer {
	c := &chordLayer{gen: gen, style: gen.Voicing()}
	c.bus, _ = gen.(ToneBus)
	for i := range c.slots {
		c.slots[i].v = gen.NewVoice()
	}
	c.maxNotes = c.style.MaxVoices
	d := layerDefaultsOf(gen)
	c.cutoff, c.level = d.Cutoff, d.Level
	c.lpL.Set(c.cutoff, 0.1)
	c.lpR.Set(c.cutoff, 0.1)
	return c
}

func layerDefaultsOf(g ToneGen) LayerDefaults {
	if d, ok := g.(ToneLayerDefaulter); ok {
		return d.LayerDefaults()
	}
	return LayerDefaults{Cutoff: 12000, Level: 0.5}
}

// setParams applies an instrument's parameter map: gen params go to the gen,
// the rest configures the layer. Missing names keep their value.
func (c *chordLayer) setParams(m map[string]float64) {
	for _, sp := range c.gen.Params() {
		if v, ok := m[sp.Name]; ok {
			c.gen.Set(sp.Name, v)
		}
	}
	if v, ok := m["cutoff"]; ok {
		c.cutoff = v
		c.lpL.Set(v, 0.1)
		c.lpR.Set(v, 0.1)
	}
	if v, ok := m["level"]; ok {
		c.level = v
	}
	if v, ok := m["strumdir"]; ok {
		c.strumDir = v
	}
	if v, ok := m["voices"]; ok {
		c.maxNotes = max(1, min(int(math.Round(v)), c.style.MaxVoices))
	}
}

// voicing voices chord ch for this instrument.
func (c *chordLayer) voicing(ch theory.Chord, prev *theory.Voicing) theory.Voicing {
	return c.style.Voicer.Voice(ch, prev, c.maxNotes)
}

// releaseAll releases every sounding voice and cancels strum notes that have
// not started yet.
func (c *chordLayer) releaseAll() {
	for i := range c.slots {
		s := &c.slots[i]
		if !s.active {
			continue
		}
		if s.started {
			s.v.NoteOff()
		} else {
			s.active = false
		}
	}
}

// trigger starts every note of v, transposed by semitones, at velocity vel.
// strumMs delays each successive note by that many milliseconds, in the order
// given by the strumdir parameter.
func (c *chordLayer) trigger(v *theory.Voicing, transpose, strumMs int, vel float64) {
	n := v.Count
	up := c.strumDir > strumHigh
	if c.strumDir >= strumLow && c.strumDir <= strumHigh {
		up = c.flip
		if n > 1 {
			c.flip = !c.flip
		}
	}
	for i := 0; i < n; i++ {
		pos := 0.0
		if n > 1 {
			pos = -0.5 + float64(i)/float64(n-1)
		}
		angle := (pos + 1) * math.Pi / 4
		order := i
		if up {
			order = n - 1 - i
		}
		s := c.alloc()
		s.v.Reset()
		s.active, s.started = true, false
		s.base = float64(v.Notes[i] + transpose)
		s.vel = vel
		s.panL, s.panR = math.Cos(angle), math.Sin(angle)
		s.age = c.counter
		s.delay = order * strumMs * SampleRate / 1000
		c.counter++
	}
	c.pitchOff = 0
}

// alloc returns a free slot or steals the oldest one.
func (c *chordLayer) alloc() *toneSlot {
	oldest := &c.slots[0]
	for i := range c.slots {
		s := &c.slots[i]
		if !s.active {
			return s
		}
		if s.age < oldest.age {
			oldest = s
		}
	}
	return oldest
}

// setPitchOffset moves every started voice to its base pitch plus off semitones.
func (c *chordLayer) setPitchOffset(off float64) {
	c.pitchOff = off
	for i := range c.slots {
		s := &c.slots[i]
		if s.active && s.started {
			s.v.SetPitch(s.base + off)
		}
	}
}

func (c *chordLayer) next() (float64, float64) {
	var l, r float64
	for i := range c.slots {
		s := &c.slots[i]
		if !s.active {
			continue
		}
		if s.delay > 0 {
			s.delay--
			continue
		}
		if !s.started {
			s.v.NoteOn(s.base+c.pitchOff, s.vel)
			s.started = true
		}
		c.scratch[0] = [2]float32{}
		s.v.Process(c.scratch[:])
		x, y := float64(c.scratch[0][0]), float64(c.scratch[0][1])
		l += x * s.panL
		r += y * s.panR
		if !s.v.Active() {
			s.active = false
		}
	}
	l, _, _ = c.lpL.Process(l)
	r, _, _ = c.lpR.Process(r)
	if c.bus != nil {
		c.one[0] = [2]float32{float32(l), float32(r)}
		c.bus.ProcessBus(c.one[:])
		l, r = float64(c.one[0][0]), float64(c.one[0][1])
	}
	g := c.level
	if c.volMul != 0 {
		g *= c.volMul
	}
	return l * g, r * g
}

// setCutoff overrides the low-pass cutoff until the next setParams.
func (c *chordLayer) setCutoff(hz float64) {
	c.cutoff = hz
	c.lpL.Set(hz, 0.1)
	c.lpR.Set(hz, 0.1)
}
