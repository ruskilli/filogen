package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
)

func TestBassSlideMenuToggleAndLabel(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	var got engine.BassStep
	b := newBassPicker(engine.BassStep{On: true, Semitone: 7}, func() theory.Chord { return theory.MustParseChord("C") }, func(s engine.BassStep) { got = s })
	win := test.NewWindow(container.NewCenter(b))
	defer win.Close()

	find := func(match func(string) bool) *fyne.MenuItem {
		for _, it := range menuLeaves(bassMenu(theory.MustParseChord("C"), b.cur, b.set)) {
			if match(it.Label) {
				return it
			}
		}
		t.Fatal("menu item not found")
		return nil
	}
	slide := func() *fyne.MenuItem {
		return find(func(l string) bool { return strings.Contains(l, "Slide into this note") })
	}
	if it := slide(); it.Checked || it.Disabled {
		t.Fatalf("slide item checked %v disabled %v on a plain step", it.Checked, it.Disabled)
	}
	slide().Action()
	if !got.Slide || got.Semitone != 7 || b.Text != "↗5" {
		t.Fatalf("after toggling: step %+v label %q", got, b.Text)
	}
	if !slide().Checked {
		t.Fatal("slide item not checked on a slide step")
	}

	// picking another note keeps the flag
	find(func(l string) bool { return strings.HasPrefix(l, "6 — ") }).Action()
	if !got.Slide || got.Semitone != 9 || b.Text != "↗6" {
		t.Fatalf("after picking 6: %+v %q", got, b.Text)
	}

	// toggling off
	slide().Action()
	if got.Slide || b.Text != "6" {
		t.Fatalf("after toggling off: %+v %q", got, b.Text)
	}

	// clearing the step clears the flag; an off step cannot slide
	slide().Action()
	b.set(engine.BassStep{})
	if !slide().Disabled || got.Slide || b.Text != "-" {
		t.Fatalf("off step: step %+v label %q", got, b.Text)
	}
}
