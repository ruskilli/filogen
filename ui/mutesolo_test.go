package ui

import (
	"image/png"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
)

func stripsOf(e *engine.Engine) []*strip {
	stripsMu.Lock()
	defer stripsMu.Unlock()
	return strips[e]
}

func stripFor(e *engine.Engine, ch int) *strip {
	for _, s := range stripsOf(e) {
		if s.ch == ch {
			return s
		}
	}
	return nil
}

func TestMuteSoloButtonsToggleEngineAndDim(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	g := newStepGrid(e, func() {})
	w := test.NewWindow(g.obj)
	defer w.Close()

	kick, snare := stripFor(e, engine.ChanKick), stripFor(e, engine.ChanSnare)
	if kick == nil || snare == nil || kick.label == nil {
		t.Fatal("grid rows should have strips")
	}
	test.Tap(kick.m)
	if !e.ChannelMute(engine.ChanKick) || !kick.m.On() {
		t.Fatal("M should mute the kick channel")
	}
	if kick.label.Importance != widget.LowImportance {
		t.Fatal("muted row label should dim")
	}
	test.Tap(snare.s)
	if !e.ChannelSolo(engine.ChanSnare) || !snare.s.On() {
		t.Fatal("S should solo the snare channel")
	}
	hat := stripFor(e, engine.ChanHat)
	if hat.label.Importance != widget.LowImportance {
		t.Fatal("unsoloed rows dim while another is soloed")
	}
	if snare.label.Importance == widget.LowImportance {
		t.Fatal("the soloed row stays lit")
	}
	test.Tap(snare.s)
	test.Tap(kick.m)
	if hat.label.Importance == widget.LowImportance || e.ChannelMute(0) || e.ChannelSolo(1) {
		t.Fatal("toggling back should restore")
	}
}

func TestKnobsUpdateEngine(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	g := newStepGrid(e, func() {})
	w := test.NewWindow(g.obj)
	defer w.Close()
	s := stripFor(e, engine.ChanBass)
	s.vol.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DY: 35 /* a quarter of the knob's 140px sweep */}})
	if v := e.ChannelVolume(engine.ChanBass); v >= 1 {
		t.Fatalf("volume knob down should lower gain, got %v", v)
	}
	s.pan.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.Delta{DY: -1}})
	if p := e.ChannelPan(engine.ChanBass); p >= 0 {
		t.Fatalf("pan knob should move left, got %v", p)
	}
	s.vol.DoubleTapped(nil)
	if e.ChannelVolume(engine.ChanBass) != 1 {
		t.Fatal("double tap resets engine volume")
	}
	if panSpec.Format(-0.25) != "L25" || panSpec.Format(0) != "C" || panSpec.Format(0.4) != "R40" {
		t.Fatal("pan format")
	}
	if volSpec.Format(-3) != "-3.0 dB" {
		t.Fatal("vol format")
	}
}

type shortcutRecorder struct {
	fyne.Canvas
	got map[string]func(fyne.Shortcut)
}

func (r *shortcutRecorder) AddShortcut(s fyne.Shortcut, h func(fyne.Shortcut)) {
	r.got[s.ShortcutName()] = h
}

func TestMuteSoloShortcuts(t *testing.T) {
	e := engine.New()
	r := &shortcutRecorder{got: map[string]func(fyne.Shortcut){}}
	installMuteSoloShortcuts(r, e)
	mute := &desktop.CustomShortcut{KeyName: fyne.Key2, Modifier: fyne.KeyModifierControl}
	solo := &desktop.CustomShortcut{KeyName: fyne.Key3, Modifier: fyne.KeyModifierControl | fyne.KeyModifierShift}
	r.got[mute.ShortcutName()](mute)
	r.got[solo.ShortcutName()](solo)
	if !e.ChannelMute(1) || !e.ChannelSolo(2) {
		t.Fatal("Ctrl+2 mutes channel 2, Ctrl+Shift+3 solos channel 3")
	}
	r.got[mute.ShortcutName()](mute)
	if e.ChannelMute(1) {
		t.Fatal("toggle off")
	}
}

func TestMuteSoloScreenshot(t *testing.T) {
	p := os.Getenv("FILOGEN_MS_SHOT")
	if p == "" {
		t.Skip("set FILOGEN_MS_SHOT to a PNG path")
	}
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	e.SetChannelVolume(engine.ChanKick, 0.35)
	e.SetChannelVolume(engine.ChanSnare, 1.3)
	e.SetChannelVolume(engine.ChanBass, 0.7)
	e.SetChannelPan(engine.ChanSnare, 0.4)
	e.SetChannelPan(engine.ChanChords, -0.25)
	e.SetChannelPan(engine.ChanBass, 0)
	e.SetChannelMute(engine.ChanKick, true)
	e.SetChannelSolo(engine.ChanBass, true)
	g := newStepGrid(e, func() {})
	w := test.NewWindow(g.obj)
	defer w.Close()
	w.Resize(fyne.NewSize(1000, 280))
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_ = png.Encode(f, w.Canvas().Capture())
}
