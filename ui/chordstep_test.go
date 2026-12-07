package ui

import (
	"image/png"
	"os"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
	"github.com/ruskilli/filogen/ui/widgets"
)

// menuLeaves returns the selectable items of a menu, submenus flattened.
func menuLeaves(m *fyne.Menu) []*fyne.MenuItem {
	var out []*fyne.MenuItem
	for _, it := range m.Items {
		if it.ChildMenu != nil {
			out = append(out, menuLeaves(it.ChildMenu)...)
		} else if it.Action != nil {
			out = append(out, it)
		}
	}
	return out
}

// pickChord chooses a root (pitch class) and quality suffix in a chord bar.
func pickChord(b *chordBar, pc int, suffix string) {
	b.root.SetSelectedIndex(pc)
	b.quality.SetSelectedIndex(indexOf(b.qualitySuffixes, suffix))
}

func chordStepFixture(t *testing.T) (fyne.Window, *engine.Engine, []*chordStepButton, *int) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	noteNames.load()
	e := engine.New()
	toggles := new(int)
	g := newStepGrid(e, func() { *toggles++ })
	win := test.NewWindow(g.obj)
	t.Cleanup(win.Close)
	win.Resize(fyne.NewSize(1000, 360))
	var btns []*chordStepButton
	collect(g.obj, &btns)
	if len(btns) != engine.StepsPerBar {
		t.Fatalf("chord step buttons = %d", len(btns))
	}
	return win, e, btns, toggles
}

func TestChordStepLabelKeepsOwnChord(t *testing.T) {
	old := engine.ChordStep{On: true, Length: 4, Strum: 5}
	g7 := theory.MustParseChord("G7")
	if got := chordStepFromLabel("8", old); got.Length != 8 || got.Strum != 5 || !got.On {
		t.Fatalf("hold change: %+v", got)
	}
	if got := chordStepFromLabel("<2", old); !got.Push || got.Length != 2 {
		t.Fatalf("a push: %+v", got)
	}
	if got := chordStepFromLabel("-", old); got.On {
		t.Fatalf("off keeps nothing: %+v", got)
	}
	// A hold change keeps the step's chords in every bar; off and push drop them.
	var p engine.Pattern
	p.ChordSteps[8] = old
	p.SetStepChord(1, 8, g7)
	applyHold(&p, 8, "8")
	if c, ok := p.StepChord(1, 8); !ok || c.Symbol != "G7" || p.ChordSteps[8].Length != 8 {
		t.Fatalf("hold change lost the chord: %+v", p.StepChords[1][8])
	}
	applyHold(&p, 8, "<2")
	if hasOwnChord(p, 8) {
		t.Fatal("a push has no own chord")
	}
	if got := chordStepCaption(old, g7); got != "G7\n4" {
		t.Fatalf("caption %q", got)
	}
	long := engine.ChordStep{On: true, Length: 2}
	if got := chordStepCaption(long, theory.MustParseChord("Cmaj7/E")); got != "Cmaj7…\n2" {
		t.Fatalf("long caption %q", got)
	}
	if got := chordStepCaption(engine.ChordStep{On: true, Length: 2}, theory.Chord{}); got != "2" {
		t.Fatalf("caption %q", got)
	}
}

func TestChordStepPopupSetsAndClearsChord(t *testing.T) {
	win, e, btns, _ := chordStepFixture(t)
	b := btns[8]
	test.Tap(b)
	if len(win.Canvas().Overlays().List()) == 0 {
		t.Fatal("tap should open the step popup")
	}
	if b.pop == nil {
		t.Fatal("popup not built")
	}
	// The step is off: picking a chord switches it on.
	if e.Pattern().ChordSteps[8].On {
		t.Fatal("step 9 should start off")
	}
	pickChord(b.pop.bar, 7, "7")
	pt := e.Pattern()
	if cs, own := pt.ChordSteps[8], pt.StepChords[0][8]; !cs.On || own.Symbol != "G7" || cs.Length == 0 {
		t.Fatalf("after picking G7: %+v %q", cs, own.Symbol)
	}
	if b.Text != "G7\n4" {
		t.Fatalf("caption %q", b.Text)
	}
	if got := e.Pattern().Progression[0].Symbol; got != "Dm9" {
		t.Fatalf("progression changed to %q", got)
	}

	// Hold changes keep the chord.
	b.pop.hold.SetSelected("8 steps")
	if pt := e.Pattern(); pt.ChordSteps[8].Length != 8 || pt.StepChords[0][8].Symbol != "G7" {
		t.Fatalf("after hold change: %+v", pt.ChordSteps[8])
	}

	// Back to the bar's chord.
	b.pop.sync()
	var useBar *widgets.Button
	findButton(b.pop.content, "Use the bar's chord", &useBar)
	if useBar == nil {
		t.Fatal("clear button missing")
	}
	test.Tap(useBar)
	pt = e.Pattern()
	if cs := pt.ChordSteps[8]; !cs.On || hasOwnChord(pt, 8) || cs.Length != 8 {
		t.Fatalf("after clearing: %+v", cs)
	}
	if b.Text != "8" {
		t.Fatalf("caption %q", b.Text)
	}
}

