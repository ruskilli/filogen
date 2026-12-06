package engine

import (
	"fmt"
	"math"
)

// ChainTarget selects which signal an effect chain processes.
type ChainTarget int

const (
	// Master is the mixed output, after the instrument chains and before the limiter.
	Master ChainTarget = iota
	Drums
	Bass
	Chords
	numTargets
)

func (t ChainTarget) String() string {
	switch t {
	case Master:
		return "master"
	case Drums:
		return "drums"
	case Bass:
		return "bass"
	case Chords:
		return "chords"
	}
	return fmt.Sprintf("target(%d)", int(t))
}

// ChainTargets lists every target in UI order.
func ChainTargets() []ChainTarget { return []ChainTarget{Master, Drums, Bass, Chords} }

// DefaultMasterChain reproduces the lo-fi sound of the original fixed chain:
// wow/flutter, bit crush, tone low-pass, tanh saturation, vinyl crackle and hiss.
func DefaultMasterChain() ChainSpec {
	return ChainSpec{
		{Type: "tape", Params: map[string]float64{"wow": 0.35, "flutter": 0.12, "saturation": 0, "tone": 1, "hiss": 0, "mix": 1}},
		{Type: "crush", Params: map[string]float64{"bits": 13.8, "downsample": 3.8, "mix": 1}},
		{Type: "tone", Params: map[string]float64{"cutoff": 600 * math.Pow(20000.0/600, 0.55), "highpass": 20, "mix": 1}},
		{Type: "saturation", Params: map[string]float64{"drive": 0.25, "mix": 1}},
		{Type: "vinyl", Params: map[string]float64{"crackle": 0.3, "dust": 0, "hiss": 0.3, "rumble": 0, "mix": 1}},
	}
}

func (t ChainTarget) valid() bool { return t >= 0 && t < numTargets }

// SetChain replaces the effect chain of a target. Unknown effect types return
// an error and change nothing. When spec has the same effect types in the
// same order as the current chain, only parameters and bypass flags are
// applied to the live effects (no rebuild, no state reset); otherwise a new
// chain is built here, off the audio goroutine, and swapped in atomically.
func (e *Engine) SetChain(t ChainTarget, spec ChainSpec) error {
	if !t.valid() {
		return fmt.Errorf("engine: invalid chain target %d", int(t))
	}
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	if cur := e.chains[t].Load(); cur != nil && cur.Len() == len(spec) && spec.sameStructure(e.chainSpecs[t]) {
		norm := make(ChainSpec, len(spec))
		for i, es := range spec {
			eff := cur.Effect(i)
			for _, ps := range eff.Params() {
				v, ok := es.Params[ps.Name]
				if !ok {
					v = ps.Default
				}
				eff.Set(ps.Name, v)
			}
			cur.SetBypass(i, es.Bypass)
			norm[i] = EffectSpec{Type: es.Type, Bypass: es.Bypass, Params: effectParams(eff)}
		}
		e.chainSpecs[t] = norm
		return nil
	}
	c, norm, err := BuildChain(spec, uint64(t)+1)
	if err != nil {
		return err
	}
	e.chainSpecs[t] = norm
	e.chains[t].Store(c)
	return nil
}

// Chain returns a copy of the current chain spec of a target.
func (e *Engine) Chain(t ChainTarget) ChainSpec {
	if !t.valid() {
		return nil
	}
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	return e.chainSpecs[t].Clone()
}

// UpdateEffectParam sets one parameter of the effect in a slot on the live
// chain without rebuilding it or resetting any effect state. The value is
// clamped to the parameter's range.
func (e *Engine) UpdateEffectParam(t ChainTarget, slot int, name string, v float64) error {
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	eff, err := e.liveEffect(t, slot)
	if err != nil {
		return err
	}
	if _, ok := e.chainSpecs[t][slot].Params[name]; !ok {
		return fmt.Errorf("engine: effect %q has no parameter %q", eff.Type(), name)
	}
	eff.Set(name, v)
	e.chainSpecs[t][slot].Params[name] = eff.Get(name)
	return nil
}

// SetEffectBypass turns the bypass of one chain slot on or off.
func (e *Engine) SetEffectBypass(t ChainTarget, slot int, bypass bool) error {
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	if _, err := e.liveEffect(t, slot); err != nil {
		return err
	}
	e.chains[t].Load().SetBypass(slot, bypass)
	e.chainSpecs[t][slot].Bypass = bypass
	return nil
}

func (e *Engine) liveEffect(t ChainTarget, slot int) (Effect, error) {
	if !t.valid() {
		return nil, fmt.Errorf("engine: invalid chain target %d", int(t))
	}
	c := e.chains[t].Load()
	if c == nil || slot < 0 || slot >= c.Len() {
		return nil, fmt.Errorf("engine: %s chain has no slot %d", t, slot)
	}
	return c.Effect(slot), nil
}
