package engine

import (
	"fmt"
	"sync/atomic"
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

// sameStructure reports whether both specs hold the same effect types in the same order.
func (s ChainSpec) sameStructure(o ChainSpec) bool {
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
type Chain struct {
	slots []chainSlot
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
		norm[i] = EffectSpec{Type: es.Type, Bypass: es.Bypass, Params: effectParams(eff)}
	}
	return c, norm, nil
}

// effectParams reads every parameter of e.
func effectParams(e Effect) map[string]float64 {
	ps := e.Params()
	m := make(map[string]float64, len(ps))
	for _, p := range ps {
		m[p.Name] = e.Get(p.Name)
	}
	return m
}

// Len returns the number of slots.
func (c *Chain) Len() int { return len(c.slots) }

// Effect returns the effect in a slot.
func (c *Chain) Effect(slot int) Effect { return c.slots[slot].eff }

// SetBypass turns a slot's bypass on or off.
func (c *Chain) SetBypass(slot int, on bool) { c.slots[slot].bypass.Store(on) }

// Process runs buf through every non-bypassed effect, in place.
func (c *Chain) Process(buf [][2]float32) {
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
