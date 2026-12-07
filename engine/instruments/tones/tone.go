package tones

import (
	"fmt"
	"slices"
	"sort"
	"sync"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
	"github.com/ruskilli/filogen/theory"
)

// Tone generators.
//
// A tonal instrument (Instrument.Type "pad", "keys", "epiano", ...) is a
// chord layer (engine/chords.go) driving a ToneGen. The layer owns everything that
// is the same for all tonal instruments: voicing and voice leading, strum
// (Sxx, strumdir), voice allocation and stealing, NoteOff, Lxx cutoff, pitch
// slides, volume, pan spread and the output low-pass. The ToneGen only
// supplies the sound of ONE note: a monophonic ToneVoice.
//
// # Writing a new tone generator
//
//  1. Embed base (base.go) in a gen struct and call
//     g.init("mytype", specs...) with your ParamSpecs. The names
//     "cutoff", "level", "strumdir" and "voices" belong to the layer; do not
//     use them. Params are atomic: Set may be called from any goroutine, read
//     them in voices with g.v(index) at the top of Process.
//  2. Write the voice (a struct holding a *gen pointer and its own state).
//     NewVoice may allocate; Process, NoteOn, NoteOff, SetPitch and Reset
//     must not. A voice that needs a big buffer allocates it in NewVoice.
//  3. Register in init(): RegisterTone("mytype", func(sr float64) ToneGen {...}).
//  4. Return a VoicingStyle from Voicing(): KeyboardVoicing(n) or your own
//     theory.Voicer (guitar/ukulele fretboard voicings, mallets).
//
// Optional interfaces a gen may implement: ToneBus (shared post-processing of
// the summed voices: tremolo, rotary, auto-pan) and ToneLayerDefaulter
// (defaults of the layer's cutoff and level).
//
// Conventions for ToneVoice:
//   - Process ADDS into buf (never overwrites) and is called with buffers of
//     any length, usually 1 frame (the engine is sample-clocked). Keep
//     per-call overhead small: read params once per call, cache derived
//     coefficients and recompute them only when a param changed.
//   - Output is stereo; a mono voice writes the same value to both channels.
//     The layer places each chord note in the stereo field on top of that.
//   - Calibrate the voice so that velocity 1 peaks around 0.25-0.3. The layer
//     sums the voices and applies "level" (default 0.5).
//   - velocity (0..1) is dynamics: vary brightness first and level mildly,
//     because the layer also scales by the live volume column.
//   - The layer calls Reset() and then NoteOn(...) whenever it (re)uses a
//     voice, so NoteOn may assume a clean voice. Active() must be true right
//     after NoteOn and false once the voice has decayed to silence after
//     NoteOff (or, for a sound that dies on its own, after it has died).
//   - Be deterministic: seed any noise from a counter in the gen, not time.
//   - Bound the output and keep it finite for every param value in range.

// ToneVoice is one monophonic note of a tone generator.
type ToneVoice interface {
	// NoteOn starts the note at the (fractional) MIDI pitch with velocity 0..1.
	NoteOn(midi float64, velocity float64)
	// NoteOff releases the note.
	NoteOff()
	// SetPitch moves a sounding note to a new MIDI pitch (slides, portamento,
	// arpeggio). Voices that cannot bend may simply retune.
	SetPitch(midi float64)
	// Process adds the voice's next len(buf) frames to buf.
	Process(buf [][2]float32)
	// Active reports whether the voice still produces sound.
	Active() bool
	// Reset silences the voice and clears all its state.
	Reset()
}

// ToneGen is the shared part of a tonal instrument: parameters, the voice
// factory and the voicing style. One ToneGen instance serves exactly one chord
// layer (one channel's instrument); NewVoice is called when the layer is built.
type ToneGen interface {
	NewVoice() ToneVoice
	Params() []param.ParamSpec
	Set(name string, v float64)
	Get(name string) float64
	Voicing() VoicingStyle
}

// ToneBus is implemented by gens that process the summed output of all their
// voices, e.g. tremolo, auto-pan or a rotary speaker. ProcessBus is called for
// every output frame while the song runs (buffers of any length), after the
// layer's low-pass and before its level.
type ToneBus interface {
	ProcessBus(buf [][2]float32)
}

