package ui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
)

// Visuals: level meters, oscilloscope, spectrum analyser and the clip
// warning. The widgets (meters.go, scope.go, spectrum.go) are self-contained
// and take their data through set methods; visuals below is the hub that
// polls the engine at ~30 fps and feeds them, so they can be docked anywhere.
// Rendering is done in canvas.Raster images drawn pixel by pixel into a
// reused buffer, which keeps the cost to one texture upload per widget.
//
// Nothing here takes keyboard focus (the only tappable, clipBanner, is not
// Focusable, and the scope toggle is a widgets.Check), so Space keeps toggling
// playback (see space.go).

const (
	visualsInterval = 33 * time.Millisecond
	// overBlinkFor is how long the clip banner blinks after the last over.
	overBlinkFor = 2 * time.Second
	scopeWindow  = 2048 // frames drawn by the oscilloscope
	scopeFetch   = 4096 // frames fetched so a trigger point can be searched for
)

// Retro palette.
var (
	colBG       = color.RGBA{9, 13, 11, 255}
	colGrid     = color.RGBA{28, 44, 34, 255}
	colGreen    = color.RGBA{46, 214, 92, 255}
	colYellow   = color.RGBA{236, 208, 44, 255}
	colRed      = color.RGBA{226, 44, 44, 255}
	colOver     = color.RGBA{255, 24, 24, 255}
	colText     = color.RGBA{150, 200, 165, 255}
	colTextDim  = color.RGBA{70, 100, 80, 255}
	colWhite    = color.RGBA{236, 240, 236, 255}
	colWarnBG   = color.RGBA{190, 0, 0, 255}
	colWarnDark = color.RGBA{58, 6, 6, 255}
)

func mix(a, b color.RGBA, k float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-k) + float64(y)*k + 0.5) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

func monoText(s string, size float32, c color.Color) *canvas.Text {
	t := canvas.NewText(s, c)
	t.TextStyle = fyne.TextStyle{Monospace: true}
	t.TextSize = size
	return t
}

// rasterBuf hands out one reused, cleared image per size.
type rasterBuf struct{ img *image.RGBA }

