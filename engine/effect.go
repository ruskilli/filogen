package engine

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"sync/atomic"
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

// ParamSpec describes one effect parameter, enough to build a UI slider.
type ParamSpec struct {
	Name     string  // key used by Set, Get and serialized chains
	Label    string  // human readable name
	Min, Max float64 // valid range; Set clamps to it
	Default  float64
	Unit     string // e.g. "Hz", "" for plain amounts
	Log      bool   // true when a logarithmic slider suits the range
	// Choices, when set, makes the parameter an enum: the value is the index
	// into Choices, Min is 0 and Max is len(Choices)-1. Effects round the
	// value to the nearest index when they read it.
	Choices []string
}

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

// mixSpec is the common mix parameter appended to every effect.
func mixSpec(def float64) ParamSpec {
	return ParamSpec{Name: "mix", Label: "Mix", Min: 0, Max: 1, Default: def}
}

// base implements the parameter plumbing of Effect. Embed it, call init in
// the constructor and read parameters in Process with v(index).
type base struct {
	typ   string
	kind  Kind
	specs []ParamSpec
	idx   map[string]int
	vals  []atomic.Uint64
}

func (b *base) init(typ string, kind Kind, specs ...ParamSpec) {
	b.typ, b.kind, b.specs = typ, kind, specs
	b.idx = make(map[string]int, len(specs))
	b.vals = make([]atomic.Uint64, len(specs))
	for i, s := range specs {
		b.idx[s.Name] = i
		b.vals[i].Store(math.Float64bits(s.Default))
	}
}

func (b *base) Type() string        { return b.typ }
func (b *base) Kind() Kind          { return b.kind }
func (b *base) Params() []ParamSpec { return b.specs }

// v returns the current value of parameter i.
func (b *base) v(i int) float64 { return math.Float64frombits(b.vals[i].Load()) }

// Set stores v clamped to the parameter's range; unknown names and NaN are ignored.
func (b *base) Set(name string, v float64) {
	i, ok := b.idx[name]
	if !ok || v != v {
		return
	}
	s := b.specs[i]
	b.vals[i].Store(math.Float64bits(clamp(v, s.Min, s.Max)))
}

// Get returns the value of a parameter, or 0 for an unknown name.
func (b *base) Get(name string) float64 {
	i, ok := b.idx[name]
	if !ok {
		return 0
	}
	return b.v(i)
}

// mixInto crossfades the dry sample into the wet one (identity at mix 0).
func mixInto(dry, wet, mix float64) float32 {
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
	return ctor(SampleRate), nil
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
