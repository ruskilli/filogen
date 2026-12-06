package ui

import (
	"fmt"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/ruskilli/filogen/engine"
)

// absY is the y of o inside the row (o's parent chain is panel -> row).
func plotEdges(p *visPanel, panel fyne.CanvasObject) (top, h float32) {
	return panel.Position().Y + p.plot.Position().Y, p.plot.Size().Height
}

func resetVisState(t *testing.T) {
	t.Helper()
	showVisuals.load()
	t.Cleanup(func() { showVisuals.set(true); showVisuals.listeners = nil })
}

func TestVisualPlotsShareTopAndBottom(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	resetVisState(t)
	e := engine.New()
	v := newVisuals(e)
	win := a.NewWindow("t")
	win.SetContent(v.card())
	for _, size := range []fyne.Size{fyne.NewSize(1000, 500), fyne.NewSize(700, 400), fyne.NewSize(1400, 600)} {
		win.Resize(size)
		type edge struct{ top, h float32 }
		var got []edge
		for _, p := range []*visPanel{v.scope.panel, v.spectrum.panel, v.meters} {
			top, h := plotEdges(p, p.obj)
			got = append(got, edge{top, h})
		}
		if got[0] != got[1] || got[1] != got[2] {
			t.Fatalf("size %v: plot edges differ: %+v", size, got)
		}
		if got[0].h != panelPlotH {
			t.Fatalf("plot height %v, want %v", got[0].h, panelPlotH)
		}
		for _, p := range []*visPanel{v.scope.panel, v.spectrum.panel, v.meters} {
			if p.header.Size().Height != panelHeaderH || p.footer.Size().Height != panelFooterH {
				t.Fatalf("strip heights %v / %v", p.header.Size().Height, p.footer.Size().Height)
			}
			if p.obj.Position().Y != v.scope.panel.obj.Position().Y {
				t.Fatal("panels start at different heights")
			}
		}
		// Equal gutters between the three panels.
		g1 := v.spectrum.panel.obj.Position().X - (v.scope.panel.obj.Position().X + v.scope.panel.obj.Size().Width)
		g2 := v.meters.obj.Position().X - (v.spectrum.panel.obj.Position().X + v.spectrum.panel.obj.Size().Width)
		if g1 != panelGutter || g2 != panelGutter {
			t.Fatalf("gutters %v %v", g1, g2)
		}
	}
}

func TestCollapseTogglesPaneAndPreference(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	resetVisState(t)
	v := newVisuals(engine.New())
	v.card()
	stop := v.start()
	defer stop()
	if !v.body.Visible() || v.paneTitle.Text != "▾ Visuals" || !v.fastTicking() {
		t.Fatal("pane should start expanded and ticking")
	}
	test.Tap(v.bar)
	if v.body.Visible() || v.paneTitle.Text != "▸ Visuals" {
		t.Fatalf("collapsed: body visible=%v title=%q", v.body.Visible(), v.paneTitle.Text)
	}
	if a.Preferences().BoolWithFallback(showVisualsKey, true) {
		t.Fatal("collapsed state not persisted")
	}
	test.Tap(v.bar)
	if !v.body.Visible() || !a.Preferences().BoolWithFallback(showVisualsKey, false) {
		t.Fatal("expanding should show the body and persist")
	}
	// A fresh visuals picks the persisted state up.
	showVisuals.set(false)
	showVisuals.load()
	v2 := newVisuals(engine.New())
	v2.card()
	if v2.body.Visible() {
		t.Fatal("collapsed preference not restored")
	}
}

func TestShowVisualsMenuSyncsWithHeader(t *testing.T) {
	m, _, _, _ := newMenuFixture(t)
	t.Cleanup(func() { showVisuals.set(true); showVisuals.listeners = nil })
	showVisuals.load()
	m.visItem.Checked = showVisuals.shown
	showVisuals.onChange(m.refreshVisuals)
	v := newVisuals(engine.New())
	v.card()
	v.start()()
	showVisuals.onChange(v.applyShown)
	if got := labels(m.menu.Items[2].Items); got[len(got)-1] != "Show visuals" || !m.visItem.Checked {
		t.Fatalf("View = %v checked=%v", got, m.visItem.Checked)
	}
	test.Tap(v.bar)
	if m.visItem.Checked || v.body.Visible() {
		t.Fatal("header collapse should uncheck the menu item")
	}
	m.visItem.Action()
	if !m.visItem.Checked || !v.body.Visible() {
		t.Fatal("menu item should expand the pane and tick itself")
	}
	m.visItem.Action()
	if m.visItem.Checked || v.body.Visible() || v.paneTitle.Text != "▸ Visuals" {
		t.Fatal("menu item should collapse the pane")
	}
}

func TestTickerStopsWhenCollapsed(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	resetVisState(t)
	v := newVisuals(engine.New())
	v.card()
	stop := v.start()
	if !v.fastTicking() {
		t.Fatal("expanded pane should run the fast ticker")
	}
	showVisuals.set(false)
	if v.fastTicking() {
		t.Fatal("fast ticker still running while collapsed")
	}
	if v.tickStop == nil {
		t.Fatal("the slow clip poll should keep running while collapsed")
	}
	before := v.redraws
	v.update(time.Now())
	if v.redraws != before {
		t.Fatal("collapsed update repainted the plots")
	}
	showVisuals.set(true)
	if !v.fastTicking() {
		t.Fatal("expanding should restart the fast ticker")
	}
	stop()
	if v.tickStop != nil {
		t.Fatal("stop should end the ticker")
	}
}

