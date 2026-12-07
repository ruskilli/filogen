package ui

import (
	"fyne.io/fyne/v2"
)

// Space bar handling.
//
// Fyne only delivers a key press to the canvas-level handler
// (Canvas.SetOnTypedKey) when nothing is focused; otherwise it goes to the
// focused widget (a Check or Button activates on Space, an Entry types it).
// To make Space always toggle playback the focus-releasing widgets in
// ui/widgets hand focus straight
// back to the canvas when they gain it (clicks still work, they just do not
// leave a focus that would swallow Space), and widgets.ChordEntry, the one widget that
// legitimately keeps focus, forwards Space to the toggle instead of typing it.

// installSpaceToggle makes Space call toggle whenever nothing is focused.
func installSpaceToggle(c fyne.Canvas, toggle func()) {
	c.SetOnTypedKey(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeySpace {
			toggle()
		}
	})
}
