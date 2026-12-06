package main

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
)

func TestSetupTrayHeadless(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	setupTray(a, a.NewWindow("filogen"), engine.New()) // must not panic without a tray
}

func TestTogglePlayFallback(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("filogen")
	e := engine.New()
	togglePlay(w, e)
	if !e.IsPlaying() {
		t.Fatal("expected playing")
	}
	togglePlay(w, e)
	if e.IsPlaying() {
		t.Fatal("expected stopped")
	}
}

func TestTogglePlayUsesSpaceHandler(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("filogen")
	n := 0
	w.Canvas().SetOnTypedKey(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeySpace {
			n++
		}
	})
	togglePlay(w, engine.New())
	if n != 1 {
		t.Fatalf("space handler called %d times", n)
	}
}
