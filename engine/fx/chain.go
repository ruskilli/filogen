package fx

import (
	"fmt"
	"sync/atomic"

	"github.com/ruskilli/filogen/engine/dsp"
)

// EffectSpec is the serializable description of one chain slot, e.g.
// {"type":"rain","params":{"density":0.4,"mix":0.3}}. Missing params take the
// effect's defaults.
type EffectSpec struct {
	Type   string             `json:"type"`
	Params map[string]float64 `json:"params,omitempty"`
	Bypass bool               `json:"bypass,omitempty"`
}

// ChainSpec is an ordered list of effects; it is the form that is edited,
// stored and serialized. A runtime Chain is built from it.
type ChainSpec []EffectSpec

// Clone returns a deep copy.
func (s ChainSpec) Clone() ChainSpec {
	if s == nil {
		return nil
	}
	out := make(ChainSpec, len(s))
	for i, e := range s {
		out[i] = EffectSpec{Type: e.Type, Bypass: e.Bypass}
		if e.Params != nil {
			out[i].Params = make(map[string]float64, len(e.Params))
			for k, v := range e.Params {
				out[i].Params[k] = v
			}
		}
	}
	return out
}

// SameStructure reports whether both specs hold the same effect types in the same order.
func (s ChainSpec) SameStructure(o ChainSpec) bool {
	if len(s) != len(o) {
		return false
	}
	for i := range s {
		if s[i].Type != o[i].Type {
			return false
		}
	}
	return true
}

type chainSlot struct {
	eff    Effect
	bypass atomic.Bool
}

// Chain is the runtime form of a ChainSpec: effects run in order on a block.
// Parameter and bypass changes are atomic and safe while Process runs on
// another goroutine; the effect list itself is fixed (build a new Chain to
// change it). Process does not allocate.
//
// The whole chain can be switched off (SetOff) for a click-free dry/wet
// crossfade of ChainFadeSeconds. Policy: a switched-off chain keeps
// processing (its output is just not heard), so effect state and tails are
// live and switching back on is seamless; the cost is that bypassing saves
// no CPU.
type Chain struct {
	slots []chainSlot

	off atomic.Bool
	// mix is the audible wet amount 0..1; scratch holds the dry input while
	// the chain is not fully on. Both belong to the audio goroutine.
	mix     float32
	scratch [][2]float32
}

// ChainFadeSeconds is the dry/wet crossfade time when a chain is switched
// on or off.
const ChainFadeSeconds = 0.008

// SetOff switches the whole chain off (true: the dry signal is heard) or on.
func (c *Chain) SetOff(off bool) { c.off.Store(off) }

// Off reports whether the chain is switched off.
func (c *Chain) Off() bool { return c.off.Load() }

// InitOff sets the off flag and jumps the crossfade to it (for a freshly
// built chain, which has nothing to crossfade from).
func (c *Chain) InitOff(off bool) {
	c.off.Store(off)
	if off {
		c.mix = 0
	} else {
		c.mix = 1
	}
}

// BuildChain instantiates the effects of spec and returns the chain together
// with a normalized copy of the spec (every parameter present and clamped).
// seed makes each random effect's noise distinct but reproducible.
func BuildChain(spec ChainSpec, seed uint64) (*Chain, ChainSpec, error) {
	c := &Chain{slots: make([]chainSlot, len(spec))}
	norm := make(ChainSpec, len(spec))
	for i, es := range spec {
		eff, err := NewEffect(es.Type)
		if err != nil {
			return nil, nil, fmt.Errorf("slot %d: %w", i, err)
		}
		if s, ok := eff.(Seeder); ok {
			s.SetSeed(seed*0x9e3779b97f4a7c15 + uint64(i) + 1)
		}
		for name, v := range es.Params {
			eff.Set(name, v)
		}
		c.slots[i].eff = eff
		c.slots[i].bypass.Store(es.Bypass)
		norm[i] = EffectSpec{Type: es.Type, Bypass: es.Bypass, Params: EffectParams(eff)}
	}
	return c, norm, nil
}

// EffectParams reads every parameter of e.
func EffectParams(e Effect) map[string]float64 {
	ps := e.Params()
	m := make(map[string]float64, len(ps))
	for _, p := range ps {
		m[p.Name] = e.Get(p.Name)
	}
	return m
}

// NewChain builds a chain around existing effect instances, in order, with
// every slot active. BuildChain is the usual way to get a chain; this is for
// code that already holds the effects.
func NewChain(effects ...Effect) *Chain {
	c := &Chain{slots: make([]chainSlot, len(effects))}
	for i, e := range effects {
		c.slots[i].eff = e
	}
	return c
}

// Len returns the number of slots.
func (c *Chain) Len() int { return len(c.slots) }

// Effect returns the effect in a slot.
func (c *Chain) Effect(slot int) Effect { return c.slots[slot].eff }

// SetBypass turns a slot's bypass on or off.
func (c *Chain) SetBypass(slot int, on bool) { c.slots[slot].bypass.Store(on) }

// Bypassed reports whether a slot is bypassed.
func (c *Chain) Bypassed(slot int) bool { return c.slots[slot].bypass.Load() }

// Process runs buf through every non-bypassed effect, in place.
func (c *Chain) Process(buf [][2]float32) {
	target := float32(1)
	if c.off.Load() {
		target = 0
	}
	if target == 1 && c.mix == 1 {
		c.run(buf)
		return
	}
	// Not fully on: keep the dry signal, run the effects (see Chain) and
	// crossfade per sample.
	if cap(c.scratch) < len(buf) {
		c.scratch = make([][2]float32, len(buf))
	}
	dry := c.scratch[:len(buf)]
	copy(dry, buf)
	c.run(buf)
	step := float32(1 / (ChainFadeSeconds * dsp.SampleRate))
	m := c.mix
	for i := range buf {
		switch {
		case m < target:
			m = min(target, m+step)
		case m > target:
			m = max(target, m-step)
		}
		buf[i][0] = dry[i][0] + (buf[i][0]-dry[i][0])*m
		buf[i][1] = dry[i][1] + (buf[i][1]-dry[i][1])*m
	}
	c.mix = m
}

func (c *Chain) run(buf [][2]float32) {
	for i := range c.slots {
		if !c.slots[i].bypass.Load() {
			c.slots[i].eff.Process(buf)
		}
	}
}

// Reset clears the state of every effect.
func (c *Chain) Reset() {
	for i := range c.slots {
		c.slots[i].eff.Reset()
	}
}