func (r *rasterBuf) frame(w, h int, bg color.RGBA) *image.RGBA {
	w, h = max(w, 1), max(h, 1)
	if r.img == nil || r.img.Rect.Dx() != w || r.img.Rect.Dy() != h {
		r.img = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	fillRect(r.img, 0, 0, w, h, bg)
	return r.img
}

// fillRect paints [x0,x1) x [y0,y1), clipped to the image.
func fillRect(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	b := img.Rect
	x0, y0, x1, y1 = max(x0, b.Min.X), max(y0, b.Min.Y), min(x1, b.Max.X), min(y1, b.Max.Y)
	for y := y0; y < y1; y++ {
		o := img.PixOffset(x0, y)
		for x := x0; x < x1; x++ {
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c.R, c.G, c.B, 255
			o += 4
		}
	}
}

// visuals owns every visual widget and the polling that feeds them.
type visuals struct {
	e *engine.Engine

	strip    *levelMeter // compact horizontal master meter (transport row)
	masterV  *levelMeter // vertical master meter (card)
	buses    []*levelMeter
	busNames []string
	scope    *scopeView
	spectrum *spectrumView
	banner   *clipBanner
	grText   *canvas.Text

	// Layout (vispane.go): the meter bank's two strips, the panels and the
	// collapsible pane around them.
	meterPlot, meterFoot *fyne.Container
	meterLabels          []*canvas.Text
	meters               *visPanel
	row                  *fyne.Container
	paneTitle            *canvas.Text
	bar                  *tapBar
	led                  *canvas.Rectangle
	body                 *fyne.Container
	pane                 *fyne.Container
	shown                bool

	// ticker state: tickStop stops the running poll; tickFast says whether it
	// is the full-rate visual refresh (expanded) or the slow clip poll.
	running  bool
	tickStop func()
	tickFast bool
	unsub    func()

	frames    [scopeFetch][2]float32
	lastClips uint64
	lastOver  time.Time
	wasQuiet  bool
	// redraws counts updates that actually repainted (for tests).
	redraws int
}

func newVisuals(e *engine.Engine) *visuals {
	v := &visuals{e: e, shown: showVisuals.shown}
	v.strip = newLevelMeter(true)
	v.masterV = newLevelMeter(false)
	v.scope = newScopeView()
	v.spectrum = newSpectrumView()
	v.banner = newClipBanner(func() {
		e.ResetClip()
		v.update(time.Now())
	})
	v.grText = monoText("", 13, colTextDim)
	v.buildMeters()
	v.update(time.Now())
	return v
}

// transportStrip is the compact master meter, the clip banner and the
// limiter gain-reduction readout, for the transport area.
func (v *visuals) transportStrip() fyne.CanvasObject {
	meter := container.NewGridWrap(fyne.NewSize(210, 30), v.strip.obj)
	banner := container.NewGridWrap(fyne.NewSize(360, 30), v.banner)
	v.banner.relayout = banner.Refresh
	return container.NewHBox(
		container.NewCenter(monoText("MASTER", 11, colText)), meter,
		banner,
		container.NewCenter(v.grText),
	)
}

// abbrev shortens a bus name for a meter label; wider banks get shorter
// labels.
func abbrev(name string, strips int) string {
	n := 3
	if strips > 10 {
		n = 2
	}
	name = upper(name)
	if len(name) > n {
		name = name[:n]
	}
	return name
}

// buildMeters (re)creates the bus meters from the engine's bus names and
// fills the meter panel's plot and footer strips, one equal-width column per
// strip (master first).
func (v *visuals) buildMeters() {
	names := []string{}
	for _, b := range v.e.Meters().Buses {
		names = append(names, b.Name)
	}
	v.busNames = names
	v.buses = nil
	plots := []fyne.CanvasObject{v.masterV.obj}
	for range names {
		m := newLevelMeter(false)
		v.buses = append(v.buses, m)
		plots = append(plots, m.obj)
	}
	n := len(plots)
	v.meterLabels = nil
	foot := []fyne.CanvasObject{}
	for i := 0; i < n; i++ {
		name := "MST"
		if i > 0 {
			name = abbrev(names[i-1], n)
		}
		t := monoText(name, 10, colText)
		v.meterLabels = append(v.meterLabels, t)
		foot = append(foot, container.NewCenter(t))
	}
	if v.meters == nil {
		v.meterPlot = container.New(columnsLayout{meterGap}, plots...)
		v.meterFoot = container.New(columnsLayout{meterGap}, foot...)
		v.meters = newPanel("LEVELS", nil, v.meterPlot, v.meterFoot)
		return
	}
	v.meterPlot.Objects, v.meterFoot.Objects = plots, foot
	v.meterPlot.Refresh()
	v.meterFoot.Refresh()
	if v.row != nil {
		v.row.Refresh()
	}
}

// card is the collapsible Visuals pane: a header bar (toggle, clip LED) over
// the scope, spectrum and meter panels.
func (v *visuals) card() fyne.CanvasObject {
	v.row = container.New(rowLayout{func() int { return len(v.buses) + 1 }},
		v.scope.obj, v.spectrum.obj, v.meters.obj)
	v.paneTitle = monoText("", 13, colWhite)
	v.paneTitle.TextStyle = fyne.TextStyle{Bold: true}
	v.led = canvas.NewRectangle(mix(colBG, colRed, 0.12))
	v.led.CornerRadius = 2
	led := container.NewGridWrap(fyne.NewSize(18, 8), v.led)
	v.bar = newTapBar(container.NewBorder(nil, nil, v.paneTitle, container.NewCenter(led), nil), func() {
		showVisuals.set(!showVisuals.shown)
	})
	v.body = container.NewPadded(v.row)
	v.pane = container.NewVBox(v.bar, v.body)
	v.applyShown()
	return widget.NewCard("", "", v.pane)
}

// applyShown shows or hides the body per showVisuals and switches the ticker
// between the full-rate refresh and the slow clip poll.
func (v *visuals) applyShown() {
	v.shown = showVisuals.shown
	if v.paneTitle != nil {
		if v.shown {
			v.paneTitle.Text = "\u25be Visuals"
			v.body.Show()
		} else {
			v.paneTitle.Text = "\u25b8 Visuals"
			v.body.Hide()
		}
		v.paneTitle.Refresh()
		v.pane.Refresh()
	}
	if v.shown {
		v.wasQuiet = false // repaint what was skipped while collapsed
		v.update(time.Now())
	}
	v.retick()
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

// collapsedInterval is the slow poll that keeps the clip indicators alive
// while the pane is collapsed.
const collapsedInterval = 250 * time.Millisecond

// start polls the engine until the returned stop function is called: at the
// full rate while the pane is expanded, and only a slow clip poll (no FFT,
// no scope, no plot painting) while collapsed.
func (v *visuals) start() (stop func()) {
	v.running = true
	v.unsub = showVisuals.onChange(v.applyShown)
	v.retick()
	return func() {
		if !v.running {
			return
		}
		v.running = false
		v.unsub()
		v.stopTick()
	}
}

func (v *visuals) stopTick() {
	if v.tickStop != nil {
		v.tickStop()
		v.tickStop = nil
	}
}

// retick restarts the poll at the rate the current state calls for.
func (v *visuals) retick() {
	v.stopTick()
	if !v.running {
		return
	}
	v.tickFast = v.shown
	iv := visualsInterval
	if !v.shown {
		iv = collapsedInterval
	}
	v.tickStop = tickEvery(iv, func() { v.update(time.Now()) })
}

// tickEvery calls fn on the UI goroutine every d until the returned stop.
func tickEvery(d time.Duration, fn func()) (stop func()) {
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				fyne.Do(func() {
					select {
					case <-done:
					default:
						fn()
					}
				})
			}
		}
	}()
	return func() {
		select {
		case <-done:
		default:
			close(done)
		}
	}
}