func TestChordStepPopupRespectsNoteNameStyle(t *testing.T) {
	_, e, btns, _ := chordStepFixture(t)
	noteNames.mode = theory.Flats
	b := btns[4]
	test.Tap(b)
	pickChord(b.pop.bar, 10, "maj7")
	if got := e.Pattern().StepChords[0][4].Symbol; got != "Bbmaj7" {
		t.Fatalf("flats style gave %q", got)
	}
	noteNames.mode = theory.Sharps
	b2 := btns[6]
	test.Tap(b2)
	pickChord(b2.pop.bar, 10, "maj7")
	if got := e.Pattern().StepChords[0][6].Symbol; got != "A#maj7" {
		t.Fatalf("sharps style gave %q", got)
	}
}

func TestChordStepWheelAndSecondaryStillCycleHold(t *testing.T) {
	_, e, btns, _ := chordStepFixture(t)
	b := btns[0] // Dm9 held for the bar by default: 16
	if got := e.Pattern().ChordSteps[0]; !got.On || got.Length != 16 {
		t.Fatalf("default step 1: %+v", got)
	}
	b.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.NewDelta(0, 1)})
	if got := e.Pattern().ChordSteps[0]; !got.On || !got.Push || got.Length != 1 {
		t.Fatalf("wheel up from 16 should reach the first push value: %+v", got)
	}
	test.TapSecondary(b)
	test.TapSecondary(b)
	if got := e.Pattern().ChordSteps[0]; got.Length != 12 || got.Push {
		t.Fatalf("after wheel up and two steps back: %+v", got)
	}
	// A step with its own chord skips pushes, which would drop the chord:
	// after the longest hold the next value is off.
	e.UpdatePattern(func(p *engine.Pattern) {
		p.ChordSteps[0] = engine.ChordStep{On: true, Length: 12}
		p.SetStepChord(2, 0, theory.MustParseChord("Am7")) // another bar: still blocks pushes
	})
	b.cycle(1)
	if got := e.Pattern(); got.ChordSteps[0].Length != 16 || got.StepChords[2][0].Symbol != "Am7" || got.ChordSteps[0].Push {
		t.Fatalf("cycled a chord step: %+v", got.ChordSteps[0])
	}
	b.cycle(1)
	if got := e.Pattern(); got.ChordSteps[0].On || hasOwnChord(got, 0) {
		t.Fatalf("past the longest hold the step goes off: %+v", got.ChordSteps[0])
	}
}

func TestSpaceStillTogglesPlayAfterEditingStepChord(t *testing.T) {
	win, e, play := newSpaceFixture(t)
	var btns []*chordStepButton
	collect(win.Content(), &btns)
	if len(btns) != engine.StepsPerBar {
		t.Fatalf("buttons = %d", len(btns))
	}
	b := btns[8]
	test.Tap(b)
	pickChord(b.pop.bar, 7, "7")
	if win.Canvas().Focused() != nil {
		if _, ok := win.Canvas().Focused().(*widgets.ChordEntry); !ok {
			t.Fatalf("unexpected focus %T", win.Canvas().Focused())
		}
	}
	win.Canvas().Unfocus()
	pressSpace(win)
	if !e.IsPlaying() || play.Text != stopLabel {
		t.Fatalf("Space after editing a step chord: playing=%v label=%q", e.IsPlaying(), play.Text)
	}
	// Space typed into the popup's chord entry toggles too and is not typed.
	pressSpace(win)
	b.pop.bar.entry.Show()
	win.Canvas().Focus(b.pop.bar.entry)
	before := b.pop.bar.entry.Text
	pressSpace(win)
	if !e.IsPlaying() || b.pop.bar.entry.Text != before {
		t.Fatalf("Space in step entry: playing=%v text %q (was %q)", e.IsPlaying(), b.pop.bar.entry.Text, before)
	}
}

