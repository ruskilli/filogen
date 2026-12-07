package widgets

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// ReleaseFocus clears the canvas focus that obj has just been given. Widgets
// call it from FocusGained so a click never leaves focus that would swallow
// Space.
func ReleaseFocus(obj fyne.CanvasObject) {
	if c := fyne.CurrentApp().Driver().CanvasForObject(obj); c != nil {
		c.Unfocus()
	}
}

// Button is a widget.Button that hands focus straight back to the canvas.
type Button struct{ widget.Button }

// NewButton returns a Button with the given label and tap callback.
func NewButton(text string, tapped func()) *Button {
	b := &Button{}
	b.Text = text
	b.OnTapped = tapped
	b.ExtendBaseWidget(b)
	return b
}

// FocusGained implements fyne.Focusable.
func (b *Button) FocusGained() { ReleaseFocus(b) }

// Check is a widget.Check that hands focus straight back to the canvas.
type Check struct{ widget.Check }

// NewCheck returns a Check with the given label and change callback.
func NewCheck(label string, changed func(bool)) *Check {
	c := &Check{}
	c.Text = label
	c.OnChanged = changed
	c.ExtendBaseWidget(c)
	return c
}

// FocusGained implements fyne.Focusable.
func (c *Check) FocusGained() { ReleaseFocus(c) }

// Slider is a horizontal widget.Slider that hands focus straight back to the
// canvas.
type Slider struct{ widget.Slider }

// NewSlider returns a horizontal Slider from min to max with step 1.
func NewSlider(min, max float64) *Slider {
	s := &Slider{}
	s.Min, s.Max, s.Step, s.Orientation = min, max, 1, widget.Horizontal
	s.ExtendBaseWidget(s)
	return s
}

// FocusGained implements fyne.Focusable.
func (s *Slider) FocusGained() { ReleaseFocus(s) }

// Select is a widget.Select that hands focus straight back to the canvas.
type Select struct{ widget.Select }

// NewSelect returns a Select with the given options and change callback.
func NewSelect(options []string, changed func(string)) *Select {
	s := &Select{}
	s.Options = options
	s.OnChanged = changed
	s.PlaceHolder = "(Select one)"
	s.ExtendBaseWidget(s)
	return s
}

// FocusGained implements fyne.Focusable.
func (s *Select) FocusGained() { ReleaseFocus(s) }

// ChordEntry is a SelectEntry that never types a space (chord symbols have
// none) and instead forwards Space to toggle. Unlike the other widgets it
// keeps focus, since it is a text entry.
type ChordEntry struct {
	widget.SelectEntry
	toggle func()
}

// NewChordEntry returns a ChordEntry offering options as completions; toggle
// is called when Space is pressed.
func NewChordEntry(options []string, toggle func()) *ChordEntry {
	s := &ChordEntry{toggle: toggle}
	s.ExtendBaseWidget(s)
	s.Wrapping = fyne.TextWrap(fyne.TextTruncateClip)
	s.SetOptions(options)
	return s
}

// TypedRune implements fyne.Focusable.
func (s *ChordEntry) TypedRune(r rune) {
	if r != ' ' {
		s.SelectEntry.TypedRune(r)
	}
}

// TypedKey implements fyne.Focusable.
func (s *ChordEntry) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeySpace {
		s.toggle()
		return
	}
	s.SelectEntry.TypedKey(k)
}
