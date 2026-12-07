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
	"github.com/ruskilli/filogen/ui/widgets"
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
	showVisuals.load()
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

	tempo := widgets.NewControl("Tempo", widgets.LinearMap(engine.TempoMin, engine.TempoMax), params.Tempo, "%.0f BPM", func(v float64) {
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

	hub := newFXHub(e, togglePlay)
	grid := newStepGrid(e, togglePlay)
	master, stopMaster := newMasterRow(e)
	prog := newProgression(e, togglePlay)
	grid.onBar = prog.highlight
	prog.highlight(grid.shownBar())
	top := container.NewVBox(transport, vis.bannerStrip(), widget.NewSeparator())
	body := container.NewVBox(
		vis.card(),
		widget.NewCard("Pattern", "", container.NewVBox(grid.obj, master.obj, prog.obj)),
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
				step, curBar := e.CurrentStep(), e.CurrentBar()
				if step < 0 {
					curBar = -1
				}
				fyne.Do(func() {
					grid.setStep(step)
					grid.followBar(curBar)
					bar.sync()
				})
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
			stopMaster()
			hub.release()
			close(done)
		}
	}, vis
}
