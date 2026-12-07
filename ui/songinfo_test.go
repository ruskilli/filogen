package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
)

func songInfoItem(t *testing.T, win fyne.Window) *fyne.MenuItem {
	t.Helper()
	for _, it := range win.MainMenu().Items[0].Items {
		if it.Label == "Song info…" {
			if sc, _ := it.Shortcut.(*desktop.CustomShortcut); sc == nil || sc.KeyName != fyne.KeyI || sc.Modifier != ctrl {
				t.Fatalf("Song info shortcut = %v", it.Shortcut)
			}
			return it
		}
	}
	t.Fatal("File has no Song info…")
	return nil
}

func overlayEntries(win fyne.Window) []*widget.Entry {
	var es []*widget.Entry
	if top := win.Canvas().Overlays().Top(); top != nil {
		collect(top, &es)
	}
	return es
}

func overlayButton(win fyne.Window, text string) *widget.Button {
	var bs []*widget.Button
	collect(win.Canvas().Overlays().Top(), &bs)
	for _, b := range bs {
		if b.Text == text {
			return b
		}
	}
	return nil
}

func TestSongInfoDialogEditsSongAndMarksDirty(t *testing.T) {
	m, file, e, win := newMenuFixture(t)
	win.Resize(fyne.NewSize(900, 700))
	win.SetContent(widget.NewLabel("x"))
	if file.dirty() {
		t.Fatal("fresh song is dirty")
	}
	songInfoItem(t, win).Action()
	es := overlayEntries(win)
	if len(es) != 5 {
		t.Fatalf("dialog has %d entries, want 5 (title, author, description, license, tags)", len(es))
	}
	if es[0].Text != e.Song().Title {
		t.Fatalf("title entry %q", es[0].Text)
	}
	es[0].SetText("  Rainy Day  ")
	es[1].SetText("Ada")
	es[2].SetText("first\nsecond")
	es[3].SetText("CC-BY-4.0")
	es[4].SetText("lofi, rain, lofi")
	test.Tap(overlayButton(win, "OK"))
	s := e.Song()
	if s.Title != "Rainy Day" || s.Author != "Ada" || s.Description != "first\nsecond" || s.License != "CC-BY-4.0" ||
		strings.Join(s.Tags, ",") != "lofi,rain" {
		t.Fatalf("song not edited: %q %q %q %q %v", s.Title, s.Author, s.Description, s.License, s.Tags)
	}
	if !file.dirty() {
		t.Fatal("editing the info must mark the song dirty")
	}
	if want := "filogen — Rainy Day •"; win.Title() != want {
		t.Fatalf("title %q, want %q", win.Title(), want)
	}
	if !s.Created.IsZero() || !s.Modified.IsZero() {
		t.Fatal("editing must not stamp timestamps")
	}
	_ = m

	// Cancel changes nothing.
	songInfoItem(t, win).Action()
	overlayEntries(win)[0].SetText("Other")
	test.Tap(overlayButton(win, "Cancel"))
	if e.Song().Title != "Rainy Day" {
		t.Fatal("Cancel changed the song")
	}
}

func TestSongInfoFormValidatesAndApplies(t *testing.T) {
	_, file, e, _ := newMenuFixture(t)
	si := newSongInfo(e.Song())
	si.title.SetText(strings.Repeat("x", engine.MaxTitleLen+1))
	if err := si.title.Validate(); err == nil {
		t.Fatal("over-long title accepted")
	}
	si.title.SetText(strings.Repeat("x", engine.MaxTitleLen))
	if err := si.title.Validate(); err != nil {
		t.Fatal(err)
	}
	si.description.SetText("a\tb")
	if err := si.description.Validate(); err == nil || strings.Contains(err.Error(), "engine:") {
		t.Fatalf("tab in description: %v", err)
	}
	si.description.SetText("a\nb")
	if err := si.description.Validate(); err != nil {
		t.Fatal(err)
	}
	si.tags.SetText("a,b,c")
	if err := si.tags.Validate(); err != nil {
		t.Fatal(err)
	}
	si.title.SetText("T")
	si.description.SetText("")
	if err := si.apply(e); err != nil {
		t.Fatal(err)
	}
	if !file.dirty() || e.Song().Title != "T" || len(e.Song().Tags) != 3 {
		t.Fatalf("apply: %+v", e.Song().Tags)
	}
	// Showing the stored time zone-free label for a never-saved song.
	if formatStamp(time.Time{}) != "not saved yet" {
		t.Fatal("stamp label")
	}
}

