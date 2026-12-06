// Package ui builds the filogen Fyne interface around an engine.Engine.
// It deliberately does not import fyne.io/fyne/v2/app so that it can be
// type-checked and tested without OpenGL/X11 (see ui_test.go).
package ui

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
)

// Play button labels; Space toggles playback from anywhere (see space.go).
const (
	playLabel = "Play (Space)"
	stopLabel = "Stop (Space)"
)

// Build creates the main window content for e. The returned stop function
// ends the playhead polling goroutine; call it when the window closes.
func Build(win fyne.Window, e *engine.Engine) (content fyne.CanvasObject, stop func()) {
	content, stop, _ = build(win, e)
	return content, stop
}

// build creates the window content, the song file handling and the main
// menu. Loading or creating a song rebuilds the body (so every control shows
// the new song); vis is the first body's visuals.
func build(win fyne.Window, e *engine.Engine) (content fyne.CanvasObject, stop func(), vis *visuals) {
	noteNames.load()
	trLabel := newTransposeLabel()
	file := newSongFile(win, e)
	host := container.NewStack()
	var stopBody func()
	mount := func() {
		if stopBody != nil {
			stopBody()
		}
		var body fyne.CanvasObject
		body, stopBody, vis = buildBody(win, e, trLabel)
		host.Objects = []fyne.CanvasObject{body}
		host.Refresh()
	}
	mount()
	first := vis
	mm := installMainMenu(win, e, file, trLabel)
	file.onLoaded = func() {
		mount()
		mm.refreshTranspose()
	}

	titleDone := make(chan struct{})
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-titleDone:
				return
			case <-t.C:
				fyne.Do(file.updateTitle)
			}
		}
	}()
	var closed bool
	return host, func() {
		if !closed {
			closed = true
			close(titleDone)
			stopBody()
		}
	}, first
}

// buildBody creates the controls for the engine's current song.
func buildBody(win fyne.Window, e *engine.Engine, trLabel *widget.Label) (content fyne.CanvasObject, stop func(), vis *visuals) {
	params := e.Params()
	vis = newVisuals(e)

	tempo := newControl("Tempo", linearMap(engine.TempoMin, engine.TempoMax), params.Tempo, "%.0f BPM", func(v float64) {
		e.UpdateParams(func(p *engine.Params) { p.Tempo = v })
	})
	bar := newTransportBar(e, params, tempo, trLabel)
	togglePlay := func() {
		if e.IsPlaying() {
			e.Stop()
		} else {
			e.Play()
		}
		bar.sync()
	}
	fadeToggle := func() {
		toggleFade(e)
		bar.sync()
	}
	bar.play.OnTapped = togglePlay
	bar.fade.OnTapped = fadeToggle
	installTransportKeys(win.Canvas(), togglePlay, fadeToggle)
	installMuteSoloShortcuts(win.Canvas(), e)
	transport := bar.obj

	grid := newStepGrid(e, togglePlay)
	panels := container.NewGridWithColumns(3,
		widget.NewCard("Bass", "", bassPanel(e)),
		widget.NewCard("Chords", "", chordsPanel(e)),
		widget.NewCard("Drums", "", drumsPanel(e)),
	)
	top := container.NewVBox(transport, vis.transportStrip(), widget.NewSeparator())
	body := container.NewVBox(
		widget.NewCard("Visuals", "", vis.card()),
		widget.NewCard("Pattern", "", container.NewVBox(grid.obj, progressionPanel(e, togglePlay))),
		panels,
		widget.NewCard("Effects", "", newEffectsPanel(e)),
	)

	done := make(chan struct{})
	go func() {
		t := time.NewTicker(33 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				step := e.CurrentStep()
				fyne.Do(func() { grid.setStep(step); bar.sync() })
			}
		}
	}()
	stopVis := vis.start()
	var closed bool
	win.Resize(fyne.NewSize(1000, 720))
	return container.NewBorder(top, nil, nil, nil, container.NewVScroll(body)), func() {
		if !closed {
			closed = true
			stopVis()
			close(done)
		}
	}, vis
}
