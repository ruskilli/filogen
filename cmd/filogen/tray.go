package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/godbus/dbus/v5"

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
	if !trayWanted(runtime.GOOS, watcherPresent) {
		if os.Getenv("FILOGEN_DEBUG") != "" {
			fmt.Fprintln(os.Stderr, "filogen: no StatusNotifier host on the session bus, skipping tray icon")
		}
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

const watcherName = "org.kde.StatusNotifierWatcher"

// trayWanted decides whether to set up the tray. Only Linux and the BSDs use
// StatusNotifier, so elsewhere it is always true; there it asks hasWatcher
// (injected so tests need no bus) whether a tray host is running.
func trayWanted(goos string, hasWatcher func() bool) bool {
	switch goos {
	case "linux", "freebsd", "openbsd", "netbsd", "dragonfly":
		return hasWatcher()
	}
	return true
}

// watcherPresent reports whether a StatusNotifier watcher owns its name on the
// session bus. Any failure or a timeout (300 ms) counts as absent, so startup
// is never held up for long.
func watcherPresent() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return false
	}
	defer conn.Close()
	var has bool
	call := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, watcherName)
	if call.Store(&has) != nil {
		return false
	}
	return has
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
