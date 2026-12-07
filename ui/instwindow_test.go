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

func (f *fxFixture) openInst(t *testing.T, row string) *fxWindow {
	t.Helper()
	fxCtlsMu.Lock()
	var tgt fxTarget
	for _, c := range fxCtls[f.e] {
		if c.t.name == row {
			tgt = c.t
			tgt.instrument = true
		}
	}
	fxCtlsMu.Unlock()
	w := f.hub.open(tgt)
	if w == nil || w.inst == nil {
		t.Fatalf("no instrument window for %s", row)
	}
	return w
}

func TestInstrumentWindowOpensForRowInstrument(t *testing.T) {
	f := newFXFixture(t)
	w := f.openInst(t, "Bass")
	if w.win.Title() != "Bass — instrument" || w.inst.id != f.e.GridInstrument(engine.ChanBass) {
		t.Fatalf("window %q editing %d", w.win.Title(), w.inst.id)
	}
	if f.hub.open(w.t) != w || f.hub.count() != 1 {
		t.Fatal("second open must reuse the window")
	}
	// an FX window of the same row is a separate window
	test.Tap(f.ctl("Bass").btn)
	if f.hub.count() != 2 {
		t.Fatal("FX and instrument windows are separate")
	}
	w.win.Canvas().OnTypedKey()(key(fyne.KeyEscape))
	if f.win("Bass", true) != nil {
		t.Fatal("Esc should close")
	}
}

func TestInstrumentKnobChangesParam(t *testing.T) {
	f := newFXFixture(t)
	w := f.openInst(t, "Bass")
	bass := w.inst.id
	var knobs []*widgets.Knob
	collect(w.inst.params, &knobs)
	if len(knobs) < 5 {
		t.Fatalf("got %d knobs for bass", len(knobs))
	}
	infos := engine.InstrumentParamInfo("bass")
	// knobs follow the non-choice params in order: cutoff first
	k := knobs[0]
	if k.Spec().Min != infos[1].Min || !k.Spec().Log {
		t.Fatalf("cutoff knob spec %+v", k.Spec())
	}
	k.SetUser(1000)
	if got := f.e.InstrumentParams(bass)["cutoff"]; got != 1000 {
		t.Fatalf("cutoff = %v", got)
	}
}

func TestInstrumentChoiceIsSelect(t *testing.T) {
	f := newFXFixture(t)
	w := f.openInst(t, "Bass")
	var sels []*widgets.Select
	collect(w.inst.params, &sels)
	if len(sels) != 2 || len(sels[0].Options) != 4 || sels[0].Selected != "Saw" {
		t.Fatalf("waveform select: %+v", sels)
	}
	if g := sels[1]; len(g.Options) != 3 || g.Selected != "Off" || g.Options[1] != "Legato" || g.Options[2] != "Always" {
		t.Fatalf("glide select: %+v", g)
	}
	sels[1].SetSelected("Legato")
	if got := f.e.InstrumentParams(w.inst.id)["glide"]; got != float64(engine.GlideLegato) {
		t.Fatalf("glide = %v", got)
	}
	sels[0].SetSelected("Square")
	if got := f.e.InstrumentParams(w.inst.id)["waveform"]; got != float64(engine.Square) {
		t.Fatalf("waveform = %v", got)
	}
}

func TestInstrumentTypeSwapRebuildsParams(t *testing.T) {
	f := newFXFixture(t)
	w := f.openInst(t, "Chord")
	id := w.inst.id
	if err := f.e.SetInstrumentChain(id, engine.ChainSpec{{Type: "chorus"}}); err != nil {
		t.Fatal(err)
	}
	var before []*widgets.Knob
	collect(w.inst.params, &before)
	w.inst.picker.SetSelected("Keys / epiano")
	if got := f.e.InstrumentType(id); got != "epiano" {
		t.Fatalf("type = %q", got)
	}
	if f.e.GridInstrument(engine.ChanChords) != id {
		t.Fatal("the chords row must keep its instrument")
	}
	if len(f.e.InstrumentChain(id)) != 1 {
		t.Fatal("effect chain must survive a type swap")
	}
	want := 0
	for _, ps := range engine.InstrumentParamInfo("epiano") {
		if len(ps.Choices) == 0 {
			want++
		}
	}
	var after []*widgets.Knob
	collect(w.inst.params, &after)
	if len(after) != want || w.inst.picker.Selected != "Keys / epiano" {
		t.Fatalf("knobs %d (want %d), picker %q", len(after), want, w.inst.picker.Selected)
	}
	// a drum row can swap too, and the grid keeps playing that instrument
	k := f.openInst(t, "Kick")
	k.inst.picker.SetSelected("Drums / clap")
	if f.e.InstrumentType(k.inst.id) != "clap" || f.e.GridInstrument(engine.ChanKick) != k.inst.id {
		t.Fatal("kick row should now play the clap instrument")
	}
	f.e.UpdatePattern(func(p *engine.Pattern) { p.Kick[3] = !p.Kick[3] }) // rewrite the grid
	for _, in := range f.e.Song().Instruments {
		if in.Type == engine.TypeKick {
			t.Fatal("grid re-created a kick instrument after the swap")
		}
	}
}

func TestInstrumentTypeOptionsCoverEveryType(t *testing.T) {
	opts, byOpt := instTypeOptions()
	if len(opts) != len(engine.InstrumentTypes()) {
		t.Fatalf("%d options for %d types", len(opts), len(engine.InstrumentTypes()))
	}
	if byOpt["Mallets / marimba"] != "marimba" || byOpt["Strings / guitar"] != "guitar" {
		t.Fatalf("grouping: %v", opts)
	}
}

func TestSpaceTogglesPlayWithInstrumentWindowOpen(t *testing.T) {
	f := newFXFixture(t)
	w := f.openInst(t, "Bass")
	w.win.Canvas().OnTypedKey()(key(fyne.KeySpace))
	if !f.e.IsPlaying() {
		t.Fatal("Space in the instrument window should start playback")
	}
	w.win.Canvas().OnTypedKey()(key(fyne.KeySpace))
}

func TestInstrumentWindowScreenshots(t *testing.T) {
	dir := os.Getenv("FILOGEN_FX_SHOTS")
	if dir == "" {
		t.Skip("FILOGEN_FX_SHOTS not set")
	}
	f := newFXFixture(t)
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
	b := f.openInst(t, "Bass")
	shot("ui-inst-bass.png", container.NewVScroll(container.NewPadded(newInstEditor(f.e, b.inst.id).obj)), fyne.NewSize(fxWinW, 400))
	c := f.openInst(t, "Chord")
	c.inst.picker.SetSelected("Keys / epiano")
	shot("ui-inst-epiano.png", container.NewVScroll(container.NewPadded(newInstEditor(f.e, c.inst.id).obj)), fyne.NewSize(fxWinW, 520))
}
