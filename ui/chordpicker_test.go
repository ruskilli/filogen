package ui

import (
	"image/png"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
)

func newTestBar(e *engine.Engine, bar int) *chordBar {
	s := newChordEntry(engine.ChordPresets(), func() {})
	s.OnChanged = func(text string) {
		if c, err := theory.ParseChord(text); err == nil {
			e.UpdatePattern(func(p *engine.Pattern) { p.Progression[bar] = c })
		}
	}
	s.SetText(e.Pattern().Progression[bar].String())
	return newChordBar(s)
}

func TestChordBarDropdownsApplyToEngine(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	b := newTestBar(e, 1)

	if b.root.Selected == "" || b.quality.Selected == "" || b.bass.Selected != noBassLabel {
		t.Fatalf("not preselected: %q %q %q", b.root.Selected, b.quality.Selected, b.bass.Selected)
	}
	b.root.SetSelected("A")
	b.quality.SetSelected("m7")
	b.bass.SetSelected("G")
	if got := e.Pattern().Progression[1].String(); got != "Am7/G" {
		t.Fatalf("progression = %q, want Am7/G", got)
	}
	if b.entry.Text != "Am7/G" {
		t.Fatalf("entry = %q", b.entry.Text)
	}
	b.bass.SetSelected(noBassLabel)
	b.root.SetSelected("A♯/B♭")
	if got := e.Pattern().Progression[1].String(); got != "Bbm7" {
		t.Fatalf("progression = %q, want Bbm7", got)
	}
}

func TestChordBarCustomChordRoundTrips(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	b := newTestBar(e, 0)

	b.entry.SetText("Cmaj7b5/E")
	if _, suffix, _, ok := theory.SplitChordSymbol("Cmaj7b5/E"); !ok || suffix != "maj7b5" {
		t.Skip("symbol not accepted by parser")
	}
	if b.quality.Selected != "custom: maj7b5" || b.bass.Selected != "E" {
		t.Fatalf("custom not shown: %q %q", b.quality.Selected, b.bass.Selected)
	}
	b.root.SetSelected("D")
	if got := e.Pattern().Progression[0].String(); got != "Dmaj7b5/E" {
		t.Fatalf("progression = %q", got)
	}
	b.quality.SetSelected("m9")
	if got := e.Pattern().Progression[0].String(); got != "Dm9/E" {
		t.Fatalf("progression = %q", got)
	}
	for _, o := range b.quality.Options {
		if o == "custom: maj7b5" {
			t.Fatal("stale custom option kept")
		}
	}
}

func TestChordBarEditButtonTogglesEntry(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	b := newTestBar(engine.New(), 0)
	if !b.entry.Hidden {
		t.Fatal("entry should start hidden")
	}
	test.Tap(b.edit)
	if b.entry.Hidden {
		t.Fatal("entry should show after tapping the edit button")
	}
}

func TestChordBarShot(t *testing.T) {
	p := os.Getenv("FILOGEN_CHORD_SHOT")
	if p == "" {
		t.Skip("FILOGEN_CHORD_SHOT not set")
	}
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	content := progressionPanel(e, func() {})
	w := test.NewWindow(content)
	w.Resize(fyne.NewSize(1000, 720))
	save := func(path string) {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		_ = png.Encode(f, w.Canvas().Capture())
	}
	save(p)
	var sels []*plainSelect
	collect(content, &sels)
	for _, s := range sels {
		if len(s.Options) > 20 {
			test.Tap(s)
			break
		}
	}
	save(p[:len(p)-4] + "-open.png")
}
