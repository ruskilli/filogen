package ui

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/songs"
	"github.com/ruskilli/filogen/theory"
)

func newMenuFixture(t *testing.T) (*mainMenu, *songFile, *engine.Engine, fyne.Window) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("t")
	e := engine.New()
	noteNames.load()
	file := newSongFile(win, e)
	m := installMainMenu(win, e, file, newTransposeLabel())
	return m, file, e, win
}

func labels(items []*fyne.MenuItem) []string {
	var out []string
	for _, it := range items {
		if it.IsSeparator {
			out = append(out, "-")
		} else {
			out = append(out, it.Label)
		}
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMainMenuStructure(t *testing.T) {
	m, _, _, win := newMenuFixture(t)
	if win.MainMenu() != m.menu {
		t.Fatal("main menu not installed on the window")
	}
	if got := len(m.menu.Items); got != 5 {
		t.Fatalf("menus = %d", got)
	}
	if h := m.menu.Items[4]; h.Label != "Help" || !eq(labels(h.Items), []string{"About filogen"}) {
		t.Fatalf("Help = %q %v", h.Label, labels(h.Items))
	}
	file, edit, view := m.menu.Items[0], m.menu.Items[1], m.menu.Items[2]
	if file.Label != "File" || edit.Label != "Edit" || view.Label != "View" {
		t.Fatalf("menu labels %q %q %q", file.Label, edit.Label, view.Label)
	}
	if got, want := labels(file.Items), []string{"New", "Open…", "Examples", "-", "Save", "Save As…", "-", "Song info…", "Export…"}; !eq(got, want) {
		t.Fatalf("File = %v", got)
	}
	wantKeys := map[string]desktop.CustomShortcut{
		"New":        {KeyName: fyne.KeyN, Modifier: ctrl},
		"Open…":      {KeyName: fyne.KeyO, Modifier: ctrl},
		"Save":       {KeyName: fyne.KeyS, Modifier: ctrl},
		"Save As…":   {KeyName: fyne.KeyS, Modifier: ctrl | fyne.KeyModifierShift},
		"Export…":    {KeyName: fyne.KeyE, Modifier: ctrl},
		"Song info…": {KeyName: fyne.KeyI, Modifier: ctrl},
	}
	for _, it := range file.Items {
		if want, ok := wantKeys[it.Label]; ok {
			if sc, _ := it.Shortcut.(*desktop.CustomShortcut); sc == nil || *sc != want {
				t.Errorf("%s shortcut = %v, want %v", it.Label, it.Shortcut, want)
			}
		}
	}
	tr := edit.Items[0]
	if tr.Label != "Transpose" || tr.ChildMenu == nil {
		t.Fatalf("Edit = %v", labels(edit.Items))
	}
	if got, want := labels(tr.ChildMenu.Items), []string{"Up 1 semitone", "Down 1 semitone", "Up 1 octave", "Down 1 octave", "-", "Reset transpose"}; !eq(got, want) {
		t.Fatalf("Transpose = %v", got)
	}
	names := view.Items[0]
	if names.Label != "Note names" || names.ChildMenu == nil || len(names.ChildMenu.Items) != 3 {
		t.Fatalf("View = %v", labels(view.Items))
	}
	for _, it := range names.ChildMenu.Items {
		if want := it.Label == "Both (C#/Db)"; it.Checked != want {
			t.Errorf("%s checked = %v", it.Label, it.Checked)
		}
	}
}

func TestTransposeMenuActionsAndLabel(t *testing.T) {
	m, _, e, _ := newMenuFixture(t)
	items := m.menu.Items[1].Items[0].ChildMenu.Items
	run := func(label string) {
		for _, it := range items {
			if it.Label == label {
				it.Action()
				return
			}
		}
		t.Fatalf("no item %q", label)
	}
	if !m.trLabel.Hidden {
		t.Fatal("label should be hidden at 0")
	}
	run("Up 1 semitone")
	run("Up 1 semitone")
	if e.Song().Transpose != 2 || m.trLabel.Hidden || m.trLabel.Text != "Tr +2" {
		t.Fatalf("transpose %d label %q hidden %v", e.Song().Transpose, m.trLabel.Text, m.trLabel.Hidden)
	}
	run("Down 1 octave")
	run("Down 1 octave")
	if e.Song().Transpose != -12 || m.trLabel.Text != "Tr -12" {
		t.Fatalf("transpose %d label %q", e.Song().Transpose, m.trLabel.Text)
	}
	run("Reset transpose")
	if e.Song().Transpose != 0 || !m.trLabel.Hidden {
		t.Fatal("reset should zero the transpose and hide the label")
	}
}

func TestNoteNamesMenuSetsPreference(t *testing.T) {
	m, _, _, _ := newMenuFixture(t)
	items := m.menu.Items[2].Items[0].ChildMenu.Items
	for _, it := range items {
		if it.Label == "Flats (Db)" {
			it.Action()
		}
	}
	if noteNames.mode != theory.Flats || fyne.CurrentApp().Preferences().String(noteNamesKey) != "flats" {
		t.Fatalf("mode %v", noteNames.mode)
	}
	for _, it := range items {
		if want := it.Label == "Flats (Db)"; it.Checked != want {
			t.Errorf("%s checked = %v", it.Label, it.Checked)
		}
	}
	noteNames.set(theory.Both)
}

func TestSongFileSaveOpenRoundTripAndTitle(t *testing.T) {
	m, file, e, win := newMenuFixture(t)
	if win.Title() != "filogen — Dusty Boom-Bap" {
		t.Fatalf("title = %q", win.Title())
	}
	loaded := 0
	file.onLoaded = func() { loaded++ }

	m.setTranspose(5)
	if win.Title() != "filogen — Dusty Boom-Bap •" {
		t.Fatalf("dirty title = %q", win.Title())
	}
	path := filepath.Join(t.TempDir(), "mine.filo")
	if err := file.saveTo(path); err != nil {
		t.Fatal(err)
	}
	if win.Title() != "filogen — Dusty Boom-Bap (mine.filo)" || file.dirty() {
		t.Fatalf("saved title = %q dirty=%v", win.Title(), file.dirty())
	}
	if got := fyne.CurrentApp().Preferences().String(lastFolderKey); got != filepath.Dir(path) {
		t.Fatalf("last folder = %q", got)
	}

	if err := file.reset(); err != nil {
		t.Fatal(err)
	}
	if e.Song().Transpose != 0 || win.Title() != "filogen — Untitled" || loaded != 1 {
		t.Fatalf("after new: transpose %d title %q loaded %d", e.Song().Transpose, win.Title(), loaded)
	}
	if err := file.openFrom(path); err != nil {
		t.Fatal(err)
	}
	if e.Song().Transpose != 5 || win.Title() != "filogen — Dusty Boom-Bap (mine.filo)" || loaded != 2 {
		t.Fatalf("after open: transpose %d title %q loaded %d", e.Song().Transpose, win.Title(), loaded)
	}
	m.setTranspose(6)
	if win.Title() != "filogen — Dusty Boom-Bap (mine.filo) •" {
		t.Fatalf("edited title = %q", win.Title())
	}
	if err := file.openFrom(filepath.Join(t.TempDir(), "missing.filo")); err == nil {
		t.Fatal("opening a missing file should fail")
	}
}

func TestExamplesMenuListsAndLoadsUntitled(t *testing.T) {
	m, file, e, win := newMenuFixture(t)
	var ex *fyne.MenuItem
	for _, it := range m.menu.Items[0].Items {
		if it.Label == "Examples" {
			ex = it
		}
	}
	if ex == nil || ex.ChildMenu == nil {
		t.Fatal("File has no Examples submenu")
	}
	list := songs.List()
	if len(ex.ChildMenu.Items) != len(list) || len(list) == 0 {
		t.Fatalf("examples menu has %d items, want %d", len(ex.ChildMenu.Items), len(list))
	}
	for i, it := range ex.ChildMenu.Items {
		if it.Label != list[i].Title {
			t.Errorf("item %d = %q, want %q", i, it.Label, list[i].Title)
		}
	}
	// Start from a saved file so the example must clear the path.
	path := filepath.Join(t.TempDir(), "mine.filo")
	if err := file.saveTo(path); err != nil {
		t.Fatal(err)
	}
	for _, it := range ex.ChildMenu.Items {
		it.Action() // clean state: no confirm dialog
		if file.path != "" || file.dirty() || win.Title() != "filogen — "+it.Label {
			t.Fatalf("%s: path %q dirty %v title %q", it.Label, file.path, file.dirty(), win.Title())
		}
	}
	want := list[len(list)-1]
	data, _ := songs.Open(want.Name)
	s, _ := engine.UnmarshalFilo(data)
	if e.Song().Title != s.Title {
		t.Fatalf("song title %q, want %q", e.Song().Title, s.Title)
	}
	if err := file.openExample("nope"); err == nil {
		t.Fatal("unknown example should fail")
	}
}
