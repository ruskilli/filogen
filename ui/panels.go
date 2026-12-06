package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
)

// progressionPanel has one free-text chord entry per bar (with presets in a
// drop-down). Symbols are parsed here, on the UI
// goroutine; invalid ones show the parse error and are not applied.
func progressionPanel(e *engine.Engine, togglePlay func()) fyne.CanvasObject {
	pat := e.Pattern()
	status := widget.NewLabel("")
	bars := make([]fyne.CanvasObject, 0, engine.BarsPerLoop)
	for bar := 0; bar < engine.BarsPerLoop; bar++ {
		bar := bar
		s := newChordEntry(engine.ChordPresets(), togglePlay)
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
		bars = append(bars, container.NewVBox(
			widget.NewLabelWithStyle(fmt.Sprintf("Bar %d", bar+1), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), newChordBar(s).obj))
	}
	title := widget.NewLabelWithStyle("Progression", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	row := container.NewGridWithColumns(engine.BarsPerLoop, bars...)
	return container.NewVBox(widget.NewSeparator(), title, row, status)
}
