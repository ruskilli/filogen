package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

func newSpaceFixture(t *testing.T) (fyne.Window, *engine.Engine, *widgets.Button) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("t")
	e := engine.New()
	content, stop := Build(win, e)
	t.Cleanup(stop)
	t.Cleanup(e.Stop)
	win.SetContent(content)
	win.Resize(win.Content().MinSize())
	var play *widgets.Button
	findButton(content, playLabel, &play)
	if play == nil {
		t.Fatal("Play button not found")
	}
	return win, e, play
}

// pressSpace mimics the driver: the focused widget gets the key and the
// character, otherwise the canvas handler does.
func pressSpace(win fyne.Window) {
	key := &fyne.KeyEvent{Name: fyne.KeySpace}
	if f := win.Canvas().Focused(); f != nil {
		f.TypedKey(key)
		f.TypedRune(' ')
		return
	}
	win.Canvas().OnTypedKey()(key)
}

func TestSpaceTogglesPlayUnfocused(t *testing.T) {
	win, e, play := newSpaceFixture(t)
	pressSpace(win)
	if !e.IsPlaying() || play.Text != stopLabel {
		t.Fatalf("after Space: playing=%v label=%q", e.IsPlaying(), play.Text)
	}
	pressSpace(win)
	if e.IsPlaying() || play.Text != playLabel {
		t.Fatalf("after second Space: playing=%v label=%q", e.IsPlaying(), play.Text)
	}
}

func TestSpaceTogglesPlayFromChordEntry(t *testing.T) {
	win, e, play := newSpaceFixture(t)
	var entries []*widgets.ChordEntry
	collect(win.Content(), &entries)
	entry := entries[0]
	entry.Show() // the entry is hidden until the bar's edit button is used
	before := entry.Text
	win.Canvas().Focus(entry)
	if win.Canvas().Focused() != fyne.Focusable(entry) {
		t.Fatal("chord entry should keep focus")
	}
	pressSpace(win)
	if !e.IsPlaying() || play.Text != stopLabel {
		t.Fatalf("Space in entry: playing=%v label=%q", e.IsPlaying(), play.Text)
	}
	if entry.Text != before {
		t.Fatalf("entry text changed to %q from %q", entry.Text, before)
	}
}

func TestSpaceAfterTappingCheckDoesNotRetoggleIt(t *testing.T) {
	win, e, _ := newSpaceFixture(t)
	var checks []*widgets.Check
	collect(win.Content(), &checks)
	var step *widgets.Check
	for _, c := range checks {
		if c.Text == "" {
			step = c
			break
		}
	}
	if step == nil {
		t.Fatal("step checkbox not found")
	}
	before := step.Checked
	test.Tap(step)
	if step.Checked == before {
		t.Fatal("tap should toggle the checkbox")
	}
	toggled := step.Checked
	if win.Canvas().Focused() != nil {
		t.Fatal("check must not keep focus after a tap")
	}
	pressSpace(win)
	if !e.IsPlaying() {
		t.Fatal("Space should start playback")
	}
	if step.Checked != toggled {
		t.Fatal("Space must not re-toggle the tapped checkbox")
	}
}
