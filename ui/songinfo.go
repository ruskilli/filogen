package ui

import (
	"errors"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
)

// defaultAuthorKey is the preference holding the author that new songs and
// the first save of an untitled song start with.
const defaultAuthorKey = "defaultAuthor"

// defaultAuthor is the saved "default author", cleaned; "" when unset.
func defaultAuthor() string {
	return engine.CleanLine(fyne.CurrentApp().Preferences().String(defaultAuthorKey))
}

func setDefaultAuthor(a string) {
	fyne.CurrentApp().Preferences().SetString(defaultAuthorKey, engine.CleanLine(a))
}

// metaErr drops the package prefix from an engine validation error.
func metaErr(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(strings.TrimPrefix(err.Error(), "engine: "))
}

// songInfo is the form behind File → Song info…: the editable metadata of the
// song and its read-only timestamps.
type songInfo struct {
	title, author, license, tags, description *widget.Entry
	items                                     []*widget.FormItem
}

func newSongInfo(s *engine.Song) *songInfo {
	si := &songInfo{title: widget.NewEntry(), author: widget.NewEntry(), license: widget.NewEntry(),
		tags: widget.NewEntry(), description: widget.NewMultiLineEntry()}
	si.title.SetText(s.Title)
	si.author.SetText(s.Author)
	si.license.SetText(s.License)
	si.tags.SetText(engine.FormatTags(s.Tags))
	si.description.SetText(s.Description)
	si.description.SetMinRowsVisible(5)
	si.license.SetPlaceHolder("e.g. CC-BY-4.0")
	si.tags.SetPlaceHolder("comma separated, e.g. lofi, rainy")
	si.title.Validator = func(v string) error {
		return metaErr(engine.ValidateLine("title", engine.CleanLine(v), engine.MaxTitleLen))
	}
	si.author.Validator = func(v string) error {
		return metaErr(engine.ValidateLine("author", engine.CleanLine(v), engine.MaxAuthorLen))
	}
	si.license.Validator = func(v string) error {
		return metaErr(engine.ValidateLine("license", engine.CleanLine(v), engine.MaxLicenseLen))
	}
	si.tags.Validator = func(v string) error { return metaErr(engine.ValidateTags(engine.ParseTags(v))) }
	si.description.Validator = func(v string) error { return metaErr(engine.ValidateDescription(engine.CleanDescription(v))) }
	si.items = []*widget.FormItem{
		widget.NewFormItem("Title", si.title),
		widget.NewFormItem("Author", si.author),
		widget.NewFormItem("Description", si.description),
		widget.NewFormItem("License", si.license),
		widget.NewFormItem("Tags", si.tags),
		widget.NewFormItem("Created", widget.NewLabel(formatStamp(s.Created))),
		widget.NewFormItem("Modified", widget.NewLabel(formatStamp(s.Modified))),
	}
	return si
}

// formatStamp shows a stored UTC time in the local zone; "not saved yet" when
// the song has never been saved.
func formatStamp(t time.Time) string {
	if t.IsZero() {
		return "not saved yet"
	}
	return t.Local().Format("2006-01-02 15:04")
}

// apply stores the form's values in the engine's song. The timestamps are not
// editable: saving sets them.
func (si *songInfo) apply(e *engine.Engine) error {
	title := engine.CleanLine(si.title.Text)
	author := engine.CleanLine(si.author.Text)
	license := engine.CleanLine(si.license.Text)
	desc := engine.CleanDescription(si.description.Text)
	tags := engine.ParseTags(si.tags.Text)
	err := e.UpdateSong(func(s *engine.Song) {
		s.Title, s.Author, s.License, s.Description, s.Tags = title, author, license, desc, tags
	})
	return metaErr(err)
}

// showSongInfo opens the Song info dialog. Confirming edits the song, which
// then counts as changed (the title bar shows it) when a value differs.
func (f *songFile) showSongInfo() {
	si := newSongInfo(f.e.Song())
	d := dialog.NewForm("Song info", "OK", "Cancel", si.items, func(ok bool) {
		if !ok {
			return
		}
		if err := si.apply(f.e); err != nil {
			f.showErr(err)
			return
		}
		f.updateTitle()
	}, f.win)
	d.Resize(fyne.NewSize(max(520, d.MinSize().Width), d.MinSize().Height))
	d.Show()
}

// showDefaultAuthor asks for the default author (a preference: it applies to
// every song, so it lives under Edit rather than in the per-song dialog).
func showDefaultAuthor(win fyne.Window) {
	author := widget.NewEntry()
	author.SetText(defaultAuthor())
	author.SetPlaceHolder("empty for none")
	author.Validator = func(v string) error {
		return metaErr(engine.ValidateLine("author", engine.CleanLine(v), engine.MaxAuthorLen))
	}
	d := dialog.NewForm("Default author", "OK", "Cancel", []*widget.FormItem{
		{Text: "Author", Widget: author, HintText: "Fills the author of new songs and of untitled songs when they are first saved."},
	}, func(ok bool) {
		if ok {
			setDefaultAuthor(author.Text)
		}
	}, win)
	d.Resize(fyne.NewSize(max(460, d.MinSize().Width), d.MinSize().Height))
	d.Show()
}
