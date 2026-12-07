package ui

import (
	"image/png"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

func wahEditor(t *testing.T) (*chainEditor, *engine.Engine) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	e := engine.New()
	t.Cleanup(e.Stop)
	ed := newChainEditor(e, engine.Master)
	ed.add("autowah")
	return ed, e
}

func findSelect(ed *chainEditor, options int) *widgets.Select {
	var sels []*widgets.Select
	collect(ed.slots, &sels)
	for _, s := range sels {
		if len(s.Options) == options {
			return s
		}
	}
	return nil
}

func TestChoiceParamRendersSelect(t *testing.T) {
	ed, _ := wahEditor(t)
	sel := findSelect(ed, 3)
	if sel == nil {
		t.Fatal("source select not found")
	}
	want := []string{"Envelope", "LFO", "Manual"}
	for i, o := range want {
		if sel.Options[i] != o {
			t.Fatalf("options = %v, want %v", sel.Options, want)
		}
	}
	if sel.Selected != "Envelope" {
		t.Fatalf("initial = %q, want Envelope", sel.Selected)
	}
}

func TestChoiceSelectUpdatesEngine(t *testing.T) {
	ed, e := wahEditor(t)
	findSelect(ed, 3).SetSelected("Manual")
	if got := e.Chain(engine.Master)[0].Params["source"]; got != 2 {
		t.Fatalf("source = %v, want 2", got)
	}
	findSelect(ed, 3).SetSelected("LFO")
	if got := e.Chain(engine.Master)[0].Params["source"]; got != 1 {
		t.Fatalf("source = %v, want 1", got)
	}
}

func TestChoiceIndexClamps(t *testing.T) {
	ps := engine.ParamSpec{Name: "s", Default: 1, Choices: []string{"a", "b", "c"}}
	for _, c := range []struct {
		params map[string]float64
		want   int
	}{{nil, 1}, {map[string]float64{"s": 1.6}, 2}, {map[string]float64{"s": 9}, 2}, {map[string]float64{"s": -3}, 0}} {
		if got := choiceIndex(ps, c.params); got != c.want {
			t.Errorf("choiceIndex(%v) = %d, want %d", c.params, got, c.want)
		}
	}
}

func TestWahParamVisibility(t *testing.T) {
	for _, c := range []struct {
		name   string
		source int
		want   bool
	}{{"pedal", 0, false}, {"pedal", 2, true}, {"rate", 1, true}, {"rate", 0, false}, {"attack", 0, true}, {"attack", 1, false}, {"mix", 1, true}} {
		if got := paramVisible("autowah", c.name, c.source); got != c.want {
			t.Errorf("%s/%d = %v, want %v", c.name, c.source, got, c.want)
		}
	}
	if !paramVisible("reverb", "rate", 0) {
		t.Error("non-autowah params must stay visible")
	}
}

func TestWahSlotScreenshot(t *testing.T) {
	p := os.Getenv("FILOGEN_WAH_SHOT")
	if p == "" {
		t.Skip("FILOGEN_WAH_SHOT not set")
	}
	ed, _ := wahEditor(t)
	w := test.NewWindow(ed.obj)
	defer w.Close()
	w.Resize(fyne.NewSize(520, 560))
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_ = png.Encode(f, w.Canvas().Capture())
}
