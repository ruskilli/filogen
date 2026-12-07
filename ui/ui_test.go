package ui

import (
	"bytes"
	"fyne.io/fyne/v2/container"
	"image/png"
	"math"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/export"
	"github.com/ruskilli/filogen/ui/widgets"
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

	var play *widgets.Button
	findButton(content, playLabel, &play)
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

func findButton(root fyne.CanvasObject, text string, out **widgets.Button) {
	if b, ok := root.(*widgets.Button); ok && b.Text == text {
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
	if err := exportTo(&buf, "x.pcm", export.WAV, 1, engine.RenderOptions{}, e, nil); err != nil {
		t.Fatal(err)
	}
	want := len(e.RenderBars(1)) * 4
	if buf.Len() != want {
		t.Fatalf("pcm bytes = %d, want %d", buf.Len(), want)
	}
	buf.Reset()
	if err := exportTo(&buf, "x.ogg", export.WAV, 1, engine.RenderOptions{}, e, nil); err == nil || buf.Len() != 0 {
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
	var add *widgets.Select
	walk(ed.obj, func(o fyne.CanvasObject) {
		if s, ok := o.(*widgets.Select); ok {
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

	var knobs []*widgets.Knob
	collect(ed.obj, &knobs)
	if len(knobs) != 4 { // density, intensity, brightness, mix
		t.Fatalf("got %d knobs, want 4", len(knobs))
	}
	knobs[0].SetUser(0.8)
	if got := e.Chain(engine.Drums)[0].Params["density"]; got < 0.79 || got > 0.81 {
		t.Fatalf("density = %v after slider move, want 0.8", got)
	}

	var bypass *widgets.Check
	var remove *widgets.Button
	walk(ed.obj, func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widgets.Check:
			bypass = w
		case *widgets.Button:
			if w.Icon == theme.DeleteIcon() {
				remove = w
			}
		}
	})
	if err := e.SetChain(engine.Master, engine.LofiClassicChain()); err != nil {
		t.Fatal(err)
	}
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

func collect[T any](root fyne.CanvasObject, out *[]T) {
	if v, ok := root.(T); ok {
		*out = append(*out, v)
	}
	var children []fyne.CanvasObject
	switch o := root.(type) {
	case *fyne.Container:
		children = o.Objects
	case *container.Scroll:
		children = []fyne.CanvasObject{o.Content}
	case fyne.Widget:
		children = test.WidgetRenderer(o).Objects()
	}
	for _, c := range children {
		collect(c, out)
	}
}

func TestLayoutAndInitialValues(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	win := a.NewWindow("t")
	e := engine.New()
	content, stop := Build(win, e)
	defer stop()

	var scrolls []*container.Scroll
	collect(content, &scrolls)
	if len(scrolls) == 0 {
		t.Fatal("content should contain a VScroll")
	}
	var entries []*widgets.ChordEntry
	collect(content, &entries)
	if len(entries) != engine.BarsPerLoop {
		t.Fatalf("progression entries = %d, want %d", len(entries), engine.BarsPerLoop)
	}
	c := widgets.NewControl("Click", widgets.LinearMap(0, 1), e.Params().Metronome.Level, "%.2f", func(float64) {})
	var sliders []*widgets.Slider
	collect(c.Obj, &sliders)
	if got := widgets.LinearMap(0, 1).ToValue(sliders[0].Value); math.Abs(got-engine.New().Params().Metronome.Level) > 0.01 {
		t.Fatalf("click slider = %v, want engine default", got)
	}

	if p := os.Getenv("FILOGEN_SHOT"); p != "" {
		w := test.NewWindow(content)
		w.Resize(fyne.NewSize(1000, 720))
		f, _ := os.Create(p)
		_ = png.Encode(f, w.Canvas().Capture())
		f.Close()
	}
}