func TestCollapsedClipLED(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	resetVisState(t)
	e := engine.New()
	v := newVisuals(e)
	v.card()
	showVisuals.set(false)
	snap := e.Meters()
	snap.Clipped, snap.ClipCount, snap.ClipPeakDB = true, 3, 1.2
	v.light(snap, time.Now())
	if v.led.FillColor != colOver || !v.banner.Visible() {
		t.Fatal("clip LED and banner should light while collapsed")
	}
}

func TestMetersLayEqualWidthForNChannels(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	for n := 1; n <= engine.MaxBuses+1; n++ {
		var plots, names []fyne.CanvasObject
		for i := 0; i < n; i++ {
			plots = append(plots, canvas.NewRectangle(colBG))
			names = append(names, canvas.NewRectangle(colBG))
		}
		bank := container.New(columnsLayout{meterGap}, plots...)
		foot := container.New(columnsLayout{meterGap}, names...)
		rl := rowLayout{func() int { return n }}
		w := rl.metersW(1000 - 2*panelGutter)
		bank.Resize(fyne.NewSize(w, panelPlotH))
		foot.Resize(fyne.NewSize(w, panelFooterH))
		if min := float32(n)*meterStripMin + float32(n-1)*meterGap; w < min {
			t.Fatalf("n=%d: bank %v narrower than min %v", n, w, min)
		}
		for i, o := range bank.Objects {
			if o.Size().Width != bank.Objects[0].Size().Width || o.Size().Width < meterStripMin {
				t.Fatalf("n=%d strip %d width %v vs %v", n, i, o.Size().Width, bank.Objects[0].Size().Width)
			}
			if foot.Objects[i].Position().X != o.Position().X || foot.Objects[i].Size().Width != o.Size().Width {
				t.Fatalf("n=%d: label %d not under its strip", n, i)
			}
		}
	}
}

func TestVisualsBuildOneStripPerBus(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	for i := 0; i < 12; i++ {
		e.SetBusName(i, fmt.Sprintf("Channel%d", i))
	}
	v := newVisuals(e)
	if len(v.buses) != 12 || len(v.meterLabels) != 13 {
		t.Fatalf("buses %d labels %d", len(v.buses), len(v.meterLabels))
	}
	if got := v.meterLabels[1].Text; got != "CH" {
		t.Fatalf("label %q, want a 2-letter abbreviation for a crowded bank", got)
	}
	win := a.NewWindow("t")
	win.SetContent(v.card())
	win.Resize(fyne.NewSize(1000, 400))
	w0 := v.meterPlot.Objects[0].Size().Width
	for i, o := range v.meterPlot.Objects {
		if o.Size().Width != w0 {
			t.Fatalf("strip %d width %v, want %v", i, o.Size().Width, w0)
		}
	}
	// Bus count changes rebuild the strips.
	for i := 4; i < 12; i++ {
		e.SetBusName(i, "")
	}
	v.apply(e.Meters(), time.Now())
	if len(v.buses) != 4 || len(v.meterPlot.Objects) != 5 {
		t.Fatalf("after shrink: buses %d strips %d", len(v.buses), len(v.meterPlot.Objects))
	}
}

func TestSilentChannelMeterDims(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := engine.New()
	v := newVisuals(e)
	if len(v.buses) < 3 {
		t.Fatalf("default song has %d buses", len(v.buses))
	}
	now := time.Now()
	v.apply(e.Meters(), now)
	for i, m := range v.buses {
		if m.dim {
			t.Fatalf("bus %d dimmed with nothing muted", i)
		}
	}
	e.SetChannelMute(1, true)
	v.apply(e.Meters(), now)
	for i, m := range v.buses {
		if m.dim != (i == 1) {
			t.Fatalf("muted ch1: bus %d dim=%v", i, m.dim)
		}
	}
	if v.meterLabels[2].Color != colTextDim || v.meterLabels[1].Color != colText {
		t.Fatal("the label of a dimmed strip should dim too")
	}
	e.SetChannelMute(1, false)
	e.SetChannelSolo(2, true)
	v.apply(e.Meters(), now)
	for i, m := range v.buses {
		if m.dim != (i != 2) {
			t.Fatalf("solo ch2: bus %d dim=%v", i, m.dim)
		}
	}
	e.ClearSolo()
	v.apply(e.Meters(), now)
	if v.buses[0].dim || v.masterV.dim {
		t.Fatal("dim should clear with the solo")
	}
	// The dimmed raster really is darker.
	m := newLevelMeter(false)
	lit := engine.Channel{RMSDB: -6, PeakDB: -6, HoldDB: -6}
	m.lv = engine.Level{L: lit, R: lit}
	total := func() (n uint32) {
		img := m.draw(34, 150)
		for y := 0; y < 150; y++ {
			r, g, b, _ := img.At(10, y).RGBA()
			n += r + g + b
		}
		return n
	}
	bright := total()
	m.dim = true
	if dimmed := total(); dimmed >= bright {
		t.Fatalf("dimmed meter should be darker: %d vs %d", dimmed, bright)
	}
}

func TestSharedColourScale(t *testing.T) {
	if scaleColor(-60) != colGreen || scaleColor(0) != colOver || scaleColor(-0.01) == colGreen {
		t.Fatal("scale should run green to red at 0 dB")
	}
	if segColor(-10) != scaleColor(-10) {
		t.Fatal("meter and spectrum share one scale")
	}
}
