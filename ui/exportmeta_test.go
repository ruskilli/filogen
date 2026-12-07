package ui

import (
	"bytes"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/export"
)

func TestExportDialogIncludeMetadataDefaultsOn(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("t")
	e := engine.New()
	showExport(win, e)
	var checks []*widget.Check
	collect(win.Canvas().Overlays().Top(), &checks)
	for _, c := range checks {
		if c.Text == "Include metadata" {
			if !c.Checked {
				t.Fatal("Include metadata should default to on")
			}
			return
		}
	}
	t.Fatal("no Include metadata option")
}

func TestExportEmbedsMetadataOnlyWhenIncluded(t *testing.T) {
	e := engine.New()
	if err := e.UpdateSong(func(s *engine.Song) { s.Title, s.Author = "Night Bus", "Ada" }); err != nil {
		t.Fatal(err)
	}
	SetVersion("1.2.3")
	t.Cleanup(func() { SetVersion("dev") })
	if exportMeta(e, false) != nil {
		t.Fatal("metadata present although switched off")
	}
	m := exportMeta(e, true)
	if m.Title != "Night Bus" || m.Author != "Ada" || m.Software != "filogen 1.2.3" {
		t.Fatalf("%+v", m)
	}
	render := func(name string, f export.Format, meta *export.Metadata) []byte {
		var buf bytes.Buffer
		if err := exportTo(&buf, name, f, 1, engine.RenderOptions{}, e, meta); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	if b := render("x.mp3", export.MP3, m); !bytes.HasPrefix(b, []byte("ID3")) || !bytes.Contains(b[:200], []byte("Night Bus")) {
		t.Fatal("mp3 lacks the ID3 tag")
	}
	if b := render("x.mp3", export.MP3, nil); bytes.HasPrefix(b, []byte("ID3")) {
		t.Fatal("mp3 tagged without metadata")
	}
	if b := render("x.wav", export.WAV, m); !bytes.Contains(b, []byte("INAM")) {
		t.Fatal("wav lacks INFO")
	}
	if b := render("x.wav", export.WAV, nil); bytes.Contains(b, []byte("LIST")) {
		t.Fatal("wav has INFO without metadata")
	}
	if !bytes.Equal(render("x.pcm", export.PCM, m), render("x.pcm", export.PCM, nil)) {
		t.Fatal("pcm differs")
	}
}
