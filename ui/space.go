package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// Space bar handling.
//
// Fyne only delivers a key press to the canvas-level handler
// (Canvas.SetOnTypedKey) when nothing is focused; otherwise it goes to the
// focused widget (a Check or Button activates on Space, an Entry types it).
// To make Space always toggle playback the widgets below hand focus straight
// back to the canvas when they gain it (clicks still work, they just do not
// leave a focus that would swallow Space), and chordEntry, the one widget that
// legitimately keeps focus, forwards Space to the toggle instead of typing it.

// releaseFocus clears the canvas focus that obj has just been given.
func releaseFocus(obj fyne.CanvasObject) {
	if c := fyne.CurrentApp().Driver().CanvasForObject(obj); c != nil {
		c.Unfocus()
	}
}

// installSpaceToggle makes Space call toggle whenever nothing is focused.
func installSpaceToggle(c fyne.Canvas, toggle func()) {
	c.SetOnTypedKey(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeySpace {
			toggle()
		}
	})
}

type plainButton struct{ widget.Button }

func newButton(text string, tapped func()) *plainButton {
	b := &plainButton{}
	b.Text = text
	b.OnTapped = tapped
	b.ExtendBaseWidget(b)
	return b
}

// FocusGained implements fyne.Focusable.
func (b *plainButton) FocusGained() { releaseFocus(b) }

type plainCheck struct{ widget.Check }

func newCheck(label string, changed func(bool)) *plainCheck {
	c := &plainCheck{}
	c.Text = label
	c.OnChanged = changed
	c.ExtendBaseWidget(c)
	return c
}

// FocusGained implements fyne.Focusable.
func (c *plainCheck) FocusGained() { releaseFocus(c) }

type plainSlider struct{ widget.Slider }

func newSlider(min, max float64) *plainSlider {
	s := &plainSlider{}
	s.Min, s.Max, s.Step, s.Orientation = min, max, 1, widget.Horizontal
	s.ExtendBaseWidget(s)
	return s
}

// FocusGained implements fyne.Focusable.
func (s *plainSlider) FocusGained() { releaseFocus(s) }

type plainSelect struct{ widget.Select }

func newSelect(options []string, changed func(string)) *plainSelect {
	s := &plainSelect{}
	s.Options = options
	s.OnChanged = changed
	s.PlaceHolder = "(Select one)"
	s.ExtendBaseWidget(s)
	return s
}

// FocusGained implements fyne.Focusable.
func (s *plainSelect) FocusGained() { releaseFocus(s) }

// chordEntry is a SelectEntry that never types a space (chord symbols have
// none) and instead forwards Space to toggle.
type chordEntry struct {
	widget.SelectEntry
	toggle func()
}

func newChordEntry(options []string, toggle func()) *chordEntry {
	s := &chordEntry{toggle: toggle}
	s.ExtendBaseWidget(s)
	s.Wrapping = fyne.TextWrap(fyne.TextTruncateClip)
	s.SetOptions(options)
	return s
}

// TypedRune implements fyne.Focusable.
func (s *chordEntry) TypedRune(r rune) {
	if r != ' ' {
		s.SelectEntry.TypedRune(r)
	}
}

// TypedKey implements fyne.Focusable.
func (s *chordEntry) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeySpace {
		s.toggle()
		return
	}
	s.SelectEntry.TypedKey(k)
}
