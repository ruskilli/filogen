// Command filogen is a small lo-fi background-music generator with a GUI.
package main

import (
	"fmt"
	"os"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"github.com/ebitengine/oto/v3"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui"
)

func main() {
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

	a := app.NewWithID("io.github.ruskilli.filogen")
	win := a.NewWindow("filogen")
	content, stop := ui.Build(win, eng)
	defer stop()
	win.SetContent(content)
	win.Resize(fyne.NewSize(1000, 720))
	win.ShowAndRun()
	return nil
}
