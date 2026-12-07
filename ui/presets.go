package ui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

const userPresetPrefix = "User: "

// userPresetDir is where user chain presets are stored, one JSON file each:
// <os.UserConfigDir()>/filogen/presets/fx (e.g. ~/.config/filogen/presets/fx).
// Empty means no persistence (the Save button reports an error).
var userPresetDir = defaultUserPresetDir()

func defaultUserPresetDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "filogen", "presets", "fx")
}

// presetBars are all live preset bars, so a save in one tab refreshes the
// lists in the others.
var (
	presetBarsMu sync.Mutex
	presetBars   []*presetBar
)

// presetBar is the "Preset…" selector with Save as preset… and Clear buttons
// of one chain editor.
type presetBar struct {
	c       *chainEditor
	obj     fyne.CanvasObject
	sel     *widgets.Select
	presets map[string]engine.ChainPreset // by select option
}

func newPresetBar(c *chainEditor) *presetBar {
	b := &presetBar{c: c}
	b.sel = widgets.NewSelect(nil, func(opt string) {
		if opt == "" {
			return
		}
		p, ok := b.presets[opt]
		b.sel.ClearSelected()
		if ok {
			b.askApply(p)
		}
	})
	b.sel.PlaceHolder = "Preset…"
	save := widgets.NewButton("Save as preset…", b.askSave)
	clear := widgets.NewButton("Clear", b.askClear)
	b.obj = container.NewHBox(b.sel, save, clear)
	b.reload()
	presetBarsMu.Lock()
	presetBars = append(presetBars, b)
	presetBarsMu.Unlock()
	return b
}

// reload rebuilds the option list: built-in presets, then user presets.
func (b *presetBar) reload() {
	b.presets = map[string]engine.ChainPreset{}
	var opts []string
	for _, p := range engine.AvailableChainPresets() {
		opts = append(opts, p.Name)
		b.presets[p.Name] = p
	}
	if userPresetDir != "" {
		user, err := engine.LoadUserChainPresets(userPresetDir)
		if err != nil {
			fyne.LogError("load user presets", err)
		}
		for _, p := range user {
			opt := userPresetPrefix + p.Name
			opts = append(opts, opt)
			b.presets[opt] = p
		}
	}
	b.sel.Options = opts
	b.sel.Refresh()
}

// window finds the window that shows the bar, if any.
func (b *presetBar) window() fyne.Window {
	app := fyne.CurrentApp()
	if app == nil {
		return nil
	}
	cv := app.Driver().CanvasForObject(b.obj)
	for _, w := range app.Driver().AllWindows() {
		if w.Canvas() == cv {
			return w
		}
	}
	return nil
}

// confirm asks msg in a dialog; without a window the action runs directly.
func (b *presetBar) confirm(msg string, onYes func()) {
	w := b.window()
	if w == nil {
		onYes()
		return
	}
	showConfirm("Are you sure?", msg, func(ok bool) {
		if ok {
			onYes()
		}
	}, w)
}

// showConfirm is a variable so tests can answer confirmations.
var showConfirm = dialog.ShowConfirm

func (b *presetBar) askApply(p engine.ChainPreset) {
	if len(b.c.e.Chain(b.c.target)) == 0 {
		b.c.applyPreset(p)
		return
	}
	b.confirm("Replace current effects with preset "+p.Name+"?", func() { b.c.applyPreset(p) })
}

func (b *presetBar) askClear() {
	if len(b.c.e.Chain(b.c.target)) == 0 {
		return
	}
	b.confirm("Remove all effects from this chain?", b.c.clear)
}

func (b *presetBar) askSave() {
	w := b.window()
	if w == nil {
		return
	}
	name := widget.NewEntry()
	name.SetPlaceHolder("Preset name")
	desc := widget.NewMultiLineEntry()
	desc.SetPlaceHolder("Description (optional)")
	form := dialog.NewForm("Save as preset", "Save", "Cancel", []*widget.FormItem{
		widget.NewFormItem("Name", name),
		widget.NewFormItem("Description", desc),
	}, func(ok bool) {
		if !ok {
			return
		}
		if err := b.save(strings.TrimSpace(name.Text), strings.TrimSpace(desc.Text)); err != nil {
			dialog.ShowError(err, w)
		}
	}, w)
	form.Show()
}

// save stores the current chain as a user preset and refreshes every bar.
func (b *presetBar) save(name, description string) error {
	if userPresetDir == "" {
		return os.ErrNotExist
	}
	p := engine.ChainPreset{Name: name, Description: description, Chain: b.c.e.Chain(b.c.target)}
	if err := engine.SaveUserChainPreset(userPresetDir, p); err != nil {
		return err
	}
	presetBarsMu.Lock()
	bars := append([]*presetBar(nil), presetBars...)
	presetBarsMu.Unlock()
	for _, o := range bars {
		o.reload()
	}
	return nil
}

// applyPreset replaces the chain with a copy of the preset's.
func (c *chainEditor) applyPreset(p engine.ChainPreset) {
	c.edit(func(engine.ChainSpec) engine.ChainSpec { return p.Chain.Clone() })
}

// clear removes every effect from the chain.
func (c *chainEditor) clear() {
	c.edit(func(engine.ChainSpec) engine.ChainSpec { return nil })
}