func TestWindowTitlePrefersSongTitle(t *testing.T) {
	_, file, e, win := newMenuFixture(t)
	set := func(title string) {
		if err := e.UpdateSong(func(s *engine.Song) { s.Title = title }); err != nil {
			t.Fatal(err)
		}
		file.saved = file.snapshot()
		file.updateTitle()
	}
	set("My Song")
	if win.Title() != "filogen — My Song" {
		t.Fatalf("untitled file: %q", win.Title())
	}
	if err := file.saveTo(filepath.Join(t.TempDir(), "my-song.filo")); err != nil {
		t.Fatal(err)
	}
	if win.Title() != "filogen — My Song (my-song.filo)" {
		t.Fatalf("saved: %q", win.Title())
	}
	if err := e.UpdateSong(func(s *engine.Song) { s.Author = "x" }); err != nil {
		t.Fatal(err)
	}
	file.updateTitle()
	if win.Title() != "filogen — My Song (my-song.filo) •" {
		t.Fatalf("dirty: %q", win.Title())
	}
	set("")
	if win.Title() != "filogen — my-song.filo" {
		t.Fatalf("no title: %q", win.Title())
	}
	set("Untitled")
	if win.Title() != "filogen — my-song.filo" {
		t.Fatalf("placeholder title: %q", win.Title())
	}
	set(strings.Repeat("long ", 30))
	if n := len([]rune(win.Title())); n > len("filogen — ")+maxTitleChars+len(" (my-song.filo)") {
		t.Fatalf("title not shortened (%d): %q", n, win.Title())
	}
}

func TestSaveStampsCreatedOnceAndModifiedEachTime(t *testing.T) {
	_, file, e, _ := newMenuFixture(t)
	t0 := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	nowFunc = func() time.Time { return t0 }
	t.Cleanup(func() { nowFunc = time.Now })
	path := filepath.Join(t.TempDir(), "s.filo")
	if s := e.Song(); !s.Created.IsZero() {
		t.Fatal("created before saving")
	}
	if err := file.saveTo(path); err != nil {
		t.Fatal(err)
	}
	s := e.Song()
	if !s.Created.Equal(t0) || !s.Modified.Equal(t0) || file.dirty() {
		t.Fatalf("first save: %v %v dirty=%v", s.Created, s.Modified, file.dirty())
	}
	nowFunc = func() time.Time { return t0.Add(time.Hour) }
	if err := file.saveTo(path); err != nil {
		t.Fatal(err)
	}
	s = e.Song()
	if !s.Created.Equal(t0) || !s.Modified.Equal(t0.Add(time.Hour)) {
		t.Fatalf("second save: %v %v", s.Created, s.Modified)
	}
	// Opening and re-reading does not change anything.
	if err := file.openFrom(path); err != nil {
		t.Fatal(err)
	}
	if s = e.Song(); !s.Created.Equal(t0) || !s.Modified.Equal(t0.Add(time.Hour)) || file.dirty() {
		t.Fatalf("after open: %v %v", s.Created, s.Modified)
	}
	// A failed save keeps the song as it was.
	nowFunc = func() time.Time { return t0.Add(2 * time.Hour) }
	if err := file.saveTo(filepath.Join(t.TempDir(), "no", "such", "dir.filo")); err == nil {
		t.Fatal("save into a missing directory succeeded")
	}
	if !e.Song().Modified.Equal(t0.Add(time.Hour)) {
		t.Fatal("failed save changed modified")
	}
}

