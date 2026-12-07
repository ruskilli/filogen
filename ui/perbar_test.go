package ui

import (
	"image/png"
	"os"
	"strconv"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
	"github.com/ruskilli/filogen/ui/widgets"
)

// perBarFixture is the chord step grid over "Cmaj7 | Dm7 G7 | Em7 | Am7":
// steps 1 and 9 are chord steps and G7 is on step 9 of bar 2 only.
func perBarFixture(t *testing.T) (fyne.Window, *engine.Engine, *stepGrid) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	noteNames.load()
	e := engine.New()
	e.UpdatePattern(func(p *engine.Pattern) {
		p.Progression = [engine.BarsPerLoop]theory.Chord{
			theory.MustParseChord("Cmaj7"), theory.MustParseChord("Dm7"), theory.MustParseChord("Em7"), theory.MustParseChord("Am7")}
		p.ChordSteps = [engine.StepsPerBar]engine.ChordStep{}
		p.StepChords = [engine.BarsPerLoop][engine.StepsPerBar]theory.Chord{}
		p.ChordSteps[0] = engine.ChordStep{On: true, Length: 8}
		p.ChordSteps[8] = engine.ChordStep{On: true, Length: 8}
		p.SetStepChord(1, 8, theory.MustParseChord("G7"))
		p.Bass = [engine.StepsPerBar]engine.BassStep{}
		p.Bass[0] = engine.BassStep{On: true, Degree: 3}
		p.Bass[3] = engine.BassStep{On: true, Degree: 5}
		p.Bass[8] = engine.BassStep{On: true, Degree: 3}
		p.Bass[11] = engine.BassStep{On: true, Degree: 5}
	})
	g := newStepGrid(e, func() {})
	win := test.NewWindow(g.obj)
	t.Cleanup(win.Close)
	win.Resize(fyne.NewSize(1000, 380))
	return win, e, g
}

func TestBarSelectorSwitchesTheShownChords(t *testing.T) {
	_, _, g := perBarFixture(t)
	if g.chordBtn[8].Text != "8" {
		t.Fatalf("bar 1 step 9 caption %q, want the plain hold", g.chordBtn[8].Text)
	}
	test.Tap(g.barBtns[1])
	if g.shownBar() != 1 || g.chordBtn[8].Text != "G7\n8" {
		t.Fatalf("bar 2: shown %d, step 9 caption %q", g.shownBar(), g.chordBtn[8].Text)
	}
	if !g.barBtns[1].Selected() || g.barBtns[0].Selected() {
		t.Fatal("the selected bar is not highlighted")
	}
	test.Tap(g.barBtns[2])
	if g.chordBtn[8].Text != "8" {
		t.Fatalf("bar 3 step 9 caption %q", g.chordBtn[8].Text)
	}
}

func TestPopupEditsOnlyTheSelectedBar(t *testing.T) {
	win, e, g := perBarFixture(t)
	test.Tap(g.barBtns[2])
	b := g.chordBtn[4]
	test.Tap(b)
	if len(win.Canvas().Overlays().List()) == 0 {
		t.Fatal("tap should open the step popup")
	}
	pickChord(b.pop.bar, 11, "m7b5") // Bm7b5 on step 5, which is off: it switches on
	p := e.Pattern()
	for bar := 0; bar < engine.BarsPerLoop; bar++ {
		got := p.StepChords[bar][4].Symbol
		if (bar == 2) != (got != "") {
			t.Fatalf("bar %d step 5 chord %q: only bar 3 was edited", bar+1, got)
		}
	}
	if p.StepChords[2][4].Symbol != "Bm7b5" || !p.ChordSteps[4].On {
		t.Fatalf("step 5 in bar 3: %+v %q", p.ChordSteps[4], p.StepChords[2][4].Symbol)
	}
	if p.StepChords[1][8].Symbol != "G7" {
		t.Fatal("the G7 of bar 2 was disturbed")
	}
	if b.Text != "Bm7b5\n4" {
		t.Fatalf("caption %q", b.Text)
	}
	// Back to bar 1: the cell has no own chord there.
	test.Tap(g.barBtns[0])
	if g.chordBtn[4].Text != "4" {
		t.Fatalf("bar 1 caption %q", g.chordBtn[4].Text)
	}
	// "Use the bar's chord" in bar 3 clears only bar 3.
	test.Tap(g.barBtns[2])
	b.pop.sync()
	var use *widgets.Button
	findButton(b.pop.content, "Use the bar's chord", &use)
	test.Tap(use)
	if hasOwnChord(e.Pattern(), 4) {
		t.Fatal("not cleared")
	}
	if e.Pattern().StepChords[1][8].Symbol != "G7" {
		t.Fatal("clearing bar 3 removed the G7 of bar 2")
	}
}