// fastTicking reports whether the full-rate visual refresh is running.
func (v *visuals) fastTicking() bool { return v.tickStop != nil && v.tickFast }

// quiet reports whether nothing on screen is moving: no signal anywhere.
func quiet(s engine.MeterSnapshot) bool {
	lv := []engine.Level{s.MasterPre, s.MasterPost}
	for _, b := range s.Buses {
		lv = append(lv, b.Level)
	}
	for _, l := range lv {
		for _, c := range []engine.Channel{l.L, l.R} {
			if c.RMSDB > -90 || c.PeakDB > -90 || c.HoldDB > -90 {
				return false
			}
		}
	}
	return s.GainReductionDB == 0
}

// update reads the engine and repaints. It must run on the UI goroutine.
// Collapsed, it only refreshes the clip indicators.
func (v *visuals) update(now time.Time) {
	if !v.shown {
		v.light(v.e.MetersAt(now), now)
		return
	}
	v.apply(v.e.MetersAt(now), now)
}

// trackClip notes new overs and reports whether one happened recently.
func (v *visuals) trackClip(snap engine.MeterSnapshot, now time.Time) bool {
	if snap.ClipCount != v.lastClips {
		v.lastClips = snap.ClipCount
		v.lastOver = now
	}
	return !v.lastOver.IsZero() && now.Sub(v.lastOver) < overBlinkFor
}

// headline updates the always-visible indicators: transport meter, clip
// banner, pane LED and the gain-reduction readout.
func (v *visuals) headline(snap engine.MeterSnapshot, recent bool, now time.Time) {
	v.strip.set(snap.MasterPre, snap.Clipped, now)
	v.banner.set(snap.Clipped, recent, snap.ClipPeakDB, now)
	if v.led != nil {
		led := mix(colBG, colRed, 0.12)
		switch bannerStateFor(snap.Clipped, recent) {
		case bannerBlinking:
			led = colOver
		case bannerLatched:
			led = mix(colBG, colRed, 0.5)
		}
		if v.led.FillColor != led {
			v.led.FillColor = led
			v.led.Refresh()
		}
	}
	gr := snap.GainReductionDB
	v.grText.Text = fmt.Sprintf("GR %5.1f dB", gr)
	switch {
	case gr <= -6:
		v.grText.Color = colOver
	case gr <= -0.5:
		v.grText.Color = colYellow
	default:
		v.grText.Color = colTextDim
	}
	v.grText.Refresh()
}

// light is the collapsed-pane refresh: indicators only.
func (v *visuals) light(snap engine.MeterSnapshot, now time.Time) {
	v.headline(snap, v.trackClip(snap, now), now)
}

// busChannel maps bus i to its mute/solo channel: bus i meters instrument i,
// which is channel i (the channels gridRowChannel names are 0..4 in the
// same order).
func busChannel(i int) int { return i }

// syncBuses rebuilds the meters when the bus count changed and dims the
// strips of silent channels. It reports whether anything changed.
func (v *visuals) syncBuses(snap engine.MeterSnapshot) (changed bool) {
	if len(snap.Buses) != len(v.buses) {
		v.buildMeters()
		changed = true
	}
	for i, m := range v.buses {
		dim := !v.e.ChannelAudible(busChannel(i))
		if m.dim != dim {
			changed = true
		}
		m.SetDim(dim)
		if i+1 < len(v.meterLabels) {
			col := colText
			if dim {
				col = colTextDim
			}
			if v.meterLabels[i+1].Color != col {
				v.meterLabels[i+1].Color = col
				v.meterLabels[i+1].Refresh()
			}
		}
	}
	return changed
}

// apply repaints from snap and the engine's scope ring.
func (v *visuals) apply(snap engine.MeterSnapshot, now time.Time) {
	recent := v.trackClip(snap, now)
	st := bannerStateFor(snap.Clipped, recent)
	dimChanged := v.syncBuses(snap)
	idle := quiet(snap) && v.spectrum.settled() && st == v.banner.state && st != bannerBlinking && !dimChanged
	if idle && v.wasQuiet {
		return
	}
	v.wasQuiet = idle
	v.redraws++

	n := v.e.Scope(v.frames[:])
	v.masterV.set(snap.MasterPre, snap.Clipped, now)
	for i, m := range v.buses {
		if i < len(snap.Buses) {
			m.set(snap.Buses[i].Level, false, now)
		}
	}
	v.headline(snap, recent, now)
	v.scope.set(v.frames[:n])
	v.spectrum.set(v.frames[:n], now)
}
