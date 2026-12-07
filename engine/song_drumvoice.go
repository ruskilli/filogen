package engine

import (
	"math"

	drumvoices "github.com/ruskilli/filogen/engine/instruments/drums"
)

// Drum-voice instruments
//
// An instrument whose Type is a registered drum voice (see DrumVoiceTypes:
// clap, crash, openhat, ride, rim, shaker, splash, tomhigh, tomlow, tommid)
// owns one DrumVoice per channel that plays it, like kick/snare/hat. A note
// cell triggers the voice: velocity is the volume column (Vol/VolMax, full
// when empty) and the pitch is the note relative to C-4 (MIDI 60 = 0
// semitones; drum voices ignore Song.Transpose). A new note retriggers a
// ringing voice. The instrument's Params map feeds DrumVoice.Set on every
// song change and whenever a cell selects the instrument.
//
// Choke groups: every drum-voice instrument and the closed hat have an extra
// "choke" parameter, 0 (none) or 1..4. When a closed hat (type "hat") with
// choke group g > 0 triggers, every ringing voice of a Choker drum voice whose
// instrument is in group g (on any channel) is faded out within a few
// milliseconds. By default hat and openhat are both in group 1, so a closed
// hat cuts the open hat. Set the open hat's choke to 0 to let it ring, or
// put hat and openhat in another matching group. Only the closed hat chokes.

const (
	// DrumVoiceRefNote is the MIDI note played at 0 semitones (C-4).
	DrumVoiceRefNote = 60
	// MaxChokeGroup is the highest choke group.
	MaxChokeGroup = 4

	chokeParam = "choke"
	// dvChunk is how many frames a drum voice renders at a time.
	dvChunk = 16
)

// isDrumVoiceType reports whether typ is a registered drum voice type.
func isDrumVoiceType(typ string) bool {
	return drumvoices.IsDrumVoiceType(typ)
}

// defaultChokeGroup is the choke group of a type when the song says nothing.
func defaultChokeGroup(typ string) float64 {
	if typ == TypeHat || typ == "openhat" {
		return 1
	}
	return 0
}

func chokeSpec(typ string) InstParamSpec {
	return InstParamSpec{chokeParam, 0, MaxChokeGroup, defaultChokeGroup(typ)}
}

// drumVoiceParamSpecs lists the voice's own parameters followed by "choke".
func drumVoiceParamSpecs(typ string) []InstParamSpec {
	v, err := NewDrumVoice(typ)
	if err != nil {
		return nil
	}
	var out []InstParamSpec
	for _, p := range v.Params() {
		out = append(out, InstParamSpec{p.Name, p.Min, p.Max, p.Default})
	}
	return append(out, chokeSpec(typ))
}

// drumPlayer wraps a DrumVoice for sample-by-sample playback: it renders
// dvChunk frames at a time. Trigger and Choke take effect at the next chunk
// (under 0.4 ms later).
type drumPlayer struct {
	v      DrumVoice
	buf    [dvChunk][2]float32
	pos    int
	group  int // choke group, 0 = none
	choker Choker
}

func newDrumPlayer(typ string) *drumPlayer {
	v, err := NewDrumVoice(typ)
	if err != nil {
		return nil
	}
	d := &drumPlayer{v: v, pos: dvChunk}
	d.choker, _ = v.(Choker)
	return d
}

func (d *drumPlayer) setParams(p map[string]float64) {
	for name, val := range p {
		if name == chokeParam {
			d.group = int(math.Round(clamp(val, 0, MaxChokeGroup)))
			continue
		}
		d.v.Set(name, val)
	}
}

func (d *drumPlayer) next() (l, r float64) {
	if d.pos >= dvChunk {
		if !d.v.Active() {
			return 0, 0
		}
		d.buf = [dvChunk][2]float32{}
		d.v.Process(d.buf[:])
		d.pos = 0
	}
	f := d.buf[d.pos]
	d.pos++
	return float64(f[0]), float64(f[1])
}

func (d *drumPlayer) trigger(vel, semis float64) {
	d.v.Trigger(vel, semis)
	d.pos = dvChunk // render fresh from the new hit
}

func (d *drumPlayer) choke() {
	if d.choker != nil {
		d.choker.Choke()
	}
}

// chokeGroup silences the ringing voices of every instrument in group g.
func (e *Engine) chokeGroup(g int) {
	if g <= 0 {
		return
	}
	for _, ch := range e.chans {
		for _, v := range ch.voices {
			if v.typ == itDrumVoice && v.drum.group == g {
				v.drum.choke()
			}
		}
	}
}
