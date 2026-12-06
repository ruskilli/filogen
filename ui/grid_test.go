package ui

import (
	"image/png"
	"os"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
)

func TestBassLabelRoundTrip(t *testing.T) {
	seen := map[string]bool{}
	for i, l := range bassNoteLabels {
		if seen[l] {
			t.Errorf("duplicate label %q", l)
		}
		seen[l] = true
		if i == 0 {
			if bassLabel(engine.BassStep{}) != "-" || bassStep("-").On {
				t.Error("off step should round trip as -")
			}
			continue
		}
		st := bassStep(l)
		if !st.On || st.Semitone != bassNoteSemis[i] {
			t.Errorf("bassStep(%q) = %+v, want semitone %d", l, st, bassNoteSemis[i])
		}
		if got := bassLabel(st); got != l {
			t.Errorf("bassLabel(bassStep(%q)) = %q", l, got)
		}
		if i > 1 && bassNoteSemis[i] <= bassNoteSemis[i-1] {
			t.Errorf("%q is not above %q", l, bassNoteLabels[i-1])
		}
	}
}

func TestBassOldValuesStillLabel(t *testing.T) {
	old := map[int]string{-12: "R↓", -5: "5↓", 0: "R", 3: "b3", 5: "4", 7: "5", 10: "b7", 12: "R↑"}
	for semi, want := range old {
		if got := bassLabel(engine.BassStep{On: true, Semitone: semi}); got != want {
			t.Errorf("semitone %d labelled %q, want %q", semi, got, want)
		}
	}
	if got := bassLabel(engine.BassStep{On: true, Semitone: 9}); got != "6" {
		t.Errorf("sixth labelled %q", got)
	}
	if got := bassLabel(engine.BassStep{On: true, Semitone: 24}); got != "+24" {
		t.Errorf("unlisted value labelled %q", got)
	}
}

func TestBassMenuSelectionAndClear(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	var got engine.BassStep
	b := newBassPicker(engine.BassStep{}, func() theory.Chord { return theory.MustParseChord("C") }, func(s engine.BassStep) { got = s })
	win := test.NewWindow(container.NewCenter(b))
	defer win.Close()

	// The menu lists every interval with an example note, and selecting
	// an item sets the step.
	m := bassMenu(theory.MustParseChord("C"), b.cur, b.set)
	var sixth *fyne.MenuItem
	for _, it := range menuLeaves(m) {
		if strings.HasPrefix(it.Label, "6 — ") {
			sixth = it
		}
	}
	if sixth == nil || !strings.Contains(sixth.Label, "A over C") {
		t.Fatalf("6th menu item missing or without hint: %+v", sixth)
	}
	sixth.Action()
	if got != (engine.BassStep{On: true, Semitone: 9}) || b.Text != "6" {
		t.Fatalf("after picking 6: step %+v text %q", got, b.Text)
	}

	// Tap opens a popup on the canvas.
	test.Tap(b)
	if len(win.Canvas().Overlays().List()) == 0 {
		t.Fatal("tap should open the picker popup")
	}
	win.Canvas().Overlays().Remove(win.Canvas().Overlays().Top())

	// Secondary tap clears.
	test.TapSecondary(b)
	if got.On || b.Text != "-" {
		t.Fatalf("secondary tap: step %+v text %q", got, b.Text)
	}

	// Scrolling steps through values.
	b.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.NewDelta(0, 1)})
	if !got.On || got.Semitone != -12 {
		t.Fatalf("scroll up from off: %+v", got)
	}
	b.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.NewDelta(0, -1)})
	if got.On {
		t.Fatalf("scroll down should return to off: %+v", got)
	}
}

func TestBassGridWritesPattern(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	g := newStepGrid(e, func() {})
	win := test.NewWindow(g.obj)
	defer win.Close()
	var pickers []*bassPicker
	collect(g.obj, &pickers)
	if len(pickers) != engine.StepsPerBar {
		t.Fatalf("pickers = %d", len(pickers))
	}
	pickers[2].set(engine.BassStep{On: true, Semitone: 9})
	if got := e.Pattern().Bass[2]; got != (engine.BassStep{On: true, Semitone: 9}) {
		t.Fatalf("pattern step = %+v", got)
	}
	test.TapSecondary(pickers[2])
	if e.Pattern().Bass[2].On {
		t.Fatal("secondary tap should clear the engine step")
	}
}

func TestBassPickerScreenshot(t *testing.T) {
	p := os.Getenv("FILOGEN_BASS_SHOT")
	if p == "" {
		t.Skip("set FILOGEN_BASS_SHOT to a PNG path")
	}
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	e.UpdatePattern(func(p *engine.Pattern) {
		p.Bass[0] = engine.BassStep{On: true, Semitone: 0}
		p.Bass[4] = engine.BassStep{On: true, Semitone: 9}
		p.Bass[8] = engine.BassStep{On: true, Semitone: -5}
		p.Bass[12] = engine.BassStep{On: true, Semitone: 12}
	})
	g := newStepGrid(e, func() {})
	w := test.NewWindow(g.obj)
	defer w.Close()
	w.Resize(fyne.NewSize(1000, 560))
	var pickers []*bassPicker
	collect(g.obj, &pickers)
	test.Tap(pickers[4])
	f, _ := os.Create(p)
	_ = png.Encode(f, w.Canvas().Capture())
	f.Close()
}

func TestBassChordToneLabels(t *testing.T) {
	for _, l := range []string{"3rd", "5th", "7th", "3rd↑", "7th↓"} {
		st := bassStep(l)
		if !st.On || st.Degree == 0 {
			t.Errorf("%q should be a chord-following step: %+v", l, st)
		}
		if got := bassLabel(st); got != l {
			t.Errorf("round trip %q -> %q", l, got)
		}
	}
	if bassLabel(engine.BassStep{On: true, Semitone: 4}) != "3" {
		t.Error("fixed major third must stay 3")
	}
	m := bassMenu(theory.MustParseChord("Fmaj7"), engine.BassStep{}, func(engine.BassStep) {})
	found := false
	for _, it := range menuLeaves(m) {
		if strings.HasPrefix(it.Label, "3rd — ") {
			found = true
			if !strings.Contains(it.Label, "A on Fmaj7") {
				t.Errorf("hint = %q", it.Label)
			}
			it.Action()
		}
	}
	if !found {
		t.Error("3rd item missing")
	}
}
