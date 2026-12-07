package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/songs"
	"github.com/ruskilli/filogen/theory"
)

// mainMenu owns the window's main menu (File, Edit, View, Transport) and the keyboard
// shortcuts that mirror it. Space is not a shortcut here: it stays the
// canvas-level play toggle (see space.go).
type mainMenu struct {
	win     fyne.Window
	e       *engine.Engine
	file    *songFile
	trLabel *widget.Label // "Tr +2"; hidden at 0
	menu    *fyne.MainMenu
	noteSet map[theory.Accidentals]*fyne.MenuItem
	// Transport menu: checkable items, refreshed by refreshTransport.
	fadeInItems, fadeOutItems map[float64]*fyne.MenuItem
	countIn                   *fyne.MenuItem
	visItem                   *fyne.MenuItem // View > Show visuals
}

func newTransposeLabel() *widget.Label {
	l := widget.NewLabel("")
	l.Hide()
	return l
}

// installMainMenu builds the menu, sets it on win and registers shortcuts.
func installMainMenu(win fyne.Window, e *engine.Engine, file *songFile, tr *widget.Label) *mainMenu {
	m := &mainMenu{win: win, e: e, file: file, trLabel: tr, noteSet: map[theory.Accidentals]*fyne.MenuItem{},
		fadeInItems: map[float64]*fyne.MenuItem{}, fadeOutItems: map[float64]*fyne.MenuItem{}}
	m.menu = m.build()
	win.SetMainMenu(m.menu)
	m.refreshTranspose()
	noteNames.onChange(m.refreshNoteChecks)
	m.refreshNoteChecks()
	m.refreshTransport()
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
	examples := fyne.NewMenuItem("Examples", nil)
	var exItems []*fyne.MenuItem
	for _, ex := range songs.List() {
		name := ex.Name
		exItems = append(exItems, fyne.NewMenuItem(ex.Title, func() { f.example(name) }))
	}
	examples.ChildMenu = fyne.NewMenu("", exItems...)
	fileMenu := fyne.NewMenu("File",
		m.item("New", f.newSong, fyne.KeyN, ctrl),
		m.item("Open…", f.open, fyne.KeyO, ctrl),
		examples,
		fyne.NewMenuItemSeparator(),
		m.item("Save", f.save, fyne.KeyS, ctrl),
		m.item("Save As…", f.saveAs, fyne.KeyS, ctrl|fyne.KeyModifierShift),
		fyne.NewMenuItemSeparator(),
		m.item("Song info…", f.showSongInfo, fyne.KeyI, ctrl),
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
	editMenu := fyne.NewMenu("Edit", tr, fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Default author…", func() { showDefaultAuthor(m.win) }))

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

	return fyne.NewMainMenu(fileMenu, editMenu, viewMenu, m.buildTransport(), m.buildHelp())
}

// buildTransport makes the Transport menu: fade lengths (stored in
// preferences, used by the Fade button and Shift+Space) and the count-in.
func (m *mainMenu) buildTransport() *fyne.Menu {
	lengths := func(title, key string, items map[float64]*fyne.MenuItem) *fyne.MenuItem {
		parent := fyne.NewMenuItem(title, nil)
		var kids []*fyne.MenuItem
		for _, sec := range fadePresets {
			sec := sec
			it := fyne.NewMenuItem(fmt.Sprintf("%g s", sec), func() {
				setFadeSeconds(key, sec)
				m.refreshTransport()
			})
			items[sec] = it
			kids = append(kids, it)
		}
		parent.ChildMenu = fyne.NewMenu("", kids...)
		return parent
	}
	m.countIn = fyne.NewMenuItem("Count-in", func() {
		on := !m.e.Params().Metronome.CountIn
		m.e.UpdateParams(func(p *engine.Params) { p.Metronome.CountIn = on })
		m.refreshTransport()
	})
	return fyne.NewMenu("Transport",
		lengths("Fade in length", fadeInKey, m.fadeInItems),
		lengths("Fade out length", fadeOutKey, m.fadeOutItems),
		fyne.NewMenuItemSeparator(),
		m.countIn,
	)
}

// refreshTransport ticks the current fade lengths and the count-in state.
func (m *mainMenu) refreshTransport() {
	in, out := fadeInSeconds(), fadeOutSeconds()
	for sec, it := range m.fadeInItems {
		it.Checked = sec == in
	}
	for sec, it := range m.fadeOutItems {
		it.Checked = sec == out
	}
	m.countIn.Checked = m.e.Params().Metronome.CountIn
	m.menu.Refresh()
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

// appVersion is shown in Help -> About; set by the binary via SetVersion.
var appVersion = "dev"

// SetVersion sets the version string shown in Help -> About filogen.
func SetVersion(v string) { appVersion = v }

// buildHelp makes the Help menu with the About dialog.
func (m *mainMenu) buildHelp() *fyne.Menu {
	return fyne.NewMenu("Help", fyne.NewMenuItem("About filogen", func() { showAbout(m.win) }))
}

func showAbout(win fyne.Window) {
	dialog.ShowInformation("About filogen",
		"filogen "+appVersion+"\nA small lo-fi background-music generator.\n\n"+
			"Licensed under the MIT License.\n"+
			"MP3 export uses shine-mp3 (LGPL-2.0); see THIRD_PARTY.md.", win)
}
