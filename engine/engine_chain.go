package engine

import (
	"fmt"

	"github.com/ruskilli/filogen/engine/fx"
)

// ChainTarget selects which signal an effect chain processes. It is the
// convenience API of the original UI: Master is the song's master chain and
// each instrument target stands for every instrument of that kind (Drums is
// kick, snare, hat and every drum-voice type). Use SetInstrumentChain to address one instrument.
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

func (t ChainTarget) valid() bool { return t >= 0 && t < numTargets }

func (t ChainTarget) types() []string {
	switch t {
	case Drums:
		return append([]string{TypeKick, TypeSnare, TypeHat}, DrumVoiceTypes()...)
	case Bass:
		return []string{TypeBass}
	case Chords:
		return ToneTypes()
	}
	return nil
}

// keys returns the chain keys of a target: 0 for the master chain, otherwise
// the IDs of the instruments the target covers.
func (e *Engine) keys(t ChainTarget) ([]int, error) {
	if !t.valid() {
		return nil, fmt.Errorf("engine: invalid chain target %d", int(t))
	}
	if t == Master {
		return []int{0}, nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	var ids []int
	for _, in := range e.song.Instruments {
		for _, typ := range t.types() {
			if in.Type == typ {
				ids = append(ids, in.ID)
			}
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("engine: the song has no %s instrument", t)
	}
	return ids, nil
}

// updateChains applies chain specs by key (0 = master, else instrument ID)
// and returns the normalized specs. When replaceAll is set, keys without an
// entry lose their chain. A key whose effect types and order are unchanged
// is updated in place (parameters and bypass only, no state reset);
// otherwise a new chain is built here, off the audio goroutine, and swapped
// in atomically. Nothing changes when any spec is invalid.
func (e *Engine) updateChains(specs map[int]ChainSpec, replaceAll bool) (map[int]ChainSpec, error) {
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	var old map[int]*Chain
	if p := e.chainTab.Load(); p != nil {
		old = *p
	}
	built := map[int]*Chain{}
	norm := map[int]ChainSpec{}
	for key, spec := range specs {
		if len(spec) == 0 {
			continue
		}
		if cur := old[key]; cur != nil && cur.Len() == len(spec) && spec.SameStructure(e.chainSpecs[key]) {
			continue
		}
		c, n, err := BuildChain(spec, uint64(key)+1)
		if err != nil {
			return nil, err
		}
		c.InitOff(e.chainOff[key])
		built[key], norm[key] = c, n
	}
	tab := map[int]*Chain{}
	newSpecs := map[int]ChainSpec{}
	if !replaceAll {
		for k, c := range old {
			tab[k] = c
		}
		for k, s := range e.chainSpecs {
			newSpecs[k] = s
		}
	}
	for key, spec := range specs {
		switch {
		case len(spec) == 0:
			delete(tab, key)
			delete(newSpecs, key)
		case built[key] != nil:
			tab[key], newSpecs[key] = built[key], norm[key]
		default:
			cur := old[key]
			n := make(ChainSpec, len(spec))
			for i, es := range spec {
				eff := cur.Effect(i)
				for _, ps := range eff.Params() {
					v, ok := es.Params[ps.Name]
					if !ok {
						v = ps.Default // omitted params return to their defaults
					}
					eff.Set(ps.Name, v)
				}
				cur.SetBypass(i, es.Bypass)
				n[i] = EffectSpec{Type: es.Type, Bypass: es.Bypass, Params: fx.EffectParams(eff)}
			}
			tab[key], newSpecs[key] = cur, n
			norm[key] = n
		}
	}
	e.chainSpecs = newSpecs
	e.chainTab.Store(&tab)
	out := map[int]ChainSpec{}
	for k := range specs {
		out[k] = newSpecs[k].Clone()
	}
	return out, nil
}

// SetChain replaces the effect chain of a target (for the instrument targets
// every instrument of that kind gets its own copy). Unknown effect types
// return an error and change nothing; see updateChains for in-place updates.
func (e *Engine) SetChain(t ChainTarget, spec ChainSpec) error {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	keys, err := e.keys(t)
	if err != nil {
		return err
	}
	specs := map[int]ChainSpec{}
	for _, k := range keys {
		specs[k] = spec
	}
	_, err = e.updateChains(specs, false)
	return err
}

// Chain returns a copy of the current chain spec of a target (of its first
// instrument for the instrument targets).
func (e *Engine) Chain(t ChainTarget) ChainSpec {
	keys, err := e.keys(t)
	if err != nil {
		return nil
	}
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	return e.chainSpecs[keys[0]].Clone()
}

// SetInstrumentChain replaces the effect chain of one instrument.
func (e *Engine) SetInstrumentChain(id int, spec ChainSpec) error {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	e.mu.Lock()
	known := e.song.Instrument(id) != nil
	e.mu.Unlock()
	if !known {
		return fmt.Errorf("engine: no instrument %02X", id)
	}
	_, err := e.updateChains(map[int]ChainSpec{id: spec}, false)
	return err
}

// InstrumentChain returns a copy of one instrument's chain spec.
func (e *Engine) InstrumentChain(id int) ChainSpec {
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	return e.chainSpecs[id].Clone()
}

// UpdateEffectParam sets one parameter of the effect in a slot on the live
// chain without rebuilding it or resetting any effect state. The value is
// clamped to the parameter's range.
func (e *Engine) UpdateEffectParam(t ChainTarget, slot int, name string, v float64) error {
	keys, err := e.keys(t)
	if err != nil {
		return err
	}
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	var first error
	for _, k := range keys {
		eff, err := e.liveEffect(k, t, slot)
		if err == nil {
			if _, ok := e.chainSpecs[k][slot].Params[name]; !ok {
				err = fmt.Errorf("engine: effect %q has no parameter %q", eff.Type(), name)
			}
		}
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		eff.Set(name, v)
		e.chainSpecs[k][slot].Params[name] = eff.Get(name)
	}
	return first
}

// SetEffectBypass turns the bypass of one chain slot on or off.
func (e *Engine) SetEffectBypass(t ChainTarget, slot int, bypass bool) error {
	keys, err := e.keys(t)
	if err != nil {
		return err
	}
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	var first error
	for _, k := range keys {
		if _, err := e.liveEffect(k, t, slot); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		(*e.chainTab.Load())[k].SetBypass(slot, bypass)
		e.chainSpecs[k][slot].Bypass = bypass
	}
	return first
}

func (e *Engine) liveEffect(key int, t ChainTarget, slot int) (Effect, error) {
	var c *Chain
	if p := e.chainTab.Load(); p != nil {
		c = (*p)[key]
	}
	if c == nil || slot < 0 || slot >= c.Len() {
		return nil, fmt.Errorf("engine: %s chain has no slot %d", t, slot)
	}
	return c.Effect(slot), nil
}

// applyChainOff sets the whole-chain bypass of every live chain from
// chainOff (the song's flags); the audio goroutine crossfades to it.
func (e *Engine) applyChainOff() {
	e.chainMu.Lock()
	defer e.chainMu.Unlock()
	if p := e.chainTab.Load(); p != nil {
		for k, c := range *p {
			c.SetOff(e.chainOff[k])
		}
	}
}

// SetInstrumentChainBypass switches the whole chain of one instrument off
// (true) or on. The flag is a song setting (saved in .filo) and survives
// edits of the chain. Switching crossfades dry and chain output over
// ChainFadeSeconds; a switched-off chain keeps processing, so its effects
// stay warm (see Chain).
func (e *Engine) SetInstrumentChainBypass(id int, on bool) error {
	found := false
	err := e.UpdateSong(func(s *Song) {
		for i := range s.Instruments {
			if s.Instruments[i].ID == id {
				s.Instruments[i].ChainBypass = on
				found = true
			}
		}
	})
	if err == nil && !found {
		err = fmt.Errorf("engine: no instrument %02X", id)
	}
	return err
}

// InstrumentChainBypass reports whether the chain of instrument id is switched off.
func (e *Engine) InstrumentChainBypass(id int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	in := e.song.Instrument(id)
	return in != nil && in.ChainBypass
}

// SetMasterChainBypass switches the whole master chain off or on.
func (e *Engine) SetMasterChainBypass(on bool) {
	_ = e.UpdateSong(func(s *Song) { s.MasterBypass = on })
}

// MasterChainBypass reports whether the master chain is switched off.
func (e *Engine) MasterChainBypass() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.song.MasterBypass
}