func TestDefaultAuthorPrefillsNewAndFirstSave(t *testing.T) {
	_, file, e, _ := newMenuFixture(t)
	prefs := fyne.CurrentApp().Preferences()
	prefs.SetString(defaultAuthorKey, "")
	t.Cleanup(func() { prefs.SetString(defaultAuthorKey, "") })
	if err := file.reset(); err != nil {
		t.Fatal(err)
	}
	if e.Song().Author != "" {
		t.Fatal("author set without a default")
	}
	setDefaultAuthor("  Test Author ")
	if defaultAuthor() != "Test Author" {
		t.Fatalf("default author %q", defaultAuthor())
	}
	if err := file.reset(); err != nil {
		t.Fatal(err)
	}
	if e.Song().Author != "Test Author" || file.dirty() {
		t.Fatalf("new song author %q dirty=%v", e.Song().Author, file.dirty())
	}
	// An untitled song (an example, say) without author gets it when first saved.
	if err := file.openExample("default"); err != nil {
		t.Fatal(err)
	}
	if e.Song().Author != "" {
		t.Fatal("examples ship without an author")
	}
	path := filepath.Join(t.TempDir(), "a.filo")
	if err := file.saveTo(path); err != nil {
		t.Fatal(err)
	}
	if e.Song().Author != "Test Author" {
		t.Fatalf("first save author %q", e.Song().Author)
	}
	// Saved songs keep their author, even when empty.
	if err := e.UpdateSong(func(s *engine.Song) { s.Author = "" }); err != nil {
		t.Fatal(err)
	}
	if err := file.saveTo(path); err != nil {
		t.Fatal(err)
	}
	if e.Song().Author != "" {
		t.Fatal("author refilled on a later save")
	}
}

func TestDefaultAuthorDialogStoresPreference(t *testing.T) {
	_, _, _, win := newMenuFixture(t)
	prefs := fyne.CurrentApp().Preferences()
	t.Cleanup(func() { prefs.SetString(defaultAuthorKey, "") })
	var item *fyne.MenuItem
	for _, it := range win.MainMenu().Items[1].Items {
		if it.Label == "Default author…" {
			item = it
		}
	}
	if item == nil {
		t.Fatal("Edit has no Default author…")
	}
	item.Action()
	es := overlayEntries(win)
	if len(es) != 1 {
		t.Fatalf("%d entries", len(es))
	}
	es[0].SetText(" Someone ")
	test.Tap(overlayButton(win, "OK"))
	if got := prefs.String(defaultAuthorKey); got != "Someone" {
		t.Fatalf("preference %q", got)
	}
}

func TestSpaceTypesInSongInfoFieldsAndTogglesOtherwise(t *testing.T) {
	win, e, _ := newSpaceFixture(t)
	var item *fyne.MenuItem
	for _, it := range win.MainMenu().Items[0].Items {
		if it.Label == "Song info…" {
			item = it
		}
	}
	item.Action()
	es := overlayEntries(win)
	if len(es) < 5 {
		t.Fatalf("%d entries", len(es))
	}
	for i, en := range es {
		en.SetText("a")
		win.Canvas().Focus(en)
		pressSpace(win)
		if e.IsPlaying() {
			t.Fatalf("entry %d: Space started playback", i)
		}
	}
	// The entries took the space as a typed character (via TypedRune).
	for i, en := range es {
		en.SetText("")
		win.Canvas().Focus(en)
		en.TypedRune(' ')
		if en.Text != " " {
			t.Errorf("entry %d does not accept a space: %q", i, en.Text)
		}
	}
	win.Canvas().Unfocus()
	pressSpace(win)
	if !e.IsPlaying() {
		t.Fatal("Space should toggle play when no text field is focused")
	}
	e.Stop()
}
