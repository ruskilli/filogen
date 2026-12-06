package ui

import (
	"fmt"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
)

// newEffectsPanel has one chain editor per target (master and instruments).
func newEffectsPanel(e *engine.Engine) fyne.CanvasObject {
	var items []*container.TabItem
	for _, t := range engine.ChainTargets() {
		name := strings.ToUpper(t.String()[:1]) + t.String()[1:]
		items = append(items, container.NewTabItem(name, newChainEditor(e, t).obj))
	}
	return container.NewAppTabs(items...)
}

// chainEditor edits the effect chain of one target: a list of slots with
// bypass, reorder and remove buttons and auto-built parameter sliders, plus
// an "Add effect" selector. Parameter edits go straight to the live chain;
// structural edits (add, remove, move) rebuild the list.
type chainEditor struct {
	e      *engine.Engine
	target engine.ChainTarget
	obj    fyne.CanvasObject
	slots  *fyne.Container
}

func newChainEditor(e *engine.Engine, t engine.ChainTarget) *chainEditor {
	c := &chainEditor{e: e, target: t, slots: container.NewVBox()}
	add := newSelect(engine.EffectTypes(), nil)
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

func (c *chainEditor) edit(fn func(engine.ChainSpec) engine.ChainSpec) {
	spec := fn(c.e.Chain(c.target))
	if err := c.e.SetChain(c.target, spec); err != nil {
		fyne.LogError("set chain", err)
	}
	c.refresh()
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
	spec := c.e.Chain(c.target)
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
	bypass := newCheck("Bypass", nil)
	bypass.Checked = es.Bypass
	bypass.OnChanged = func(on bool) { _ = c.e.SetEffectBypass(c.target, i, on) }
	up := newButton("Up", func() { c.move(i, -1) })
	down := newButton("Down", func() { c.move(i, 1) })
	remove := newButton("Remove", func() { c.remove(i) })
	header := container.NewHBox(title, bypass, up, down, remove)

	rows := container.NewVBox()
	byName := map[string]fyne.CanvasObject{}
	source := 0 // current autowah source, drives which params are shown
	applyVisibility := func() {
		for name, row := range byName {
			if paramVisible(es.Type, name, source) {
				row.Show()
			} else {
				row.Hide()
			}
		}
		rows.Refresh()
	}
	for _, ps := range eff.Params() {
		ps := ps
		var row fyne.CanvasObject
		if len(ps.Choices) > 0 {
			idx := choiceIndex(ps, es.Params)
			if ps.Name == "source" {
				source = idx
			}
			row = newChoiceRow(ps, idx, func(n int) {
				_ = c.e.UpdateEffectParam(c.target, i, ps.Name, float64(n))
				if ps.Name == "source" {
					source = n
					applyVisibility()
				}
			})
		} else {
			m := linearMap(ps.Min, ps.Max)
			if ps.Log {
				m = logMap(ps.Min, ps.Max)
			}
			row = newControl(ps.Label, m, es.Params[ps.Name], paramFormat(ps), func(v float64) {
				_ = c.e.UpdateEffectParam(c.target, i, ps.Name, v)
			}).obj
		}
		byName[ps.Name] = row
		rows.Add(row)
	}
	applyVisibility()
	return container.NewVBox(header, rows, widget.NewSeparator())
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

// newChoiceRow is a labelled select laid out like a slider row (label column,
// control, empty value column) so the rows line up.
func newChoiceRow(ps engine.ParamSpec, idx int, onChange func(int)) fyne.CanvasObject {
	sel := newSelect(ps.Choices, nil)
	sel.SetSelectedIndex(idx)
	sel.OnChanged = func(string) { onChange(sel.SelectedIndex()) }
	lbl := container.NewGridWrap(fyne.NewSize(66, 36), widget.NewLabel(ps.Label))
	pad := container.NewGridWrap(fyne.NewSize(66, 36), widget.NewLabel(""))
	return container.NewBorder(nil, nil, lbl, pad, sel)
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
	case p.Unit != "":
		return "%.1f " + p.Unit
	case p.Max-p.Min > 1:
		return "%.1f"
	}
	return "%.2f"
}
