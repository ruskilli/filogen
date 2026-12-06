package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/ruskilli/filogen/assets"
	"github.com/ruskilli/filogen/engine"
)

// setupTray installs the system tray icon and menu when the driver supports
// one (the headless test driver and some platforms do not). Closing the
// window still quits the app: hiding to the tray only while playing would
// surprise users on desktops without a tray (stock GNOME), where a hidden
// window could not be brought back.
func setupTray(a fyne.App, win fyne.Window, eng *engine.Engine) {
	d, ok := a.(desktop.App)
	if !ok {
		return
	}
	d.SetSystemTrayIcon(assets.TrayIcon)
	d.SetSystemTrayMenu(fyne.NewMenu("filogen",
		fyne.NewMenuItem("Play/Stop", func() { fyne.Do(func() { togglePlay(win, eng) }) }),
		fyne.NewMenuItem("Show filogen", func() {
			fyne.Do(func() {
				win.Show()
				win.RequestFocus()
			})
		}),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Quit", func() { fyne.Do(a.Quit) }),
	))
}

// togglePlay does what the Space key does. It sends Space through the
// window's canvas handler, so the Play/Stop button label stays in step; if no
// handler is installed it falls back to the engine directly.
func togglePlay(win fyne.Window, eng *engine.Engine) {
	if h := win.Canvas().OnTypedKey(); h != nil {
		h(&fyne.KeyEvent{Name: fyne.KeySpace})
		return
	}
	if eng.IsPlaying() {
		eng.Stop()
	} else {
		eng.Play()
	}
}