// LayerDefaults are the defaults of the chord layer's own parameters.
type LayerDefaults struct {
	Cutoff float64 // output low-pass in Hz
	Level  float64 // 0..1
}

// ToneLayerDefaulter lets a gen choose the layer defaults of its type.
type ToneLayerDefaulter interface {
	LayerDefaults() LayerDefaults
}

// VoicingStyle says how a tone generator wants chords laid out.
//
// Voicer picks the notes (see theory.Voicer: keyboard, guitar, ukulele,
// mallets ...) and MaxVoices is the most notes of one chord the instrument can
// sound (4 for four-mallet vibraphone, 6 for a guitar). The chord layer
// further limits it with the instrument parameter "voices". When a chord has
// more tones than that, theory.KeyboardVoicer reduces it with
// theory.ReduceChord (drops the fifth first, then the root, then extensions).
type VoicingStyle struct {
	Voicer    theory.Voicer
	MaxVoices int
}

// KeyboardVoicing is the keyboard style: voice-led close voicings with at most
// maxVoices notes (1..theory.MaxChordTones+1).
func KeyboardVoicing(maxVoices int) VoicingStyle {
	return VoicingStyle{Voicer: theory.KeyboardVoicer{}, MaxVoices: max(1, min(maxVoices, theory.MaxChordTones+1))}
}

// builtinTypes are the instrument types of the engine itself (the engine's
// TypeKick, TypeSnare, TypeHat, TypeBass and TypeChords); a tone generator
// may not use one as its name. The engine tests keep this list in sync.
var builtinTypes = []string{"kick", "snare", "hat", "bass", "chords"}

// toneLayerParams are reserved for the chord layer.
var toneLayerParams = []string{"cutoff", "level", "strumdir", "voices"}

var (
	toneMu  sync.RWMutex
	toneReg = map[string]func(sampleRate float64) ToneGen{}
)

// RegisterTone makes a tone generator available as an instrument type. It
// panics on an empty or duplicate name, a name of a built-in type, a nil
// constructor, or a gen that uses a reserved layer parameter name.
func RegisterTone(typ string, ctor func(sampleRate float64) ToneGen) {
	if typ == "" || ctor == nil {
		panic("engine: RegisterTone needs a type name and constructor")
	}
	if slices.Contains(builtinTypes, typ) {
		panic("engine: tone type clashes with a built-in type: " + typ)
	}
	for _, sp := range ctor(dsp.SampleRate).Params() {
		if slices.Contains(toneLayerParams, sp.Name) {
			panic("engine: tone " + typ + " uses reserved parameter " + sp.Name)
		}
	}
	toneMu.Lock()
	defer toneMu.Unlock()
	if _, dup := toneReg[typ]; dup {
		panic("engine: tone type registered twice: " + typ)
	}
	toneReg[typ] = ctor
}

// NewToneGen builds a tone generator with default parameters at SampleRate.
func NewToneGen(typ string) (ToneGen, error) {
	toneMu.RLock()
	ctor, ok := toneReg[typ]
	toneMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("engine: unknown tone type %q", typ)
	}
	return ctor(dsp.SampleRate), nil
}

// ToneTypes returns the registered tone type names, sorted.
func ToneTypes() []string {
	toneMu.RLock()
	defer toneMu.RUnlock()
	out := make([]string, 0, len(toneReg))
	for t := range toneReg {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// IsToneType reports whether typ is a registered tone generator.
func IsToneType(typ string) bool {
	toneMu.RLock()
	defer toneMu.RUnlock()
	_, ok := toneReg[typ]
	return ok
}

// adsrCache recomputes ADSR coefficients only when their inputs change, so a
// voice can read its params every sample for free.
type adsrCache struct {
	key [4]float64
	co  dsp.ADSRCoefs
	ok  bool
}

func (c *adsrCache) get(a, d, s, r float64) dsp.ADSRCoefs {
	k := [4]float64{a, d, s, r}
	if !c.ok || k != c.key {
		c.key, c.co, c.ok = k, dsp.NewADSRCoefs(a, d, s, r), true
	}
	return c.co
}

// toneSeed hands out deterministic per-voice noise seeds.
type toneSeed struct{ n uint64 }

func (s *toneSeed) next() uint64 {
	s.n++
	return s.n*0x9e3779b97f4a7c15 + 1
}
