// Package fx defines the effect model of the engine: the Effect interface,
// the type registry (RegisterEffect, NewEffect, EffectTypes), chains
// (ChainSpec, Chain, BuildChain) and chain presets, including the user preset
// files. The effects themselves live in the subpackages processors (signal
// transformers) and textures (generated background sound); importing the
// engine package links them all.
package fx

import (
	"fmt"
	"sort"
	"sync"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
)

// Kind tells a texture (generates sound that is added to the signal) from a
// processor (transforms the signal).
type Kind int

const (
	// Processor effects transform the signal that runs through them.
	Processor Kind = iota
	// Texture effects generate sound (crackle, rain, wind) and add it to the
	// signal; their mix parameter is the texture level.
	Texture
)

func (k Kind) String() string {
	if k == Texture {
		return "texture"
	}
	return "processor"
}

// ParamSpec describes one effect parameter (see package param).
type ParamSpec = param.ParamSpec

// Effect is one pluggable audio effect. Set and Get may be called from any
// goroutine while Process runs on the audio goroutine: parameter values are
// stored atomically and Process picks them up at the start of each block.
// Process works in place and must not allocate. Every effect has a "mix"
// parameter: dry/wet for processors, texture level for textures.
type Effect interface {
	Type() string
	Kind() Kind
	Params() []ParamSpec
	Set(name string, v float64)
	Get(name string) float64
	Process(buf [][2]float32)
	Reset()
}

// Seeder is implemented by effects that use random numbers; a chain gives
// each one a distinct seed so renders are reproducible.
type Seeder interface {
	SetSeed(seed uint64)
}

// MixSpec is the common mix parameter appended to every effect.
func MixSpec(def float64) ParamSpec {
	return ParamSpec{Name: "mix", Label: "Mix", Min: 0, Max: 1, Default: def}
}

// Base implements the parameter plumbing of Effect. Embed it, call Init in
// the constructor and read parameters in Process with V(index).
type Base struct {
	param.Base
	kind Kind
}

// Init sets the effect's type name, kind and parameter specs.
func (b *Base) Init(typ string, kind Kind, specs ...ParamSpec) {
	b.Base.Init(typ, specs...)
	b.kind = kind
}

// Kind tells a texture from a processor.
func (b *Base) Kind() Kind { return b.kind }

// MixInto crossfades the dry sample into the wet one (identity at mix 0).
func MixInto(dry, wet, mix float64) float32 {
	return float32(dry + (wet-dry)*mix)
}

var (
	regMu    sync.RWMutex
	registry = map[string]func(sampleRate float64) Effect{}
)

// RegisterEffect makes an effect type available to NewEffect and chains. It
// panics on an empty or duplicate type name or a nil constructor.
func RegisterEffect(typ string, ctor func(sampleRate float64) Effect) {
	regMu.Lock()
	defer regMu.Unlock()
	if typ == "" || ctor == nil {
		panic("engine: RegisterEffect needs a type name and constructor")
	}
	if _, dup := registry[typ]; dup {
		panic("engine: effect type registered twice: " + typ)
	}
	registry[typ] = ctor
}

// NewEffect builds a fresh effect with default parameters at SampleRate.
func NewEffect(typ string) (Effect, error) {
	regMu.RLock()
	ctor, ok := registry[typ]
	regMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("engine: unknown effect type %q", typ)
	}
	return ctor(dsp.SampleRate), nil
}

// EffectTypes returns the registered effect type names, sorted.
func EffectTypes() []string {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]string, 0, len(registry))
	for t := range registry {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}
