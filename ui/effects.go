package ui

import (
	"fmt"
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
	add := widget.NewSelect(engine.EffectTypes(), nil)
	add.PlaceHolder = "Add effect…"
	add.OnChanged = func(typ string) {
		if typ == "" {
			return
		}
		c.add(typ)
		add.ClearSelected()
	}
	c.obj = container.NewVBox(c.slots, add)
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
	bypass := widget.NewCheck("Bypass", nil)
	bypass.Checked = es.Bypass
	bypass.OnChanged = func(on bool) { _ = c.e.SetEffectBypass(c.target, i, on) }
	up := widget.NewButton("Up", func() { c.move(i, -1) })
	down := widget.NewButton("Down", func() { c.move(i, 1) })
	remove := widget.NewButton("Remove", func() { c.remove(i) })
	header := container.NewHBox(title, bypass, up, down, remove)

	var ctrls []control
	for _, ps := range eff.Params() {
		ps := ps
		m := linearMap(ps.Min, ps.Max)
		if ps.Log {
			m = logMap(ps.Min, ps.Max)
		}
		ctrls = append(ctrls, newControl(ps.Label, m, es.Params[ps.Name], paramFormat(ps), func(v float64) {
			_ = c.e.UpdateEffectParam(c.target, i, ps.Name, v)
		}))
	}
	return container.NewVBox(header, column(ctrls...), widget.NewSeparator())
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
