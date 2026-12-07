package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

// The instrument window ("Bass — instrument") replaces the always-visible
// synth sliders: a type picker on top and the parameters of the instrument as
// a knob grid (Choices params as selects). It opens from the instrument
// button of a grid row, with the same window rules as the FX windows
// (fxwindow.go). Changing the type swaps the instrument live and rebuilds
// the parameter grid. Parameters are saved with the song.

// instGroups orders the type picker. Types that no group lists (new
// generators) land in "Other".
var instGroups = []struct {
	name  string
	types []string
}{
	{"Drums", []string{"kick", "snare", "hat", "openhat", "clap", "toms", "cymbals", "rim", "shaker"}},
	{"Bass", []string{"bass"}},
	{"Keys", []string{"pad", "keys", "epiano", "organ", "piano", "harpsichord"}},
	{"Strings", []string{"guitar", "ukulele"}},
	{"Mallets", []string{"marimba", "xylophone", "vibes", "glockenspiel", "kalimba"}},
}

// instTypeOptions lists every engine instrument type as "Group / type",
// grouped, and the map back to the type.
func instTypeOptions() (opts []string, byOpt map[string]string) {
	byOpt = map[string]string{}
	seen := map[string]bool{}
	add := func(group, typ string) {
		o := group + " / " + typ
		opts = append(opts, o)
		byOpt[o] = typ
		seen[typ] = true
	}
	all := map[string]bool{}
	for _, t := range engine.InstrumentTypes() {
		all[t] = true
	}
	for _, g := range instGroups {
		for _, t := range g.types {
			if all[t] {
				add(g.name, t)
			}
		}
	}
	for _, t := range engine.InstrumentTypes() {
		if !seen[t] {
			add("Other", t)
		}
	}
	return opts, byOpt
}

// instEditor edits one instrument.
type instEditor struct {
	e      *engine.Engine
	id     int
	obj    fyne.CanvasObject
	picker *widgets.Select
	params *fyne.Container
	// onChange runs after a type swap (the window refreshes its controls).
	onChange func()
	byOpt    map[string]string
}

func newInstEditor(e *engine.Engine, id int) *instEditor {
	c := &instEditor{e: e, id: id, params: container.NewVBox()}
	var opts []string
	opts, c.byOpt = instTypeOptions()
	c.picker = widgets.NewSelect(opts, nil)
	c.picker.PlaceHolder = "Type"
	c.picker.Selected = c.optionOf(e.InstrumentType(id))
	c.picker.OnChanged = func(o string) {
		typ, ok := c.byOpt[o]
		if !ok || typ == e.InstrumentType(id) {
			return
		}
		if err := e.SetInstrumentType(id, typ); err != nil {
			fyne.LogError("set instrument type", err)
			return
		}
		c.rebuild()
		if c.onChange != nil {
			c.onChange()
		}
	}
	c.obj = container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel("Type"), nil, c.picker),
		widget.NewSeparator(), c.params)
	c.rebuild()
	return c
}

func (c *instEditor) optionOf(typ string) string {
	for o, t := range c.byOpt {
		if t == typ || (typ == engine.TypeChords && t == "keys") {
			return o
		}
	}
	return ""
}

// rebuild lays out the parameters of the instrument's current type.
func (c *instEditor) rebuild() {
	typ := c.e.InstrumentType(c.id)
	vals := c.e.InstrumentParams(c.id)
	selects := container.NewVBox()
	knobs := container.NewGridWithColumns(knobColumns)
	for _, ps := range engine.InstrumentParamInfo(typ) {
		ps := ps
		if len(ps.Choices) > 0 {
			selects.Add(newChoiceRow(ps, choiceIndex(ps, vals), func(n int) {
				_ = c.e.SetInstrumentParam(c.id, ps.Name, float64(n))
			}))
			continue
		}
		v, ok := vals[ps.Name]
		if !ok {
			v = ps.Default
		}
		knobs.Add(newParamKnob(ps, v, func(v float64) {
			if err := c.e.SetInstrumentParam(c.id, ps.Name, v); err != nil {
				fyne.LogError("set instrument param", err)
			}
		}))
	}
	c.params.Objects = []fyne.CanvasObject{selects, knobs}
	c.params.Refresh()
	if o := c.optionOf(typ); o != "" && c.picker.Selected != o {
		c.picker.Selected = o
		c.picker.Refresh()
	}
}
