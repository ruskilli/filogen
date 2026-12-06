package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
)

// mainMenu owns the window's main menu (File, Edit, View) and the keyboard
// shortcuts that mirror it. Space is not a shortcut here: it stays the
// canvas-level play toggle (see space.go).
type mainMenu struct {
	win     fyne.Window
	e       *engine.Engine
	file    *songFile
	trLabel *widget.Label // "Tr +2"; hidden at 0
	menu    *fyne.MainMenu
	noteSet map[theory.Accidentals]*fyne.MenuItem
	visItem *fyne.MenuItem // View > Show visuals
}

func newTransposeLabel() *widget.Label {
	l := widget.NewLabel("")
	l.Hide()
	return l
}

// installMainMenu builds the menu, sets it on win and registers shortcuts.
func installMainMenu(win fyne.Window, e *engine.Engine, file *songFile, tr *widget.Label) *mainMenu {
	m := &mainMenu{win: win, e: e, file: file, trLabel: tr, noteSet: map[theory.Accidentals]*fyne.MenuItem{}}
	m.menu = m.build()
	win.SetMainMenu(m.menu)
	m.refreshTranspose()
	noteNames.onChange(m.refreshNoteChecks)
	m.refreshNoteChecks()
	showVisuals.onChange(m.refreshVisuals)
	m.refreshVisuals()
	return m
}

const ctrl = fyne.KeyModifierControl

// item makes a menu item; a non-empty key also registers shortcut key+mod
// on the canvas and shows it next to the item.
func (m *mainMenu) item(label string, action func(), key fyne.KeyName, mod fyne.KeyModifier) *fyne.MenuItem {
	it := fyne.NewMenuItem(label, action)
	if key != "" {
		sc := &desktop.CustomShortcut{KeyName: key, Modifier: mod}
		it.Shortcut = sc
		m.win.Canvas().AddShortcut(sc, func(fyne.Shortcut) { action() })
	}
	return it
}

func (m *mainMenu) build() *fyne.MainMenu {
	f := m.file
	fileMenu := fyne.NewMenu("File",
		m.item("New", f.newSong, fyne.KeyN, ctrl),
		m.item("Open…", f.open, fyne.KeyO, ctrl),
		fyne.NewMenuItemSeparator(),
		m.item("Save", f.save, fyne.KeyS, ctrl),
		m.item("Save As…", f.saveAs, fyne.KeyS, ctrl|fyne.KeyModifierShift),
		fyne.NewMenuItemSeparator(),
		m.item("Export…", func() { showExport(m.win, m.e) }, fyne.KeyE, ctrl),
	)

	tr := fyne.NewMenuItem("Transpose", nil)
	tr.ChildMenu = fyne.NewMenu("",
		m.item("Up 1 semitone", func() { m.transposeBy(1) }, fyne.KeyUp, ctrl),
		m.item("Down 1 semitone", func() { m.transposeBy(-1) }, fyne.KeyDown, ctrl),
		m.item("Up 1 octave", func() { m.transposeBy(12) }, fyne.KeyUp, ctrl|fyne.KeyModifierShift),
		m.item("Down 1 octave", func() { m.transposeBy(-12) }, fyne.KeyDown, ctrl|fyne.KeyModifierShift),
		fyne.NewMenuItemSeparator(),
		m.item("Reset transpose", func() { m.setTranspose(0) }, fyne.Key0, ctrl),
	)
	editMenu := fyne.NewMenu("Edit", tr)

	names := fyne.NewMenuItem("Note names", nil)
	var items []*fyne.MenuItem
	for _, a := range []theory.Accidentals{theory.Sharps, theory.Flats, theory.Both} {
		a := a
		it := fyne.NewMenuItem(map[theory.Accidentals]string{theory.Sharps: "Sharps (C#)", theory.Flats: "Flats (Db)", theory.Both: "Both (C#/Db)"}[a],
			func() { noteNames.set(a) })
		m.noteSet[a] = it
		items = append(items, it)
	}
	names.ChildMenu = fyne.NewMenu("", items...)
	m.visItem = fyne.NewMenuItem("Show visuals", func() { showVisuals.set(!showVisuals.shown) })
	viewMenu := fyne.NewMenu("View", names, m.visItem)

	return fyne.NewMainMenu(fileMenu, editMenu, viewMenu)
}

// transposeBy shifts the key by d semitones, clamped to -12..12.
func (m *mainMenu) transposeBy(d int) { m.setTranspose(m.e.Song().Transpose + d) }

func (m *mainMenu) setTranspose(v int) {
	v = max(-12, min(12, v))
	if err := m.e.UpdateSong(func(s *engine.Song) { s.Transpose = v }); err != nil {
		m.file.showErr(err)
		return
	}
	m.refreshTranspose()
	m.file.updateTitle()
}

// refreshTranspose shows "Tr +2" only while the transpose is non-zero.
func (m *mainMenu) refreshTranspose() {
	if t := m.e.Song().Transpose; t != 0 {
		m.trLabel.SetText(fmt.Sprintf("Tr %+d", t))
		m.trLabel.Show()
	} else {
		m.trLabel.Hide()
	}
}

// refreshNoteChecks ticks the item of the current note-name style.
func (m *mainMenu) refreshNoteChecks() {
	for a, it := range m.noteSet {
		it.Checked = a == noteNames.mode
	}
	m.menu.Refresh()
}

// refreshVisuals ticks "Show visuals" while the visuals pane is expanded.
func (m *mainMenu) refreshVisuals() {
	m.visItem.Checked = showVisuals.shown
	m.menu.Refresh()
}