func TestCopyToAllBarsAndClearBar(t *testing.T) {
	_, e, g := perBarFixture(t)
	test.Tap(g.barBtns[1])
	b := g.chordBtn[8]
	test.Tap(b)
	var copyAll *widgets.Button
	findButton(b.pop.content, "Copy to all bars", &copyAll)
	if copyAll == nil {
		t.Fatal("Copy to all bars missing")
	}
	test.Tap(copyAll)
	p := e.Pattern()
	for bar := 0; bar < engine.BarsPerLoop; bar++ {
		if p.StepChords[bar][8].Symbol != "G7" {
			t.Fatalf("bar %d step 9 = %q after copy", bar+1, p.StepChords[bar][8].Symbol)
		}
	}
	// Clear bar 3 only, from the step popup.
	test.Tap(g.barBtns[2])
	test.Tap(b)
	var clear *widgets.Button
	findButton(b.pop.content, "Clear this bar's chords", &clear)
	if clear == nil {
		t.Fatal("Clear this bar's chords missing from the popup")
	}
	test.Tap(clear)
	p = e.Pattern()
	for bar, want := range []string{"G7", "G7", "", "G7"} {
		if got := p.StepChords[bar][8].Symbol; got != want {
			t.Fatalf("after clearing bar 3: bar %d step 9 = %q, want %q", bar+1, got, want)
		}
	}
	if !p.ChordSteps[8].On {
		t.Fatal("clearing a bar must keep the rhythm")
	}
	// Right-click on chip 4 clears bar 4 only.
	test.TapSecondary(g.barBtns[3])
	p = e.Pattern()
	for bar, want := range []string{"G7", "G7", "", ""} {
		if got := p.StepChords[bar][8].Symbol; got != want {
			t.Fatalf("after chip right-click on bar 4: bar %d step 9 = %q, want %q", bar+1, got, want)
		}
	}
	if g.chordBtn[8].Text != "8" {
		t.Fatalf("caption %q after clearing", g.chordBtn[8].Text)
	}
}

func TestFollowsThePlayingBarUntilPicked(t *testing.T) {
	_, _, g := perBarFixture(t)
	g.followBar(1)
	if g.shownBar() != 1 || g.chordBtn[8].Text != "G7\n8" {
		t.Fatalf("not following: bar %d", g.shownBar())
	}
	g.followBar(2)
	if g.shownBar() != 2 {
		t.Fatalf("bar %d, want 3", g.shownBar())
	}
	test.Tap(g.barBtns[0]) // picking pins the view
	g.followBar(3)
	if g.shownBar() != 0 {
		t.Fatalf("followed although a bar was picked: %d", g.shownBar())
	}
	g.followBar(-1) // stopping ends the pick
	g.followBar(3)
	if g.shownBar() != 3 {
		t.Fatalf("bar %d, want 4 after stop", g.shownBar())
	}
}

func TestBassHintsUseTheSelectedBarsSoundingChord(t *testing.T) {
	_, _, g := perBarFixture(t)
	var pickers []*bassPicker
	collect(g.obj, &pickers)
	test.Tap(g.barBtns[1])
	if got := pickers[9].chord().Symbol; got != "G7" {
		t.Fatalf("bar 2 step 10: %q", got)
	}
	if got := pickers[3].chord().Symbol; got != "Dm7" {
		t.Fatalf("bar 2 step 4: %q", got)
	}
	test.Tap(g.barBtns[3])
	if got := pickers[9].chord().Symbol; got != "Am7" {
		t.Fatalf("bar 4 step 10: %q", got)
	}
}