func TestBassMenuIsCompactAndUsesSoundingChord(t *testing.T) {
	m := bassMenu(theory.MustParseChord("G7"), engine.BassStep{}, func(engine.BassStep) {})
	if len(m.Items) > 6 {
		t.Fatalf("top level has %d rows, want a handful", len(m.Items))
	}
	deepest := 0
	for _, it := range m.Items {
		if it.ChildMenu != nil {
			deepest = max(deepest, len(it.ChildMenu.Items))
		}
	}
	if deepest > 14 {
		t.Fatalf("a submenu has %d rows", deepest)
	}
	var third *fyne.MenuItem
	for _, it := range menuLeaves(m) {
		if strings.HasPrefix(it.Label, "3rd — ") {
			third = it
		}
	}
	if third == nil || !strings.Contains(third.Label, "B on G7") {
		t.Fatalf("3rd hint: %+v", third)
	}

	// The picker asks for the chord of its own step, not bar 1's.
	_, e, _, _ := chordStepFixture(t)
	e.UpdatePattern(func(p *engine.Pattern) {
		p.ChordSteps[8] = engine.ChordStep{On: true, Length: 8}
		p.SetStepChord(1, 8, theory.MustParseChord("G7"))
	})
	g := newStepGrid(e, func() {})
	var pickers []*bassPicker
	collect(g.obj, &pickers)
	if got := pickers[9].chord().Symbol; got != "Dm9" {
		t.Fatalf("bar 1 step 10 hint chord %q, want the bar chord", got)
	}
	g.selectBar(1)
	if got := pickers[9].chord().Symbol; got != "G7" {
		t.Fatalf("bar 2 step 10 hint chord %q, want G7", got)
	}
	if got := pickers[3].chord().Symbol; got != "G13" {
		t.Fatalf("bar 2 step 4 hint chord %q, want the bar chord", got)
	}
}

func TestMultiChordScreenshots(t *testing.T) {
	dir := os.Getenv("FILOGEN_MULTICHORD_SHOTS")
	if dir == "" {
		t.Skip("set FILOGEN_MULTICHORD_SHOTS to a directory")
	}
	a := test.NewApp()
	defer a.Quit()
	noteNames.load()
	e := engine.New()
	e.UpdatePattern(func(p *engine.Pattern) {
		p.ChordSteps = [engine.StepsPerBar]engine.ChordStep{}
		p.ChordSteps[0] = engine.ChordStep{On: true, Length: 8}
		p.ChordSteps[8] = engine.ChordStep{On: true, Length: 4}
		p.ChordSteps[12] = engine.ChordStep{On: true, Length: 4}
		p.SetStepChordAllBars(8, theory.MustParseChord("G7"))
		p.SetStepChordAllBars(12, theory.MustParseChord("Cmaj7/E"))
		p.Bass = [engine.StepsPerBar]engine.BassStep{}
		p.Bass[0] = engine.BassStep{On: true, Degree: 3}
		p.Bass[4] = engine.BassStep{On: true, Degree: 5}
		p.Bass[8] = engine.BassStep{On: true, Degree: 3}
		p.Bass[12] = engine.BassStep{On: true, Degree: 7, Semitone: -12}
	})
	g := newStepGrid(e, func() {})
	w := test.NewWindow(g.obj)
	defer w.Close()
	w.Resize(fyne.NewSize(1000, 300))
	save := func(name string) {
		f, err := os.Create(dir + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		_ = png.Encode(f, w.Canvas().Capture())
	}
	save("ui-multichord.png")
	var btns []*chordStepButton
	collect(g.obj, &btns)
	test.Tap(btns[8])
	save("ui-multichord-popup.png")
	w.Canvas().Overlays().Remove(w.Canvas().Overlays().Top())
	var pickers []*bassPicker
	collect(g.obj, &pickers)
	test.Tap(pickers[9])
	w.Resize(fyne.NewSize(1000, 380))
	save("ui-bass-picker-top.png")
	// Hover "Chord tones" to open its submenu.
	test.MoveMouse(w.Canvas(), fyne.NewPos(700, 165))
	save("ui-bass-picker2.png")
}
