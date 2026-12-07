package ui

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/export"
)

const defaultExportBars = 8

var (
	exportFormatNames = []string{"WAV", "MP3", "PCM"}
	exportFormats     = map[string]export.Format{"WAV": export.WAV, "MP3": export.MP3, "PCM": export.PCM}
	exportExtensions  = map[string]string{"WAV": ".wav", "MP3": ".mp3", "PCM": ".pcm"}
	exportBarChoices  = []string{"4", "8", "16", "32", "64"}
)

// barRenderer is the part of engine.Engine that exporting needs.
type barRenderer interface {
	RenderBarsOpts(bars int, o engine.RenderOptions) [][2]float32
}

var _ barRenderer = (*engine.Engine)(nil)

// resolveExportFormat picks the output format for a chosen file name. The
// extension wins over the selected format; a name without extension falls
// back to selected; an unsupported extension is an error.
func resolveExportFormat(name string, selected export.Format) (export.Format, error) {
	if filepath.Ext(name) == "" {
		return selected, nil
	}
	return export.FormatFromPath(name)
}

// exportTo renders bars bars from r (with the fades and tail of o, see
// engine.RenderOptions) and writes them to w in the format implied by path
// (extension wins; see resolveExportFormat). A non-nil meta is embedded in WAV
// and MP3 files.
func exportTo(w io.Writer, path string, selected export.Format, bars int, o engine.RenderOptions, r barRenderer, meta *export.Metadata) error {
	f, err := resolveExportFormat(path, selected)
	if err != nil {
		return err
	}
	return export.WriteMeta(w, f, r.RenderBarsOpts(bars, o), engine.SampleRate, meta)
}

// exportMeta is the metadata to embed for the song in e, or nil when the
// "Include metadata" option is off.
func exportMeta(e *engine.Engine, include bool) *export.Metadata {
	if !include {
		return nil
	}
	return export.MetadataFromSong(e.Song(), "filogen "+appVersion)
}

// parseSeconds reads a length in seconds from a dialog field: empty means 0.
func parseSeconds(name, s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 600 {
		return 0, fmt.Errorf("%s must be a number of seconds from 0 to 600, got %q", name, s)
	}
	return v, nil
}

// showExport asks for format and bar count, then opens the save dialog.
func showExport(win fyne.Window, e *engine.Engine) {
	format := widget.NewSelect(exportFormatNames, nil)
	format.SetSelected("WAV")
	bars := widget.NewSelect(exportBarChoices, nil)
	bars.SetSelected(strconv.Itoa(defaultExportBars))
	fadeIn := widget.NewEntry()
	fadeIn.SetText("0")
	fadeOut := widget.NewEntry()
	fadeOut.SetText("0")
	tail := widget.NewEntry()
	tail.SetText("0")
	meta := widget.NewCheck("Include metadata", nil)
	meta.SetChecked(true)
	items := []*widget.FormItem{
		widget.NewFormItem("Format", format),
		widget.NewFormItem("Bars", bars),
		widget.NewFormItem("Fade in (s)", fadeIn),
		widget.NewFormItem("Fade out (s)", fadeOut),
		widget.NewFormItem("Tail (s)", tail),
		widget.NewFormItem("Metadata", meta),
	}
	items[4].HintText = "Extra time after the last bar so reverb and delay can ring out; the fade out covers the end."
	items[5].HintText = "Title, author and description go into WAV and MP3 files (not PCM)."
	dialog.ShowForm("Export", "Next", "Cancel", items, func(ok bool) {
		if !ok {
			return
		}
		n, err := strconv.Atoi(bars.Selected)
		if err != nil {
			n = defaultExportBars
		}
		var o engine.RenderOptions
		for _, f := range []struct {
			name string
			in   *widget.Entry
			dst  *float64
		}{{"Fade in", fadeIn, &o.FadeIn}, {"Fade out", fadeOut, &o.FadeOut}, {"Tail", tail, &o.Tail}} {
			if *f.dst, err = parseSeconds(f.name, f.in.Text); err != nil {
				dialog.ShowError(err, win)
				return
			}
		}
		showExportSave(win, e, format.Selected, n, o, meta.Checked)
	}, win)
}

func showExportSave(win fyne.Window, e *engine.Engine, formatName string, bars int, opts engine.RenderOptions, includeMeta bool) {
	selected := exportFormats[formatName]
	d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, win)
			return
		}
		if w == nil {
			return
		}
		name := w.URI().Name()
		if _, ferr := resolveExportFormat(name, selected); ferr != nil {
			w.Close()
			removeIfFile(w.URI())
			dialog.ShowError(ferr, win)
			return
		}
		meta := exportMeta(e, includeMeta)
		prog := dialog.NewCustomWithoutButtons("Exporting",
			widget.NewLabel(fmt.Sprintf("Rendering %d bars to %s…", bars, name)), win)
		prog.Show()
		go func() {
			werr := exportTo(w, name, selected, bars, opts, e, meta)
			if cerr := w.Close(); werr == nil {
				werr = cerr
			}
			fyne.Do(func() {
				prog.Hide()
				if werr != nil {
					dialog.ShowError(werr, win)
					return
				}
				dialog.ShowInformation("Export", fmt.Sprintf("Wrote %d bars to %s", bars, name), win)
			})
		}()
	}, win)
	d.SetFileName("filogen" + exportExtensions[formatName])
	d.SetFilter(storage.NewExtensionFileFilter([]string{".wav", ".mp3", ".pcm"}))
	if wd, err := os.Getwd(); err == nil {
		if u, err := storage.ListerForURI(storage.NewFileURI(wd)); err == nil {
			d.SetLocation(u)
		}
	}
	d.Show()
}

// removeIfFile deletes the empty file the save dialog created for a
// rejected export.
func removeIfFile(u fyne.URI) {
	if strings.EqualFold(u.Scheme(), "file") {
		_ = os.Remove(u.Path())
	}
}
