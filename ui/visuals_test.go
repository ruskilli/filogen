package ui

import (
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
)

const shotDir = "/tmp/claude-1000/s/641846270050/scratchpad"

func TestClipBannerShowsAndHides(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	resets := 0
	b := newClipBanner(func() { resets++ })
	if b.Visible() {
		t.Fatal("banner visible before any over")
	}
	now := time.Now()
	b.set(true, true, 2.4, now)
	if !b.Visible() || b.state != bannerBlinking ||
		!strings.Contains(b.text.Text, "IT IS IN THE RED") || !strings.Contains(b.text.Text, "+2.4 dB") {
		t.Fatalf("blinking banner: visible=%v state=%v text=%q", b.Visible(), b.state, b.text.Text)
	}
	b.set(true, false, 2.4, now.Add(3*time.Second))
	if !b.Visible() || b.state != bannerLatched {
		t.Fatalf("latched banner: visible=%v state=%v", b.Visible(), b.state)
	}
	test.Tap(b)
	if resets != 1 {
		t.Fatalf("tap called reset %d times", resets)
	}
	b.set(false, false, engine.SilenceDB, now.Add(4*time.Second))
	if b.Visible() {
		t.Fatal("banner still visible after the latch cleared")
	}
}

func TestVisualsFollowEngineClip(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	v := newVisuals(e)
	now := time.Now()
	snap := e.Meters()
	snap.Clipped, snap.ClipCount, snap.ClipPeakDB = true, 5, 2.4
	v.apply(snap, now)
	if !v.banner.Visible() {
		t.Fatal("banner should show for a clipping snapshot")
	}
	test.Tap(v.banner) // resets the engine latch and refreshes from it
	if v.banner.Visible() {
		t.Fatal("banner should hide after the reset tap")
	}
}

func TestVisualsStopRedrawingWhenSilent(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	e.Play()
	e.Render(engine.SampleRate)
	v := newVisuals(e)
	now := time.Now()
	v.update(now)
	e.Stop()
	e.Render(engine.SampleRate * 2)
	for i := 1; i <= 400; i++ { // 13 s of simulated 30 fps ticks
		v.update(now.Add(time.Duration(i) * visualsInterval))
	}
	before := v.redraws
	for i := 401; i <= 410; i++ {
		v.update(now.Add(time.Duration(i) * visualsInterval))
	}
	if v.redraws != before {
		t.Fatalf("still redrawing while stopped and silent: %d -> %d", before, v.redraws)
	}
}

func TestVisualsStopTicker(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	v := newVisuals(engine.New())
	stop := v.start()
	stop()
	stop() // idempotent
}

func TestTriggerIndex(t *testing.T) {
	x := make([]float32, scopeFetch)
	for i := range x {
		x[i] = -1
		if i >= 300 {
			x[i] = 1
		}
	}
	if got := triggerIndex(x); got != 300 {
		t.Fatalf("triggerIndex = %d, want 300", got)
	}
}

func saveShot(t *testing.T, w fyne.Window, name string) {
	t.Helper()
	img := w.Canvas().Capture()
	if err := os.MkdirAll(shotDir, 0o755); err != nil {
		t.Skip(err)
	}
	f, err := os.Create(shotDir + "/" + name)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// shot builds the full window on e, lets prep drive the visuals, and saves
// a 1000x720 capture. Each shot uses a fresh window because the test painter
// does not repaint text that changed after its first capture.
func shot(t *testing.T, a fyne.App, e *engine.Engine, name string, prep func(v *visuals, now time.Time)) {
	t.Helper()
	win := a.NewWindow("shot")
	content, stop, v := build(win, e)
	stop() // no live ticker: it would overwrite the state set by prep
	prep(v, time.Now())
	win.SetContent(content)
	win.Resize(fyne.NewSize(1000, 720))
	saveShot(t, win, name)
}

func TestVisualsScreenshots(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	e.Play()
	e.Render(engine.SampleRate * 4)
	settle := func(v *visuals, now time.Time) {
		for i := 0; i <= 10; i++ { // let the spectrum settle onto the signal
			e.Render(1024)
			v.update(now.Add(time.Duration(i) * visualsInterval))
		}
	}
	shot(t, a, e, "ui-visuals.png", settle)
	shot(t, a, e, "ui-visuals-aligned.png", settle)
	showVisuals.set(false)
	shot(t, a, e, "ui-visuals-collapsed.png", settle)
	showVisuals.set(true)
	shot(t, a, e, "ui-visuals-clip.png", func(v *visuals, now time.Time) {
		settle(v, now)
		at := now.Add(11 * visualsInterval)
		snap := e.MetersAt(at)
		snap.MasterPre.L.PeakDB, snap.MasterPre.R.PeakDB = 2.4, 1.9
		snap.MasterPre.L.HoldDB, snap.MasterPre.R.HoldDB = 2.4, 1.9
		snap.MasterPre.L.RMSDB, snap.MasterPre.R.RMSDB = -2.5, -3.1
		snap.MasterPre.Clips = 40
		snap.Clipped, snap.ClipCount, snap.ClipPeakDB = true, 40, 2.4
		snap.GainReductionDB = -3.1
		// 140 ms phases: pick an instant on the bright-red phase of the blink.
		at = time.UnixMilli(at.UnixMilli()/280*280 + 10)
		v.apply(snap, at)
	})
}

// BenchmarkVisualsFrame is one 30 fps tick: engine reads, FFT, and the
// raster generators at their on-screen sizes (the GPU upload is extra).
func BenchmarkVisualsFrame(b *testing.B) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	e.Play()
	e.Render(engine.SampleRate)
	v := newVisuals(e)
	now := time.Now()
	for i := 0; i < b.N; i++ {
		e.Render(1470) // 33 ms of audio so the meters keep moving
		now = now.Add(visualsInterval)
		v.update(now)
		v.strip.draw(420, 60)
		v.masterV.draw(68, 300)
		for _, m := range v.buses {
			m.draw(68, 300)
		}
		v.scope.draw(480, 300)
		v.spectrum.draw(520, 300)
	}
}
