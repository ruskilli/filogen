package ui

import (
	"bytes"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/export"
	"github.com/ruskilli/filogen/ui/widgets"
)

func findFade(t *testing.T, win fyne.Window, label string) *widgets.Button {
	t.Helper()
	var b *widgets.Button
	findButton(win.Content(), label, &b)
	if b == nil {
		t.Fatalf("button %q not found", label)
	}
	return b
}

func TestFadeButtonTogglesEngineFade(t *testing.T) {
	win, e, play := newSpaceFixture(t)
	fade := findFade(t, win, fadeStartLabel)
	test.Tap(fade)
	if m, _ := e.FadeState(); m != engine.FadeUp || !e.IsPlaying() {
		t.Fatalf("after first tap: mode %v playing %v", m, e.IsPlaying())
	}
	if fade.Text != fadingInLabel || play.Text != stopLabel {
		t.Fatalf("labels %q %q", fade.Text, play.Text)
	}
	// Tapping during a fade-in turns it into a fade-out.
	test.Tap(fade)
	if m, _ := e.FadeState(); m != engine.FadeDown || fade.Text != fadingOutLabel {
		t.Fatalf("after second tap: mode %v label %q", m, fade.Text)
	}
	// ... and during a fade-out back into a fade-in.
	test.Tap(fade)
	if m, _ := e.FadeState(); m != engine.FadeUp {
		t.Fatalf("after third tap: mode %v", m)
	}
	// The Play button stops immediately and cancels the fade.
	test.Tap(play)
	if m, _ := e.FadeState(); m != engine.FadeNone || e.IsPlaying() {
		t.Fatalf("after Stop: mode %v playing %v", m, e.IsPlaying())
	}
	if fade.Text != fadeStartLabel || play.Text != playLabel {
		t.Fatalf("labels %q %q", fade.Text, play.Text)
	}
}

func TestFadeOutFromSteadyPlayback(t *testing.T) {
	win, e, _ := newSpaceFixture(t)
	e.Play()
	fade := findFade(t, win, fadeStartLabel)
	fade.OnTapped()
	if m, _ := e.FadeState(); m != engine.FadeDown || !e.IsPlaying() {
		t.Fatalf("mode %v playing %v", m, e.IsPlaying())
	}
}

func TestFadeLengthsFromPreferences(t *testing.T) {
	m, _, e, _ := newMenuFixture(t)
	if fadeInSeconds() != 2 || fadeOutSeconds() != 4 {
		t.Fatalf("defaults %v %v", fadeInSeconds(), fadeOutSeconds())
	}
	menu := m.menu.Items[3]
	if menu.Label != "Transport" {
		t.Fatalf("menu %q", menu.Label)
	}
	inMenu, outMenu := menu.Items[0].ChildMenu.Items, menu.Items[1].ChildMenu.Items
	if got, want := labels(inMenu), []string{"1 s", "2 s", "4 s", "8 s", "16 s"}; !eq(got, want) {
		t.Fatalf("fade in presets %v", got)
	}
	inMenu[4].Action()  // 16 s
	outMenu[3].Action() // 8 s
	if fadeInSeconds() != 16 || fadeOutSeconds() != 8 {
		t.Fatalf("stored %v %v", fadeInSeconds(), fadeOutSeconds())
	}
	if fyne.CurrentApp().Preferences().Float(fadeInKey) != 16 {
		t.Fatal("preference not written")
	}
	for i, it := range inMenu {
		if it.Checked != (i == 4) {
			t.Errorf("fade in item %d checked = %v", i, it.Checked)
		}
	}
	for i, it := range outMenu {
		if it.Checked != (i == 3) {
			t.Errorf("fade out item %d checked = %v", i, it.Checked)
		}
	}
	toggleFade(e)
	defer e.Stop()
	if m, _ := e.FadeState(); m != engine.FadeUp {
		t.Fatalf("mode %v", m)
	}
	setFadeSeconds(fadeInKey, defaultFadeIn)
	setFadeSeconds(fadeOutKey, defaultFadeOut)
}

