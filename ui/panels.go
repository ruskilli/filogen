package ui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
	"github.com/ruskilli/filogen/ui/widgets"
)

// progression is the Progression section; highlight marks the bar the
// grid's Chord row currently shows.
type progression struct {
	obj  fyne.CanvasObject
	hl   [engine.BarsPerLoop]*canvas.Rectangle
	show int
}

// highlight shades the column of bar softly (-1 for none).
func (p *progression) highlight(bar int) {
	p.show = bar
	for i, r := range p.hl {
		if i == bar {
			r.FillColor = widgets.ColAccentSoft
		} else {
			r.FillColor = color.Transparent
		}
		r.Refresh()
	}
}

// progressionPanel is newProgression without the handle.
func progressionPanel(e *engine.Engine, togglePlay func()) fyne.CanvasObject {
	return newProgression(e, togglePlay).obj
}

// newProgression has one free-text chord entry per bar (with presets in a
// drop-down). Symbols are parsed here, on the UI
// goroutine; invalid ones show the parse error and are not applied.
func newProgression(e *engine.Engine, togglePlay func()) *progression {
	pr := &progression{show: -1}
	pat := e.Pattern()
	status := widget.NewLabel("")
	bars := make([]fyne.CanvasObject, 0, engine.BarsPerLoop)
	for bar := 0; bar < engine.BarsPerLoop; bar++ {
		bar := bar
		s := widgets.NewChordEntry(engine.ChordPresets(), togglePlay)
		s.OnChanged = func(text string) {
			c, err := theory.ParseChord(text)
			if err != nil {
				status.SetText(fmt.Sprintf("Bar %d: %v", bar+1, err))
				return
			}
			status.SetText("")
			e.UpdatePattern(func(p *engine.Pattern) { p.Progression[bar] = c })
		}
		s.Validator = func(text string) error {
			_, err := theory.ParseChord(text)
			return err
		}
		s.SetText(pat.Progression[bar].String())
		pr.hl[bar] = canvas.NewRectangle(color.Transparent)
		pr.hl[bar].CornerRadius = theme.InputRadiusSize()
		bars = append(bars, container.NewStack(pr.hl[bar], container.NewVBox(
			widget.NewLabelWithStyle(fmt.Sprintf("Bar %d", bar+1), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), newChordBar(s).obj)))
	}
	title := widget.NewLabelWithStyle("Progression", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	row := container.NewGridWithColumns(engine.BarsPerLoop, bars...)
	pr.obj = container.NewVBox(widget.NewSeparator(), title, row, status)
	return pr
}
