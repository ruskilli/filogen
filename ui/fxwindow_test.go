package ui

import (
	"image/png"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

type fxFixture struct {
	e       *engine.Engine
	hub     *fxHub
	grid    *stepGrid
	master  *masterRow
	toggles int
}

func newFXFixture(t *testing.T) *fxFixture {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	f := &fxFixture{e: engine.New()}
	t.Cleanup(f.e.Stop)
	f.hub = newFXHub(f.e, func() {
		f.toggles++
		if f.e.IsPlaying() {
			f.e.Stop()
		} else {
			f.e.Play()
		}
	})
	t.Cleanup(f.hub.release)
	f.grid = newStepGrid(f.e, func() {})
	var stop func()
	f.master, stop = newMasterRow(f.e)
	t.Cleanup(stop)
	return f
}

// ctl is the FX control of the grid row (or "Master").
func (f *fxFixture) ctl(row string) *fxCtl {
	fxCtlsMu.Lock()
	defer fxCtlsMu.Unlock()
	for _, c := range fxCtls[f.e] {
		if c.t.name == row && !c.t.instrument {
			return c
		}
	}
	return nil
}

func (f *fxFixture) win(row string, inst bool) *fxWindow {
	f.hub.mu.Lock()
	defer f.hub.mu.Unlock()
	for k, w := range f.hub.wins {
		if k.name == row && k.instrument == inst {
			return w
		}
	}
	return nil
}

func key(name fyne.KeyName) *fyne.KeyEvent { return &fyne.KeyEvent{Name: name} }

func TestFXButtonOpensWindowForItsChain(t *testing.T) {
	f := newFXFixture(t)
	bassID := f.e.GridInstrument(engine.ChanBass)
	test.Tap(f.ctl("Bass").btn)
	w := f.win("Bass", false)
	if w == nil || f.hub.count() != 1 {
		t.Fatalf("Bass FX window missing (%d open)", f.hub.count())
	}
	if w.win.Title() != "Bass — effects" {
		t.Fatalf("title %q", w.win.Title())
	}
	if !w.ed.perInst || w.ed.inst != bassID {
		t.Fatalf("editor targets %+v, want instrument %d", w.ed, bassID)
	}
	// another row gets its own window; tapping FX again reuses the window
	test.Tap(f.ctl("Kick").btn)
	if f.hub.count() != 2 || f.win("Kick", false).ed.inst != f.e.GridInstrument(engine.ChanKick) {
		t.Fatal("Kick window wrong")
	}
	test.Tap(f.ctl("Bass").btn)
	if f.hub.count() != 2 || f.win("Bass", false) != w {
		t.Fatal("second tap must focus the same window")
	}
	// Esc closes only the focused window's chain
	w.win.Canvas().OnTypedKey()(key(fyne.KeyEscape))
	if f.hub.count() != 1 || f.win("Bass", false) != nil {
		t.Fatal("Esc should close the window")
	}
}

func TestFXEditsOnlyThatInstrument(t *testing.T) {
	f := newFXFixture(t)
	test.Tap(f.ctl("Bass").btn)
	f.win("Bass", false).ed.add("autowah")
	bass := f.e.GridInstrument(engine.ChanBass)
	if got := f.e.InstrumentChain(bass); len(got) != 1 || got[0].Type != "autowah" {
		t.Fatalf("bass chain %+v", got)
	}
	for _, ch := range []int{engine.ChanKick, engine.ChanSnare, engine.ChanHat, engine.ChanChords} {
		if n := len(f.e.InstrumentChain(f.e.GridInstrument(ch))); n != 0 {
			t.Fatalf("channel %d chain has %d effects", ch, n)
		}
	}
	if len(f.e.Chain(engine.Master)) != 0 {
		t.Fatal("master chain touched")
	}
	if got := f.ctl("Bass").btn.Text(); got != "FX 1" {
		t.Fatalf("badge %q, want FX 1", got)
	}
	if f.ctl("Kick").btn.Text() != "FX" {
		t.Fatal("empty chain should show plain FX")
	}
	f.win("Bass", false).ed.add("chorus")
	if got := f.ctl("Bass").btn.Text(); got != "FX 2" {
		t.Fatalf("badge %q, want FX 2", got)
	}
	f.e.SetEffectBypass(engine.Bass, 0, true) // group API still works
	f.ctl("Bass").refresh()
	if got := f.ctl("Bass").btn.Text(); got != "FX 1/2" {
		t.Fatalf("badge %q, want FX 1/2", got)
	}
}

func TestFXKnobAndChoiceInInstrumentWindow(t *testing.T) {
	f := newFXFixture(t)
	test.Tap(f.ctl("Bass").btn)
	ed := f.win("Bass", false).ed
	ed.add("autowah")
	bass := f.e.GridInstrument(engine.ChanBass)

	var knobs []*widgets.Knob
	collect(ed.slots, &knobs)
	if len(knobs) == 0 {
		t.Fatal("no knobs")
	}
	k := knobs[len(knobs)-1] // mix
	k.SetUser(k.Spec().Max)
	spec := f.e.InstrumentChain(bass)
	if spec[0].Params["mix"] != k.Spec().Max {
		t.Fatalf("mix = %v after knob move", spec[0].Params["mix"])
	}
	sel := findSelect(ed, 3)
	if sel == nil {
		t.Fatal("source is no select")
	}
	sel.SetSelected("Manual")
	if got := f.e.InstrumentChain(bass)[0].Params["source"]; got != 2 {
		t.Fatalf("source = %v", got)
	}
	var sliders []*widgets.Slider
	collect(ed.obj, &sliders)
	if len(sliders) != 0 {
		t.Fatal("stacked sliders should be gone")
	}
}

func TestMasterRowFXEditsMasterChain(t *testing.T) {
	f := newFXFixture(t)
	test.Tap(f.ctl("Master").btn)
	w := f.win("Master", false)
	if w == nil || w.win.Title() != "Master — effects" {
		t.Fatal("master window missing")
	}
	w.ed.add("crush")
	if got := f.e.Chain(engine.Master); len(got) != 1 || got[0].Type != "crush" {
		t.Fatalf("master chain %+v", got)
	}
	if n := len(f.e.InstrumentChain(f.e.GridInstrument(engine.ChanBass))); n != 0 {
		t.Fatal("instrument chain touched")
	}
	f.master.vol.SetUser(0.4)
	if got := f.e.Params().Master; got != 0.4 {
		t.Fatalf("master volume = %v", got)
	}
}

func TestChainPowerToggle(t *testing.T) {
	f := newFXFixture(t)
	bass := f.e.GridInstrument(engine.ChanBass)
	c := f.ctl("Bass")
	empty := c.power.col
	test.Tap(c.power)
	if !f.e.InstrumentChainBypass(bass) {
		t.Fatal("toggle should bypass the chain")
	}
	test.Tap(c.power)
	if f.e.InstrumentChainBypass(bass) {
		t.Fatal("toggle should switch the chain back on")
	}
	if err := f.e.SetInstrumentChain(bass, engine.ChainSpec{{Type: "crush"}}); err != nil {
		t.Fatal(err)
	}
	c.refresh()
	if c.power.col != colLEDOn || c.power.col == empty {
		t.Fatal("active non-empty chain should light the LED")
	}
	litBg := c.btn.FillColor()
	test.Tap(c.power)
	if c.power.col != colLEDOff || c.btn.FillColor() == litBg {
		t.Fatal("bypassed chain should look off")
	}
	if c.power.col == empty || c.btn.TextColor() == colFXEmpty {
		t.Fatal("bypassed must differ from empty")
	}
	// master toggles too
	m := f.ctl("Master")
	test.Tap(m.power)
	if !f.e.MasterChainBypass() {
		t.Fatal("master bypass")
	}
}

func TestSpaceTogglesPlayWithFXWindowOpen(t *testing.T) {
	f := newFXFixture(t)
	test.Tap(f.ctl("Bass").btn)
	test.Tap(f.ctl("Bass").btn) // focus again
	w := f.win("Bass", false)
	w.win.Canvas().OnTypedKey()(key(fyne.KeySpace))
	if f.toggles != 1 || !f.e.IsPlaying() {
		t.Fatal("Space in the FX window should start playback")
	}
	w.win.Canvas().OnTypedKey()(key(fyne.KeySpace))
	if f.e.IsPlaying() {
		t.Fatal("Space again should stop")
	}
}

func TestSongReplaceClosesWindows(t *testing.T) {
	f := newFXFixture(t)
	test.Tap(f.ctl("Bass").btn)
	test.Tap(f.ctl("Master").btn)
	if f.hub.count() != 2 {
		t.Fatal("setup")
	}
	newFXHub(f.e, nil) // what a rebuilt body does
	if f.hub.count() != 0 {
		t.Fatal("old windows should close")
	}
}

func TestFXWindowsScreenshots(t *testing.T) {
	dir := os.Getenv("FILOGEN_FX_SHOTS")
	if dir == "" {
		t.Skip("FILOGEN_FX_SHOTS not set")
	}
	f := newFXFixture(t)
	bass := f.e.GridInstrument(engine.ChanBass)
	spec := engine.ChainSpec{{Type: "autowah"}, {Type: "chorus"}}
	if err := f.e.SetInstrumentChain(bass, spec); err != nil {
		t.Fatal(err)
	}
	kick := f.e.GridInstrument(engine.ChanKick)
	_ = f.e.SetInstrumentChain(kick, engine.ChainSpec{{Type: "crush"}})
	_ = f.e.SetInstrumentChainBypass(kick, true)
	_ = f.e.SetInstrumentChain(f.e.GridInstrument(engine.ChanChords), engine.ChainSpec{{Type: "chorus"}, {Type: "vinyl", Bypass: true}})
	refreshFX(f.e)

	shot := func(name string, o fyne.CanvasObject, size fyne.Size) {
		w := test.NewWindow(o)
		defer w.Close()
		w.Resize(size)
		out, err := os.Create(dir + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		_ = png.Encode(out, w.Canvas().Capture())
	}
	ed := newInstrumentChainEditor(f.e, bass)
	shot("ui-fx-window.png", container.NewVScroll(container.NewPadded(ed.obj)), fyne.NewSize(fxWinW, fxWinH))
	m, stop := newMasterRow(f.e)
	defer stop()
	shot("ui-fx-rows.png", container.NewVBox(f.grid.obj, m.obj), fyne.NewSize(1000, 330))
	a := fyne.CurrentApp()
	mw := a.NewWindow("main")
	content, stopMain := Build(mw, f.e)
	defer stopMain()
	shot("ui-main-compact.png", content, fyne.NewSize(1000, 1000))
}
