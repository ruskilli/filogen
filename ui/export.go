package ui

import (
	"fmt"
	"io"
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
	exportBarChoices  = []string{"4", "8", "16", "32"}
)

// barRenderer is the part of engine.Engine that exporting needs.
type barRenderer interface {
	RenderBars(bars int) [][2]float32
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

// exportTo renders bars bars from r and writes them to w in the format
// implied by path (extension wins; see resolveExportFormat).
func exportTo(w io.Writer, path string, selected export.Format, bars int, r barRenderer) error {
	f, err := resolveExportFormat(path, selected)
	if err != nil {
		return err
	}
	return export.Write(w, f, r.RenderBars(bars), engine.SampleRate)
}

// showExport asks for format and bar count, then opens the save dialog.
func showExport(win fyne.Window, e *engine.Engine) {
	format := widget.NewSelect(exportFormatNames, nil)
	format.SetSelected("WAV")
	bars := widget.NewSelect(exportBarChoices, nil)
	bars.SetSelected(strconv.Itoa(defaultExportBars))
	items := []*widget.FormItem{
		widget.NewFormItem("Format", format),
		widget.NewFormItem("Bars", bars),
	}
	dialog.ShowForm("Export", "Next", "Cancel", items, func(ok bool) {
		if !ok {
			return
		}
		n, err := strconv.Atoi(bars.Selected)
		if err != nil {
			n = defaultExportBars
		}
		showExportSave(win, e, format.Selected, n)
	}, win)
}

func showExportSave(win fyne.Window, e *engine.Engine, formatName string, bars int) {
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
		prog := dialog.NewCustomWithoutButtons("Exporting",
			widget.NewLabel(fmt.Sprintf("Rendering %d bars to %s…", bars, name)), win)
		prog.Show()
		go func() {
			werr := exportTo(w, name, selected, bars, e)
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
