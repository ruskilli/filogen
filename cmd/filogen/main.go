// Command filogen is a small lo-fi background-music generator with a GUI.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"github.com/ebitengine/oto/v3"

	"github.com/ruskilli/filogen/assets"
	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui"
)

const appID = "io.github.ruskilli.filogen"

// version is set at release time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("filogen", version)
		return
	}
	ui.SetVersion(version)
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "filogen:", err)
		os.Exit(1)
	}
}

func run() error {
	eng := engine.New()

	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   engine.SampleRate,
		ChannelCount: engine.Channels,
		Format:       oto.FormatFloat32LE,
		BufferSize:   40 * time.Millisecond,
	})
	if err != nil {
		return fmt.Errorf("audio output: %w", err)
	}
	<-ready
	player := ctx.NewPlayer(eng)
	// ~25 ms of audio: keeps control latency low.
	player.SetBufferSize(engine.SampleRate / 40 * engine.BytesPerFrame)
	player.Play()
	defer player.Close()

	a := app.NewWithID(appID)
	a.SetIcon(assets.Icon)
	// The window title doubles as the X11 WM_CLASS (GLFW uses it for both
	// instance and class); the .desktop file's StartupWMClass must match it.
	// Do not rename it without updating assets/io.github.ruskilli.filogen.desktop.
	win := a.NewWindow("filogen")
	win.SetIcon(assets.Icon)
	content, stop := ui.Build(win, eng)
	defer stop()
	win.SetContent(content)
	win.Resize(fyne.NewSize(1000, 720))
	setupTray(a, win, eng)
	win.ShowAndRun()
	return nil
}
