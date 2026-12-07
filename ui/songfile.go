package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/songs"
)

const (
	filoExt       = ".filo"
	lastFolderKey = "lastFolder"
	appTitle      = "filogen"
)

// nowFunc is the clock used for the created/modified stamps; tests replace it.
var nowFunc = time.Now

// songFile tracks the song's file: its path, the snapshot saved or loaded
// last (for the unsaved-changes marker) and the window title. The dialog-free
// methods (saveTo, openFrom, reset) are the path the menu actions use once a
// file has been chosen.
type songFile struct {
	win   fyne.Window
	e     *engine.Engine
	path  string // "" while untitled
	saved []byte // marshalled song at the last save/load/new

	// onLoaded runs after the engine's song was replaced, so the UI can
	// rebuild whatever shows song state.
	onLoaded func()
}

func newSongFile(win fyne.Window, e *engine.Engine) *songFile {
	f := &songFile{win: win, e: e}
	f.saved = f.snapshot()
	f.updateTitle()
	return f
}

func (f *songFile) snapshot() []byte {
	b, err := engine.MarshalFilo(f.e.Song())
	if err != nil {
		return nil
	}
	return b
}

// dirty reports whether the song differs from the last saved/loaded state.
func (f *songFile) dirty() bool { return !bytes.Equal(f.snapshot(), f.saved) }

// maxTitleChars shortens a long song title in the window title.
const maxTitleChars = 40

// title is the window title: "filogen — My Song (my-song.filo)" when the song
// has a title, else "filogen — my-song.filo" (or "Untitled" before the first
// save), with a bullet after it while there are unsaved edits. The song's own
// title of "untitled" (what File → New starts with) counts as no title.
func (f *songFile) title() string {
	name := "Untitled"
	file := ""
	if f.path != "" {
		name = filepath.Base(f.path)
		file = name
	}
	if t := engine.CleanLine(f.e.Song().Title); t != "" && !strings.EqualFold(t, "untitled") {
		if r := []rune(t); len(r) > maxTitleChars {
			t = string(r[:maxTitleChars-1]) + "…"
		}
		name = t
		if file != "" {
			name += " (" + file + ")"
		}
	}
	if f.dirty() {
		name += " •"
	}
	return appTitle + " — " + name
}

func (f *songFile) updateTitle() {
	if t := f.title(); f.win.Title() != t {
		f.win.SetTitle(t)
	}
}

// saveTo writes the song to path (adding .filo when there is no extension).
func (f *songFile) saveTo(path string) error {
	if filepath.Ext(path) == "" {
		path += filoExt
	}
	// Saving is the only thing that stamps created/modified. The stamp goes on
	// a copy and into the engine's song only once the file is written. An
	// untitled song without an author gets the default author on its first save.
	s := f.e.Song()
	if f.path == "" && s.Author == "" {
		s.Author = defaultAuthor()
	}
	s.Stamp(nowFunc())
	data, err := engine.MarshalFilo(s)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	if err := f.e.UpdateSong(func(c *engine.Song) {
		c.Author, c.Created, c.Modified = s.Author, s.Created, s.Modified
	}); err != nil {
		return err
	}
	f.path, f.saved = path, data
	f.rememberFolder(path)
	f.updateTitle()
	return nil
}

// openFrom loads a .filo file into the engine.
func (f *songFile) openFrom(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s, err := engine.UnmarshalFilo(data)
	if err != nil {
		return err
	}
	if err := f.e.SetSong(s); err != nil {
		return err
	}
	f.path = path
	f.saved = f.snapshot()
	f.rememberFolder(path)
	f.loaded()
	return nil
}

// openExample loads an embedded example song. The song becomes untitled, so
// Save asks for a path and never overwrites anything.
func (f *songFile) openExample(name string) error {
	data, err := songs.Open(name)
	if err != nil {
		return err
	}
	s, err := engine.UnmarshalFilo(data)
	if err != nil {
		return err
	}
	if err := f.e.SetSong(s); err != nil {
		return err
	}
	f.path = ""
	f.saved = f.snapshot()
	f.loaded()
	return nil
}

// example is File → Examples → <name>.
func (f *songFile) example(name string) {
	f.confirmDiscard(func() {
		if err := f.openExample(name); err != nil {
			f.showErr(err)
		}
	})
}

// reset replaces the song with an empty one, clears mute/solo and forgets the
// path.
func (f *songFile) reset() error {
	s := engine.EmptySong()
	s.Author = defaultAuthor()
	if err := f.e.SetSong(s); err != nil {
		return err
	}
	f.e.ClearSolo()
	for ch := range f.e.Song().Channels {
		f.e.SetChannelMute(ch, false)
	}
	f.path = ""
	f.saved = f.snapshot()
	f.loaded()
	return nil
}

func (f *songFile) loaded() {
	if f.onLoaded != nil {
		f.onLoaded()
	}
	f.updateTitle()
}

func (f *songFile) rememberFolder(path string) {
	fyne.CurrentApp().Preferences().SetString(lastFolderKey, filepath.Dir(path))
}

func (f *songFile) setLastFolder(setter func(fyne.ListableURI)) {
	dir := fyne.CurrentApp().Preferences().String(lastFolderKey)
	if dir == "" {
		return
	}
	if l, err := storage.ListerForURI(storage.NewFileURI(dir)); err == nil {
		setter(l)
	}
}

// confirmDiscard runs next at once when nothing is unsaved, otherwise after
// the user agrees to discard the changes.
func (f *songFile) confirmDiscard(next func()) {
	if !f.dirty() {
		next()
		return
	}
	dialog.ShowConfirm("Discard changes?", "The song has unsaved changes. Discard them?",
		func(ok bool) {
			if ok {
				next()
			}
		}, f.win)
}

func (f *songFile) showErr(err error) { dialog.ShowError(err, f.win) }

// newSong is File → New.
func (f *songFile) newSong() {
	f.confirmDiscard(func() {
		if err := f.reset(); err != nil {
			f.showErr(err)
		}
	})
}

// open is File → Open….
func (f *songFile) open() {
	f.confirmDiscard(func() {
		d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil {
				f.showErr(err)
				return
			}
			if r == nil {
				return
			}
			path := r.URI().Path()
			_ = r.Close()
			if err := f.openFrom(path); err != nil {
				f.showErr(err)
			}
		}, f.win)
		d.SetFilter(storage.NewExtensionFileFilter([]string{filoExt}))
		f.setLastFolder(d.SetLocation)
		d.Show()
	})
}

// save is File → Save: it writes to the current path, or asks for one.
func (f *songFile) save() {
	if f.path == "" {
		f.saveAs()
		return
	}
	if err := f.saveTo(f.path); err != nil {
		f.showErr(err)
	}
}

// saveAs is File → Save As….
func (f *songFile) saveAs() {
	d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil {
			f.showErr(err)
			return
		}
		if w == nil {
			return
		}
		path := w.URI().Path()
		_ = w.Close()
		if !strings.EqualFold(filepath.Ext(path), filoExt) {
			path = strings.TrimSuffix(path, filepath.Ext(path)) + filoExt
		}
		if err := f.saveTo(path); err != nil {
			f.showErr(err)
		}
	}, f.win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{filoExt}))
	name := "song" + filoExt
	if f.path != "" {
		name = filepath.Base(f.path)
	}
	d.SetFileName(name)
	f.setLastFolder(d.SetLocation)
	d.Show()
}