func TestSpaceStillTogglesPlayAfterPickingABar(t *testing.T) {
	win, e, play := newSpaceFixture(t)
	var chips []*widgets.BarChip
	collect(win.Content(), &chips)
	var bar2 *widgets.BarChip
	if len(chips) == engine.BarsPerLoop {
		bar2 = chips[1]
	}
	if bar2 == nil {
		t.Fatal("bar selector missing")
	}
	test.Tap(bar2)
	win.Canvas().Unfocus()
	pressSpace(win)
	if !e.IsPlaying() || play.Text != stopLabel {
		t.Fatalf("Space after picking a bar: playing=%v label=%q", e.IsPlaying(), play.Text)
	}
	pressSpace(win)
}

func TestPerBarScreenshot(t *testing.T) {
	dir := os.Getenv("FILOGEN_PERBAR_SHOTS")
	if dir == "" {
		t.Skip("set FILOGEN_PERBAR_SHOTS to a directory")
	}
	win, _, g := perBarFixture(t)
	win.Resize(fyne.NewSize(1000, 560))
	test.Tap(g.barBtns[1])
	test.Tap(g.chordBtn[8])
	f, err := os.Create(dir + "/ui-barchips.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, win.Canvas().Capture()); err != nil {
		t.Fatal(err)
	}
}

func TestHeaderRowAlignsWithChannelRows(t *testing.T) {
	_, _, g := perBarFixture(t)
	var heads []*widget.Label
	collect(g.header, &heads)
	var nums []*widget.Label
	for _, l := range heads {
		if _, err := strconv.Atoi(l.Text); err == nil {
			nums = append(nums, l)
		}
	}
	var bass []*bassPicker
	collect(g.obj, &bass)
	var chords []*chordStepButton
	collect(g.obj, &chords)
	if len(nums) != engine.StepsPerBar || len(bass) != engine.StepsPerBar || len(chords) != engine.StepsPerBar {
		t.Fatalf("columns: %d header, %d bass, %d chord", len(nums), len(bass), len(chords))
	}
	d := fyne.CurrentApp().Driver()
	for i := range nums {
		hx, hw := d.AbsolutePositionForObject(nums[i]).X, nums[i].Size().Width
		bx, bw := d.AbsolutePositionForObject(bass[i]).X, bass[i].Size().Width
		cx, cw := d.AbsolutePositionForObject(chords[i]).X, chords[i].Size().Width
		if absf(hx-bx) > 0.5 || absf(hx-cx) > 0.5 || absf(hw-bw) > 0.5 || absf(hw-cw) > 0.5 {
			t.Fatalf("step %d: header x=%v w=%v, bass x=%v w=%v, chord x=%v w=%v", i+1, hx, hw, bx, bw, cx, cw)
		}
	}
	// The chips fit inside the strip area, left of step 1, at header height.
	first := d.AbsolutePositionForObject(nums[0]).X
	for i, c := range g.barBtns {
		x := d.AbsolutePositionForObject(c).X
		if x < 0 || x+c.Size().Width > first+0.5 {
			t.Fatalf("chip %d spans %v..%v, step 1 starts at %v", i+1, x, x+c.Size().Width, first)
		}
		if h := c.Size().Height; absf(h-nums[0].Size().Height) > 0.5 {
			t.Fatalf("chip %d height %v, header cell %v", i+1, h, nums[0].Size().Height)
		}
	}
}

func absf(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

func TestProgressionHighlightsTheShownBar(t *testing.T) {
	_, e, g := perBarFixture(t)
	pr := newProgression(e, func() {})
	g.onBar = pr.highlight
	test.Tap(g.barBtns[2])
	for i, r := range pr.hl {
		if (i == 2) != (r.FillColor == widgets.ColAccentSoft) {
			t.Fatalf("bar %d highlight %v", i+1, r.FillColor)
		}
	}
}