func TestCountInMenuItem(t *testing.T) {
	m, _, e, _ := newMenuFixture(t)
	item := m.menu.Items[3].Items[3]
	if item.Label != "Count-in" || item.Checked {
		t.Fatalf("item %q checked %v", item.Label, item.Checked)
	}
	item.Action()
	if !e.Params().Metronome.CountIn || !item.Checked {
		t.Fatal("count-in not enabled")
	}
	item.Action()
	if e.Params().Metronome.CountIn || item.Checked {
		t.Fatal("count-in not disabled")
	}
}

func TestClickButtonTogglesMetronome(t *testing.T) {
	win, e, _ := newSpaceFixture(t)
	click := findFade(t, win, clickLabel)
	test.Tap(click)
	if !e.Params().Metronome.On {
		t.Fatal("metronome not on")
	}
	if click.Importance != widget.HighImportance {
		t.Fatal("button not lit")
	}
	test.Tap(click)
	if e.Params().Metronome.On {
		t.Fatal("metronome not off")
	}
}

func TestSpaceStaysInstantAndShiftSpaceFades(t *testing.T) {
	win, e, play := newSpaceFixture(t)
	pressSpace(win)
	if !e.IsPlaying() || e.IsFading() || play.Text != stopLabel {
		t.Fatalf("Space: playing %v fading %v", e.IsPlaying(), e.IsFading())
	}
	pressSpace(win)
	if e.IsPlaying() {
		t.Fatal("Space did not stop")
	}
	shiftHeld = func() bool { return true }
	defer func() { shiftHeld = widgets.FineMod }()
	pressSpace(win)
	if m, _ := e.FadeState(); m != engine.FadeUp || !e.IsPlaying() {
		t.Fatalf("Shift+Space: mode %v", m)
	}
	pressSpace(win)
	if m, _ := e.FadeState(); m != engine.FadeDown {
		t.Fatalf("second Shift+Space: mode %v", m)
	}
	shiftHeld = func() bool { return false }
	pressSpace(win) // plain Space stops at once
	if e.IsPlaying() || e.IsFading() {
		t.Fatal("plain Space during a fade-out must stop immediately")
	}
}

func TestFadeButtonDoesNotKeepFocus(t *testing.T) {
	win, e, _ := newSpaceFixture(t)
	fade := findFade(t, win, fadeStartLabel)
	win.Canvas().Focus(fade)
	if win.Canvas().Focused() != nil {
		t.Fatal("fade button kept focus")
	}
	pressSpace(win)
	if !e.IsPlaying() {
		t.Fatal("Space after focusing the fade button should toggle play")
	}
	e.Stop()
}

func TestExportWithFadesAndTailAllFormats(t *testing.T) {
	e := engine.New()
	o := engine.RenderOptions{FadeIn: 0.2, FadeOut: 0.4, Tail: 0.5}
	base := len(e.RenderBars(1))
	want := base + engine.SampleRate/2
	for _, f := range []export.Format{export.WAV, export.MP3, export.PCM} {
		var buf bytes.Buffer
		if err := exportTo(&buf, "x."+f.String(), f, 1, o, e, nil); err != nil {
			t.Fatalf("%v: %v", f, err)
		}
		if buf.Len() == 0 {
			t.Fatalf("%v: empty", f)
		}
		if f == export.PCM && buf.Len() != want*4 {
			t.Fatalf("pcm bytes %d, want %d", buf.Len(), want*4)
		}
	}
	var buf bytes.Buffer
	if err := exportTo(&buf, "x.pcm", export.PCM, 1, o, e, nil); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	for _, i := range []int{0, 1, 2, 3, len(b) - 4, len(b) - 3, len(b) - 2, len(b) - 1} {
		if b[i] != 0 {
			t.Fatalf("edge byte %d = %d", i, b[i])
		}
	}
	// the very first audible sample is far below the unfaded start
	s := func(i int) float64 { return math.Abs(float64(int16(uint16(b[i])|uint16(b[i+1])<<8))) / 32767 }
	if s(200*4) > 0.02 {
		t.Fatalf("start not faded: %v", s(200*4))
	}
}

func TestParseSeconds(t *testing.T) {
	for in, want := range map[string]float64{"": 0, " 2.5 ": 2.5, "0": 0, "6": 6} {
		if got, err := parseSeconds("x", in); err != nil || got != want {
			t.Errorf("%q = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"-1", "abc", "NaN", "Inf", "601"} {
		if _, err := parseSeconds("x", in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}
