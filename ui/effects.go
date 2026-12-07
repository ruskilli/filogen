package ui

import (
	"fmt"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

// chainEditor edits one effect chain: a list of slots with bypass, reorder
// and remove buttons and a compact grid of knobs per effect (Choices params
// are small selects), plus an "Add effect" selector and the preset bar.
// Parameter edits go straight to the live chain; structural edits (add,
// remove, move) rebuild the list.
//
// The chain is the master chain, a whole target group (newChainEditor; the
// group API is no longer in the UI, see fxdrawer.go) or, in the FX drawer,
// one instrument (newInstrumentChainEditor).
type chainEditor struct {
	e      *engine.Engine
	target engine.ChainTarget
	// perInst selects the instrument chain of inst instead of target.
	perInst bool
	inst    int
	// onChange runs after every edit (the FX buttons refresh their badges).
	onChange func()
	obj      fyne.CanvasObject
	slots    *fyne.Container
}

func newChainEditor(e *engine.Engine, t engine.ChainTarget) *chainEditor {
	return buildChainEditor(&chainEditor{e: e, target: t})
}

// newInstrumentChainEditor edits the chain of the single instrument id.
func newInstrumentChainEditor(e *engine.Engine, id int) *chainEditor {
	return buildChainEditor(&chainEditor{e: e, perInst: true, inst: id})
}

func buildChainEditor(c *chainEditor) *chainEditor {
	c.slots = container.NewVBox()
	add := widgets.NewSelect(engine.EffectTypes(), nil)
	add.PlaceHolder = "Add effect…"
	add.OnChanged = func(typ string) {
		if typ == "" {
			return
		}
		c.add(typ)
		add.ClearSelected()
	}
	c.obj = container.NewVBox(c.slots, newPresetBar(c).obj, add)
	c.refresh()
	return c
}

func (c *chainEditor) chain() engine.ChainSpec {
	if c.perInst {
		return c.e.InstrumentChain(c.inst)
	}
	return c.e.Chain(c.target)
}

func (c *chainEditor) setChain(spec engine.ChainSpec) error {
	if c.perInst {
		return c.e.SetInstrumentChain(c.inst, spec)
	}
	return c.e.SetChain(c.target, spec)
}

// updateParam sets one parameter on the live chain. A per-instrument edit
// goes through SetInstrumentChain, which updates an unchanged structure in
// place (no rebuild, no effect state reset).
func (c *chainEditor) updateParam(slot int, name string, v float64) {
	if !c.perInst {
		_ = c.e.UpdateEffectParam(c.target, slot, name, v)
		return
	}
	spec := c.e.InstrumentChain(c.inst)
	if slot < 0 || slot >= len(spec) {
		return
	}
	if spec[slot].Params == nil {
		spec[slot].Params = map[string]float64{}
	}
	spec[slot].Params[name] = v
	if err := c.e.SetInstrumentChain(c.inst, spec); err != nil {
		fyne.LogError("set instrument chain", err)
	}
}

func (c *chainEditor) setBypass(slot int, on bool) {
	if !c.perInst {
		_ = c.e.SetEffectBypass(c.target, slot, on)
	} else if spec := c.e.InstrumentChain(c.inst); slot >= 0 && slot < len(spec) {
		spec[slot].Bypass = on
		if err := c.e.SetInstrumentChain(c.inst, spec); err != nil {
			fyne.LogError("set instrument chain", err)
		}
	}
	c.changed()
}

func (c *chainEditor) changed() {
	if c.onChange != nil {
		c.onChange()
	}
}

func (c *chainEditor) edit(fn func(engine.ChainSpec) engine.ChainSpec) {
	spec := fn(c.chain())
	if err := c.setChain(spec); err != nil {
		fyne.LogError("set chain", err)
	}
	c.refresh()
	c.changed()
}

func (c *chainEditor) add(typ string) {
	c.edit(func(s engine.ChainSpec) engine.ChainSpec { return append(s, engine.EffectSpec{Type: typ}) })
}

func (c *chainEditor) remove(i int) {
	c.edit(func(s engine.ChainSpec) engine.ChainSpec { return append(s[:i], s[i+1:]...) })
}

func (c *chainEditor) move(i, d int) {
	c.edit(func(s engine.ChainSpec) engine.ChainSpec {
		if j := i + d; j >= 0 && j < len(s) {
			s[i], s[j] = s[j], s[i]
		}
		return s
	})
}

func (c *chainEditor) refresh() {
	spec := c.chain()
	objs := make([]fyne.CanvasObject, 0, len(spec))
	for i, es := range spec {
		objs = append(objs, c.slot(i, es))
	}
	c.slots.Objects = objs
	c.slots.Refresh()
}

func (c *chainEditor) slot(i int, es engine.EffectSpec) fyne.CanvasObject {
	eff, err := engine.NewEffect(es.Type)
	if err != nil {
		return widget.NewLabel(es.Type + ": " + err.Error())
	}
	title := widget.NewLabelWithStyle(fmt.Sprintf("%s (%s)", es.Type, eff.Kind()), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.Truncation = fyne.TextTruncateEllipsis
	bypass := widgets.NewCheck("Bypass", nil)
	bypass.Checked = es.Bypass
	bypass.OnChanged = func(on bool) { c.setBypass(i, on) }
	iconBtn := func(icon fyne.Resource, f func()) *widgets.Button {
		b := widgets.NewButton("", f)
		b.Icon = icon
		b.Importance = widget.LowImportance
		return b
	}
	up := iconBtn(theme.MoveUpIcon(), func() { c.move(i, -1) })
	down := iconBtn(theme.MoveDownIcon(), func() { c.move(i, 1) })
	remove := iconBtn(theme.DeleteIcon(), func() { c.remove(i) })
	header := container.NewBorder(nil, nil, nil, container.NewHBox(bypass, up, down, remove), title)

	selects := container.NewVBox()
	knobs := container.NewGridWithColumns(knobColumns)
	byName := map[string]fyne.CanvasObject{}
	source := 0 // current autowah source, drives which params are shown
	applyVisibility := func() {
		for name, o := range byName {
			if paramVisible(es.Type, name, source) {
				o.Show()
			} else {
				o.Hide()
			}
		}
		knobs.Refresh()
		selects.Refresh()
	}
	for _, ps := range eff.Params() {
		ps := ps
		if len(ps.Choices) > 0 {
			idx := choiceIndex(ps, es.Params)
			if ps.Name == "source" {
				source = idx
			}
			row := newChoiceRow(ps, idx, func(n int) {
				c.updateParam(i, ps.Name, float64(n))
				if ps.Name == "source" {
					source = n
					applyVisibility()
				}
				c.changed()
			})
			byName[ps.Name] = row
			selects.Add(row)
			continue
		}
		v, ok := es.Params[ps.Name]
		if !ok {
			v = ps.Default
		}
		cell := newParamKnob(ps, v, func(v float64) { c.updateParam(i, ps.Name, v) })
		byName[ps.Name] = cell
		knobs.Add(cell)
	}
	applyVisibility()
	return container.NewVBox(header, selects, knobs, widget.NewSeparator())
}

// knobColumns is the number of effect knobs per row in a slot.
const knobColumns = 4

// paramKnobSpec is the knob range of an effect parameter, with the value
// text from paramFormat.
func paramKnobSpec(ps engine.ParamSpec) widgets.KnobSpec {
	f := paramFormat(ps)
	return widgets.KnobSpec{
		Min: ps.Min, Max: ps.Max, Default: ps.Default, Log: ps.Log && ps.Min > 0,
		Bipolar: ps.Min < 0 && ps.Max > 0,
		Format:  func(v float64) string { return fmt.Sprintf(f, v) },
	}
}

// newParamKnob is a knob with its label under it.
func newParamKnob(ps engine.ParamSpec, v float64, onChange func(float64)) fyne.CanvasObject {
	k := widgets.NewKnob(paramKnobSpec(ps), v, onChange)
	l := widget.NewLabelWithStyle(ps.Label, fyne.TextAlignCenter, fyne.TextStyle{})
	l.Truncation = fyne.TextTruncateEllipsis
	return container.NewVBox(container.NewCenter(k), l)
}

// choiceIndex is the selected index of an enum param: the stored value, or
// the default, rounded and clamped to the choices.
func choiceIndex(ps engine.ParamSpec, params map[string]float64) int {
	v, ok := params[ps.Name]
	if !ok {
		v = ps.Default
	}
	i := int(math.Floor(v + 0.5))
	return max(0, min(len(ps.Choices)-1, i))
}

// newChoiceRow is a labelled select, label column then the select.
func newChoiceRow(ps engine.ParamSpec, idx int, onChange func(int)) fyne.CanvasObject {
	sel := widgets.NewSelect(ps.Choices, nil)
	sel.SetSelectedIndex(idx)
	sel.OnChanged = func(string) { onChange(sel.SelectedIndex()) }
	lbl := container.NewGridWrap(fyne.NewSize(80, 36), widget.NewLabel(ps.Label))
	return container.NewBorder(nil, nil, lbl, nil, sel)
}

// paramVisible hides autowah params that do not apply to the current source:
// pedal is Manual only, rate LFO only; sensitivity, attack, release and
// direction Envelope only. Everything else is always shown.
func paramVisible(typ, name string, source int) bool {
	if typ != "autowah" {
		return true
	}
	switch name {
	case "pedal":
		return source == 2
	case "rate":
		return source == 1
	case "sensitivity", "attack", "release", "direction":
		return source == 0
	}
	return true
}

func paramFormat(p engine.ParamSpec) string {
	switch {
	case p.Unit == "Hz":
		return "%.0f Hz"
	case p.Unit == "s":
		return "%.2f s"
	case p.Unit != "":
		return "%.1f " + p.Unit
	case p.Max-p.Min > 1:
		return "%.1f"
	}
	return "%.2f"
}
