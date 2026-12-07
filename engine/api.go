package engine

import (
	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/instruments/bass"
	// The core declares an unexported type named drums (the legacy kit), so
	// the drum-voice package is imported under another name.
	drumvoices "github.com/ruskilli/filogen/engine/instruments/drums"
	"github.com/ruskilli/filogen/engine/instruments/tones"
	"github.com/ruskilli/filogen/engine/param"
)

// This file keeps the public API of package engine stable: the building
// blocks live in subpackages (dsp, param, fx, instruments/...), and every
// exported name they used to have here is re-exported as an alias, so users
// of the engine need to import only this package.

// Building blocks (package dsp).
type (
	// ADSR is an attack/decay/sustain/release envelope generator.
	ADSR = dsp.ADSR
	// FFT is a reusable real-input FFT of a power-of-two size.
	FFT = dsp.FFT
	// Noise is a small deterministic noise generator.
	Noise = dsp.Noise
	// Oscillator is a band-limited oscillator.
	Oscillator = dsp.Oscillator
	// SVF is a TPT state-variable filter.
	SVF = dsp.SVF
	// Waveform selects an oscillator shape.
	Waveform = dsp.Waveform
)

// Oscillator shapes.
const (
	Sine     = dsp.Sine
	Saw      = dsp.Saw
	Square   = dsp.Square
	Triangle = dsp.Triangle
)

// NewFFT returns an FFT of size n (a power of two).
func NewFFT(n int) *FFT { return dsp.NewFFT(n) }

// NewNoise returns a noise generator with the given seed.
func NewNoise(seed uint64) Noise { return dsp.NewNoise(seed) }

// Waveforms lists every waveform in display order.
func Waveforms() []Waveform { return dsp.Waveforms() }

// ParseWaveform maps a waveform name to its value.
func ParseWaveform(name string) (Waveform, bool) { return dsp.ParseWaveform(name) }

// ParamSpec describes one parameter of an effect, tone or drum voice.
type ParamSpec = param.ParamSpec

// Effects and chains (package fx).
type (
	// Kind tells a texture from a processor.
	Kind = fx.Kind
	// Effect is one pluggable audio effect.
	Effect = fx.Effect
	// Seeder is implemented by effects that use random numbers.
	Seeder = fx.Seeder
	// EffectSpec is the serializable description of one chain slot.
	EffectSpec = fx.EffectSpec
	// ChainSpec is an ordered list of effects.
	ChainSpec = fx.ChainSpec
	// Chain is the runtime form of a ChainSpec.
	Chain = fx.Chain
	// ChainPreset is a named, reusable effect chain.
	ChainPreset = fx.ChainPreset
)

// Effect kinds.
const (
	Processor = fx.Processor
	Texture   = fx.Texture
)

// ChainFadeSeconds is the dry/wet crossfade time when a chain is switched
// on or off.
const ChainFadeSeconds = fx.ChainFadeSeconds

// RegisterEffect makes an effect type available to NewEffect and chains.
func RegisterEffect(typ string, ctor func(sampleRate float64) Effect) { fx.RegisterEffect(typ, ctor) }

// NewEffect builds a fresh effect with default parameters.
func NewEffect(typ string) (Effect, error) { return fx.NewEffect(typ) }

// EffectTypes returns the registered effect type names, sorted.
func EffectTypes() []string { return fx.EffectTypes() }

// BuildChain instantiates the effects of spec (see fx.BuildChain).
func BuildChain(spec ChainSpec, seed uint64) (*Chain, ChainSpec, error) {
	return fx.BuildChain(spec, seed)
}

// LofiClassicChain is the master chain that gave filogen its original sound.
func LofiClassicChain() ChainSpec { return fx.LofiClassicChain() }

// BuiltinChainPresets lists the presets that ship with filogen.
func BuiltinChainPresets() []ChainPreset { return fx.BuiltinChainPresets() }

// AvailableChainPresets lists the built-in presets whose effects are all registered.
func AvailableChainPresets() []ChainPreset { return fx.AvailableChainPresets() }

// SaveUserChainPreset writes a user chain preset into dir.
func SaveUserChainPreset(dir string, p ChainPreset) error { return fx.SaveUserChainPreset(dir, p) }

// LoadUserChainPresets reads the user chain presets in dir.
func LoadUserChainPresets(dir string) ([]ChainPreset, error) { return fx.LoadUserChainPresets(dir) }

// Drum voices (package instruments/drums).
type (
	// DrumVoice is one self-contained percussion synth voice.
	DrumVoice = drumvoices.DrumVoice
	// Choker is implemented by voices that a closed hat can cut.
	Choker = drumvoices.Choker
)

// RegisterDrumVoice makes a drum voice type available to NewDrumVoice.
func RegisterDrumVoice(typ string, ctor func(sampleRate float64) DrumVoice) {
	drumvoices.RegisterDrumVoice(typ, ctor)
}

// NewDrumVoice builds a fresh instance of a registered drum voice type.
func NewDrumVoice(typ string) (DrumVoice, error) { return drumvoices.NewDrumVoice(typ) }

// DrumVoiceTypes lists the registered drum voice types, sorted.
func DrumVoiceTypes() []string { return drumvoices.DrumVoiceTypes() }

// Tone generators (package instruments/tones).
type (
	// ToneVoice is one monophonic note of a tone generator.
	ToneVoice = tones.ToneVoice
	// ToneGen is the shared part of a tonal instrument.
	ToneGen = tones.ToneGen
	// ToneBus is implemented by gens that process the summed voices.
	ToneBus = tones.ToneBus
	// LayerDefaults are the defaults of the chord layer's own parameters.
	LayerDefaults = tones.LayerDefaults
	// ToneLayerDefaulter lets a gen choose the layer defaults of its type.
	ToneLayerDefaulter = tones.ToneLayerDefaulter
	// VoicingStyle says how a tone generator wants chords laid out.
	VoicingStyle = tones.VoicingStyle
)

// KeyboardVoicing is the keyboard style: voice-led close voicings.
func KeyboardVoicing(maxVoices int) VoicingStyle { return tones.KeyboardVoicing(maxVoices) }

// RegisterTone makes a tone generator available as an instrument type.
func RegisterTone(typ string, ctor func(sampleRate float64) ToneGen) { tones.RegisterTone(typ, ctor) }

// NewToneGen builds a tone generator with default parameters.
func NewToneGen(typ string) (ToneGen, error) { return tones.NewToneGen(typ) }

// ToneTypes returns the registered tone type names, sorted.
func ToneTypes() []string { return tones.ToneTypes() }

// IsToneType reports whether typ is a registered tone generator.
func IsToneType(typ string) bool { return tones.IsToneType(typ) }

// Bass synth (package instruments/bass).
type (
	// BassParams configures the bass synth.
	BassParams = bass.Params
	// GlideMode selects when the bass glides between notes.
	GlideMode = bass.GlideMode
)

// Glide modes.
const (
	GlideOff    = bass.GlideOff
	GlideLegato = bass.GlideLegato
	GlideAlways = bass.GlideAlways
)
