package ui

import (
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

// TestMain keeps tests away from the real user preset directory.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "filogen-presets")
	if err != nil {
		panic(err)
	}
	userPresetDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func findPresetBar(t *testing.T, ed *chainEditor) (sel *widgets.Select, save, clear *widgets.Button) {
	t.Helper()
	var sels []*widgets.Select
	var btns []*widgets.Button
	collect(ed.obj, &sels)
	collect(ed.obj, &btns)
	for _, s := range sels {
		if s.PlaceHolder == "Preset…" {
			sel = s
		}
	}
	for _, b := range btns {
		switch b.Text {
		case "Save as preset…":
			save = b
		case "Clear":
			clear = b
		}
	}
	if sel == nil || save == nil || clear == nil {
		t.Fatal("preset bar widgets not found")
	}
	return sel, save, clear
}

func TestPresetApplyAndClear(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	if err := e.SetChain(engine.Master, engine.LofiClassicChain()); err != nil { // the default chain is empty, which skips the confirmation
		t.Fatal(err)
	}
	ed := newChainEditor(e, engine.Master)
	sel, _, clear := findPresetBar(t, ed)

	found := false
	for _, o := range sel.Options {
		if o == "Old radio" {
			found = true
		}
	}
	if !found {
		t.Fatalf("options %v lack Old radio", sel.Options)
	}
	var asked []string
	showConfirm = func(_, msg string, cb func(bool), _ fyne.Window) {
		asked = append(asked, msg)
		cb(true)
	}
	t.Cleanup(func() { showConfirm = dialog.ShowConfirm })
	sel.SetSelected("Old radio")
	if len(asked) != 1 || asked[0] != "Replace current effects with preset Old radio?" {
		t.Fatalf("confirmations: %q", asked)
	}
	spec := e.Chain(engine.Master)
	if len(spec) != 3 || spec[0].Type != "telephone" || spec[1].Type != "crush" || spec[2].Type != "vinyl" {
		t.Fatalf("chain after preset: %+v", spec)
	}
	if spec[0].Params["low"] != 400 || spec[1].Params["bits"] != 8 {
		t.Fatalf("preset params not applied: %+v", spec)
	}
	if sel.Selected != "" {
		t.Fatalf("selector should reset, got %q", sel.Selected)
	}
	if len(ed.slots.Objects) != 3 {
		t.Fatalf("slots not refreshed: %d", len(ed.slots.Objects))
	}

	test.Tap(clear)
	if n := len(e.Chain(engine.Master)); n != 0 {
		t.Fatalf("chain not cleared: %d slots", n)
	}
	if len(ed.slots.Objects) != 0 {
		t.Fatal("slots not refreshed after clear")
	}
}

func TestPresetSaveAppearsInList(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	ed := newChainEditor(e, engine.Bass)
	other := newChainEditor(e, engine.Chords)
	ed.add("crush")
	if err := newPresetBar(ed).save("Mine", "d"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*chainEditor{ed, other} {
		sel, _, _ := findPresetBar(t, c)
		ok := false
		for _, o := range sel.Options {
			ok = ok || o == userPresetPrefix+"Mine"
		}
		if !ok {
			t.Fatalf("saved preset missing from %v", sel.Options)
		}
	}
	sel, _, _ := findPresetBar(t, other)
	sel.SetSelected(userPresetPrefix + "Mine")
	if got := e.Chain(engine.Chords); len(got) != 1 || got[0].Type != "crush" {
		t.Fatalf("user preset not applied: %+v", got)
	}
}
