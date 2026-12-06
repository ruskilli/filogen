package ui

import (
	"fyne.io/fyne/v2"

	"github.com/ruskilli/filogen/theory"
)

// noteNamesKey is the Fyne preference holding "sharps", "flats" or "both".
const noteNamesKey = "noteNames"

// noteStyle is the shared sharps/flats/both note-name setting. It lives in
// Fyne preferences and relabels the chord dropdowns live. Fyne widgets are
// only touched from the UI goroutine, so it needs no locking.
type noteStyle struct {
	mode      theory.Accidentals
	listeners []func()
}

var noteNames = &noteStyle{}

// load reads the preference (default Both) and drops old listeners; build
// calls it before creating widgets.
func (n *noteStyle) load() {
	n.listeners = nil
	n.mode, _ = theory.ParseAccidentals(fyne.CurrentApp().Preferences().String(noteNamesKey))
}

// set stores the mode in preferences and notifies listeners.
func (n *noteStyle) set(a theory.Accidentals) {
	n.mode = a
	fyne.CurrentApp().Preferences().SetString(noteNamesKey, a.String())
	for _, fn := range n.listeners {
		fn()
	}
}

func (n *noteStyle) onChange(fn func()) { n.listeners = append(n.listeners, fn) }
