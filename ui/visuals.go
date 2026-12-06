package ui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"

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
// Focusable, and the scope toggle is a plainCheck), so Space keeps toggling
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

	frames    [scopeFetch][2]float32
	lastClips uint64
	lastOver  time.Time
	wasQuiet  bool
	// redraws counts updates that actually repainted (for tests).
	redraws int
}

func newVisuals(e *engine.Engine) *visuals {
	v := &visuals{e: e}
	v.strip = newLevelMeter(true)
	v.masterV = newLevelMeter(false)
	for _, b := range e.Meters().Buses {
		v.buses = append(v.buses, newLevelMeter(false))
		v.busNames = append(v.busNames, b.Name)
	}
	v.scope = newScopeView()
	v.spectrum = newSpectrumView()
	v.banner = newClipBanner(func() {
		e.ResetClip()
		v.update(time.Now())
	})
	v.grText = monoText("", 13, colTextDim)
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

// card is the scope + spectrum + bus meters block.
func (v *visuals) card() fyne.CanvasObject {
	cols := []fyne.CanvasObject{v.column("MST", v.masterV)}
	for i, b := range v.buses {
		name := upper(v.busNames[i])
		if len(name) > 3 {
			name = name[:3]
		}
		cols = append(cols, v.column(name, b))
	}
	meters := container.NewHBox(cols...)
	views := container.NewGridWithColumns(2, v.scope.obj, v.spectrum.obj)
	return container.NewBorder(nil, nil, nil, meters, views)
}

func (v *visuals) column(label string, m *levelMeter) fyne.CanvasObject {
	return container.NewBorder(nil, container.NewCenter(monoText(label, 10, colText)), nil, nil,
		container.NewGridWrap(fyne.NewSize(34, 150), m.obj))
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

// start polls the engine until the returned stop function is called.
func (v *visuals) start() (stop func()) {
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(visualsInterval)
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
						v.update(time.Now())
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
func (v *visuals) update(now time.Time) {
	v.apply(v.e.MetersAt(now), now)
}

// apply repaints from snap and the engine's scope ring.
func (v *visuals) apply(snap engine.MeterSnapshot, now time.Time) {
	if snap.ClipCount != v.lastClips {
		v.lastClips = snap.ClipCount
		v.lastOver = now
	}
	n := v.e.Scope(v.frames[:])
	recent := !v.lastOver.IsZero() && now.Sub(v.lastOver) < overBlinkFor
	st := bannerStateFor(snap.Clipped, recent)
	idle := quiet(snap) && v.spectrum.settled() && st == v.banner.state && st != bannerBlinking
	if idle && v.wasQuiet {
		return
	}
	v.wasQuiet = idle
	v.redraws++

	v.strip.set(snap.MasterPre, snap.Clipped, now)
	v.masterV.set(snap.MasterPre, snap.Clipped, now)
	for i, m := range v.buses {
		if i < len(snap.Buses) {
			m.set(snap.Buses[i].Level, false, now)
		}
	}
	v.banner.set(snap.Clipped, recent, snap.ClipPeakDB, now)
	v.scope.set(v.frames[:n])
	v.spectrum.set(v.frames[:n], now)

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
