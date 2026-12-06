package ui

import (
	"bytes"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/export"
)

func TestBuildAndTogglePlay(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	win := a.NewWindow("t")
	e := engine.New()
	content, stop := Build(win, e)
	defer stop()
	win.SetContent(content)
	win.Resize(win.Content().MinSize())

	var play *widget.Button
	findButton(content, "Play", &play)
	if play == nil {
		t.Fatal("Play button not found")
	}
	test.Tap(play)
	if !e.IsPlaying() {
		t.Fatal("engine should be playing after tapping Play")
	}
	test.Tap(play)
	if e.IsPlaying() {
		t.Fatal("engine should stop after second tap")
	}
}

func findButton(root fyne.CanvasObject, text string, out **widget.Button) {
	if b, ok := root.(*widget.Button); ok && b.Text == text {
		*out = b
		return
	}
	var children []fyne.CanvasObject
	switch o := root.(type) {
	case *fyne.Container:
		children = o.Objects
	case fyne.Widget:
		children = test.WidgetRenderer(o).Objects()
	}
	for _, c := range children {
		findButton(c, text, out)
	}
}

func TestResolveExportFormat(t *testing.T) {
	cases := []struct {
		name string
		sel  export.Format
		want export.Format
		bad  bool
	}{
		{"a.wav", export.MP3, export.WAV, false},
		{"a.MP3", export.WAV, export.MP3, false},
		{"a.pcm", export.WAV, export.PCM, false},
		{"a", export.MP3, export.MP3, false},
		{"a.ogg", export.WAV, 0, true},
	}
	for _, c := range cases {
		got, err := resolveExportFormat(c.name, c.sel)
		if (err != nil) != c.bad || (!c.bad && got != c.want) {
			t.Errorf("%s: got %v, %v", c.name, got, err)
		}
	}
}

func TestExportTo(t *testing.T) {
	e := engine.New()
	var buf bytes.Buffer
	if err := exportTo(&buf, "x.pcm", export.WAV, 1, e); err != nil {
		t.Fatal(err)
	}
	want := len(e.RenderBars(1)) * 4
	if buf.Len() != want {
		t.Fatalf("pcm bytes = %d, want %d", buf.Len(), want)
	}
	buf.Reset()
	if err := exportTo(&buf, "x.ogg", export.WAV, 1, e); err == nil || buf.Len() != 0 {
		t.Fatalf("expected error and no output, got %v, %d bytes", err, buf.Len())
	}
}
