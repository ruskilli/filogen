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

func walk(root fyne.CanvasObject, fn func(fyne.CanvasObject)) {
	fn(root)
	var children []fyne.CanvasObject
	switch o := root.(type) {
	case *fyne.Container:
		children = o.Objects
	case fyne.Widget:
		children = test.WidgetRenderer(o).Objects()
	}
	for _, c := range children {
		walk(c, fn)
	}
}

func TestChainEditorAddEditRemove(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	ed := newChainEditor(e, engine.Drums)
	var add *widget.Select
	walk(ed.obj, func(o fyne.CanvasObject) {
		if s, ok := o.(*widget.Select); ok {
			add = s
		}
	})
	if add == nil {
		t.Fatal("add-effect selector not found")
	}
	add.SetSelected("rain")
	spec := e.Chain(engine.Drums)
	if len(spec) != 1 || spec[0].Type != "rain" {
		t.Fatalf("chain after add: %+v", spec)
	}
	if add.Selected != "" {
		t.Fatalf("selector should reset, got %q", add.Selected)
	}

	var sliders []*widget.Slider
	walk(ed.obj, func(o fyne.CanvasObject) {
		if s, ok := o.(*widget.Slider); ok {
			sliders = append(sliders, s)
		}
	})
	if len(sliders) != 4 { // density, intensity, brightness, mix
		t.Fatalf("got %d sliders, want 4", len(sliders))
	}
	sliders[0].SetValue(800)
	if got := e.Chain(engine.Drums)[0].Params["density"]; got < 0.79 || got > 0.81 {
		t.Fatalf("density = %v after slider move, want 0.8", got)
	}

	var bypass *widget.Check
	var remove *widget.Button
	walk(ed.obj, func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widget.Check:
			bypass = w
		case *widget.Button:
			if w.Text == "Remove" {
				remove = w
			}
		}
	})
	test.Tap(bypass)
	if !e.Chain(engine.Drums)[0].Bypass {
		t.Fatal("bypass not applied")
	}
	test.Tap(remove)
	if len(e.Chain(engine.Drums)) != 0 || len(ed.slots.Objects) != 0 {
		t.Fatal("effect not removed")
	}
	if len(e.Chain(engine.Master)) == 0 {
		t.Fatal("master chain must be untouched")
	}
}
