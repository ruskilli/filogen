package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

// transportBar is the top control row: Play, Fade, the metronome click
// button with its level knob, swing, tempo and the transpose label.
type transportBar struct {
	obj      fyne.CanvasObject
	play     *widgets.Button
	fade     *widgets.Button
	progress *widget.ProgressBar
	click    *widgets.Button
	clickLvl *widgets.Knob
	e        *engine.Engine
}

const (
	clickLabel   = "Click"
	clickKnobPx  = 26
	swingKnobPx  = 28
	fadeBarWidth = 104
)

// newTransportBar builds the row for the engine's current params.
func newTransportBar(e *engine.Engine, params engine.Params, tempo widgets.Control, trLabel *widget.Label) *transportBar {
	t := &transportBar{e: e}
	t.play = widgets.NewButton(playLabel, nil)
	t.fade = widgets.NewButton(fadeStartLabel, nil)
	t.progress = widget.NewProgressBar()
	t.progress.TextFormatter = func() string { return "" }

	t.click = widgets.NewButton(clickLabel, func() {
		on := !e.Params().Metronome.On
		e.UpdateParams(func(p *engine.Params) { p.Metronome.On = on })
		t.syncClick()
	})
	t.clickLvl = widgets.NewKnobSized(widgets.KnobSpec{Min: 0, Max: 1, Default: engine.DefaultParams().Metronome.Level,
		Format: func(v float64) string { return "Click level " + fmtF(v, "%.2f") }},
		params.Metronome.Level, clickKnobPx, func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Metronome.Level = v })
		})

	swing := widgets.NewKnobSized(widgets.KnobSpec{Min: 0, Max: 100, Default: engine.DefaultParams().Swing * 100,
		Format: func(v float64) string { return "Swing " + fmtF(v, "%.0f%%") + "  (triplet ≈ 67%)" }},
		params.Swing*100, swingKnobPx, func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Swing = v / 100 })
		})
	swingGrid := widgets.NewSelect([]string{"8th", "16th"}, func(n string) {
		if g, ok := engine.ParseSwingGrid(n); ok {
			e.UpdateParams(func(p *engine.Params) { p.SwingGrid = g })
		}
	})
	swingGrid.Selected = params.SwingGrid.String()

	fadeCol := container.NewVBox(t.fade, container.NewGridWrap(fyne.NewSize(fadeBarWidth, 6), t.progress))
	left := container.NewHBox(
		t.play, fadeCol,
		container.NewCenter(t.click), container.NewCenter(t.clickLvl),
		widget.NewSeparator(),
		container.NewCenter(widget.NewLabel("Swing")), container.NewCenter(swing), container.NewCenter(swingGrid),
		widget.NewSeparator(),
	)
	t.obj = container.NewBorder(nil, nil, left, trLabel, tempo.Obj)
	t.syncClick()
	t.sync()
	return t
}

// syncClick lights the click button while the metronome is on.
func (t *transportBar) syncClick() {
	imp := widget.MediumImportance
	if t.e.Params().Metronome.On {
		imp = widget.HighImportance
	}
	if t.click.Importance != imp {
		t.click.Importance = imp
		t.click.Refresh()
	}
}

// sync makes the Play and Fade buttons and the fade progress show the
// engine's state. It is cheap and runs on every playhead poll, which also
// catches the transport stopping itself at the end of a fade-out.
func (t *transportBar) sync() {
	play := playLabel
	if t.e.IsPlaying() {
		play = stopLabel
	}
	if t.play.Text != play {
		t.play.SetText(play)
	}
	if l := fadeLabel(t.e); t.fade.Text != l {
		t.fade.SetText(l)
	}
	_, p := t.e.FadeState()
	if t.progress.Value != p {
		t.progress.SetValue(p)
	}
}

func fmtF(v float64, format string) string { return fmt.Sprintf(format, v) }
