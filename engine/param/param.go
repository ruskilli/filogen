// Package param holds the parameter model shared by effects, tone generators
// and drum voices: ParamSpec describes one parameter, and Base stores the
// values atomically so a UI goroutine can set them while the audio goroutine
// reads them.
package param

import (
	"math"
	"sync/atomic"

	"github.com/ruskilli/filogen/engine/dsp"
)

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

// Base implements the parameter plumbing shared by effects and tone
// generators. Embed it, call Init in the constructor and read parameters in
// the audio code with V(index).
type Base struct {
	typ   string
	specs []ParamSpec
	idx   map[string]int
	vals  []atomic.Uint64
}

// Init sets the type name and the parameter specs, and stores every default.
func (b *Base) Init(typ string, specs ...ParamSpec) {
	b.typ, b.specs = typ, specs
	b.idx = make(map[string]int, len(specs))
	b.vals = make([]atomic.Uint64, len(specs))
	for i, s := range specs {
		b.idx[s.Name] = i
		b.vals[i].Store(math.Float64bits(s.Default))
	}
}

// Type returns the type name given to Init.
func (b *Base) Type() string { return b.typ }

// Params returns the parameter specs.
func (b *Base) Params() []ParamSpec { return b.specs }

// Index returns the position of the named parameter in Params.
func (b *Base) Index(name string) (int, bool) {
	i, ok := b.idx[name]
	return i, ok
}

// V returns the current value of parameter i.
func (b *Base) V(i int) float64 { return math.Float64frombits(b.vals[i].Load()) }

// Set stores v clamped to the parameter's range; unknown names and NaN are ignored.
func (b *Base) Set(name string, v float64) {
	i, ok := b.idx[name]
	if !ok || v != v {
		return
	}
	s := b.specs[i]
	b.vals[i].Store(math.Float64bits(dsp.Clamp(v, s.Min, s.Max)))
}

// Get returns the value of a parameter, or 0 for an unknown name.
func (b *Base) Get(name string) float64 {
	i, ok := b.idx[name]
	if !ok {
		return 0
	}
	return b.V(i)
}
