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

// Meter scale and segment size, in dBFS.
const (
	meterMinDB = -60.0
	meterMaxDB = 3.0
	meterSegDB = 1.5
)

// levelMeter is a segmented stereo bar meter: green to -12 dBFS, yellow to
// -3, red from -3 to 0 and a bright-red zone above 0 that lights from the
// peak (so an over is visible even when the RMS is low). The bar is the RMS,
// the thin white line the peak and the coloured tick the peak hold. A clip LED
// sits at the top (left to right, at the end, when horizontal).
type levelMeter struct {
	obj        *canvas.Raster
	horizontal bool
	buf        rasterBuf

	lv        engine.Level
	dim       bool // the channel is effectively silent (muted, or not soloed)
	latched   bool
	lastClips uint64
	lastClip  time.Time
	now       time.Time
}

func newLevelMeter(horizontal bool) *levelMeter {
	m := &levelMeter{horizontal: horizontal}
	m.lv.L = engine.Channel{RMSDB: engine.SilenceDB, PeakDB: engine.SilenceDB, HoldDB: engine.SilenceDB}
	m.lv.R = m.lv.L
	m.obj = canvas.NewRaster(m.draw)
	m.obj.SetMinSize(fyne.NewSize(24, 24))
	return m
}

// set shows a reading; latched keeps the clip LED lit (the master's latch).
func (m *levelMeter) set(lv engine.Level, latched bool, now time.Time) {
	if lv.Clips != m.lastClips {
		m.lastClips = lv.Clips
		m.lastClip = now
	}
	m.lv, m.latched, m.now = lv, latched, now
	m.obj.Refresh()
}

// scaleColor is the colour scale shared by the meters and the spectrum:
// green, through yellow, to red at 0 dBFS and bright red above.
func scaleColor(db float64) color.RGBA {
	switch {
	case db >= 0:
		return colOver
	case db < -24:
		return colGreen
	case db < -9:
		return mix(colGreen, colYellow, (db+24)/15)
	}
	return mix(colYellow, colRed, (db+9)/9)
}

// holdColor is the peak-hold tick colour, shared by the meters and the
// spectrum caps.
func holdColor(db float64) color.RGBA { return mix(scaleColor(db), colWhite, 0.4) }

// holdThick is the peak-hold tick thickness for a plot length in pixels.
func holdThick(length int) int { return max(2, length/70) }

func segColor(lo float64) color.RGBA { return scaleColor(lo) }

// SetDim dims the meter (a silent channel) and repaints when it changed.
func (m *levelMeter) SetDim(dim bool) {
	if m.dim != dim {
		m.dim = dim
		m.obj.Refresh()
	}
}

// frameBorder outlines a plot with a 1px grid-coloured frame.
func frameBorder(img *image.RGBA) {
	b := img.Rect
	fillRect(img, b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+1, colGrid)
	fillRect(img, b.Min.X, b.Max.Y-1, b.Max.X, b.Max.Y, colGrid)
	fillRect(img, b.Min.X, b.Min.Y, b.Min.X+1, b.Max.Y, colGrid)
	fillRect(img, b.Max.X-1, b.Min.Y, b.Max.X, b.Max.Y, colGrid)
}

// dimImage fades img towards the background.
func dimImage(img *image.RGBA) {
	for i := 0; i+3 < len(img.Pix); i += 4 {
		img.Pix[i] = uint8((int(img.Pix[i])*35 + int(colBG.R)*65) / 100)
		img.Pix[i+1] = uint8((int(img.Pix[i+1])*35 + int(colBG.G)*65) / 100)
		img.Pix[i+2] = uint8((int(img.Pix[i+2])*35 + int(colBG.B)*65) / 100)
	}
}

func (m *levelMeter) draw(w, h int) image.Image {
	img := m.buf.frame(w, h, colBG)
	cross, along := w, h
	if m.horizontal {
		cross, along = h, w
	}
	led := max(4, cross*3/5)
	length := along - led
	gap := max(1, cross/14)
	barW := (cross - gap*3) / 2
	pos := func(db float64) int {
		return int((min(max(db, meterMinDB), meterMaxDB) - meterMinDB) / (meterMaxDB - meterMinDB) * float64(length))
	}
	// Vertical: along runs bottom (0) to top (length); horizontal: left to right.
	paint := func(a0, a1, c0, c1 int, col color.RGBA) {
		if m.horizontal {
			fillRect(img, a0, c0, a1, c1, col)
		} else {
			fillRect(img, c0, h-a1, c1, h-a0, col)
		}
	}
	for c, ch := range [2]engine.Channel{m.lv.L, m.lv.R} {
		c0 := gap + c*(barW+gap)
		c1 := c0 + barW
		for lo := meterMinDB; lo < meterMaxDB-1e-9; lo += meterSegDB {
			col := segColor(lo)
			lit := ch.RMSDB >= lo
			if lo >= 0 {
				lit = ch.PeakDB >= lo
			}
			if !lit {
				k := 0.16
				if lo >= 0 {
					k = 0.28
				}
				col = mix(colBG, col, k)
			}
			a0, a1 := pos(lo)+max(1, length/160), pos(lo+meterSegDB)-max(1, length/160)
			if a1 <= a0 {
				a1 = a0 + 1
			}
			paint(a0, a1, c0, c1, col)
		}
		if ch.PeakDB > meterMinDB {
			p := pos(ch.PeakDB)
			paint(p, p+max(1, length/120), c0, c1, colWhite)
		}
		if ch.HoldDB > meterMinDB {
			p := pos(ch.HoldDB)
			paint(p, p+holdThick(length), c0, c1, holdColor(ch.HoldDB))
		}
	}
	// Clip LED: bright while overs are fresh, dark red once only latched.
	ledCol := mix(colBG, colRed, 0.12)
	switch {
	case !m.lastClip.IsZero() && m.now.Sub(m.lastClip) < overBlinkFor:
		ledCol = colOver
	case m.latched:
		ledCol = mix(colBG, colRed, 0.5)
	}
	paint(length+2, along, gap, cross-gap, ledCol)
	if m.dim {
		dimImage(img)
	}
	if !m.horizontal {
		frameBorder(img)
	}
	return img
}

// bannerState is what the clip banner shows.
type bannerState int

const (
	bannerOK       bannerState = iota // hidden
	bannerLatched                     // an over happened earlier; click to reset
	bannerBlinking                    // an over happened within overBlinkFor
)

func bannerStateFor(clipped, recent bool) bannerState {
	switch {
	case !clipped:
		return bannerOK
	case recent:
		return bannerBlinking
	}
	return bannerLatched
}

// clipBanner is the "IT IS IN THE RED" warning. It is shown only while the
// master clip latch is set; a tap resets the latch. It is not Focusable, so a
// click never steals Space from the transport.
type clipBanner struct {
	widget.BaseWidget
	state   bannerState
	onReset func()
	// relayout re-runs the parent layout after a Show or Hide.
	relayout func()
	bg       *canvas.Rectangle
	text     *canvas.Text
}

func newClipBanner(onReset func()) *clipBanner {
	b := &clipBanner{onReset: onReset}
	b.bg = canvas.NewRectangle(colWarnDark)
	b.bg.StrokeWidth = 2
	b.bg.CornerRadius = 3
	b.text = monoText("", 15, colWhite)
	b.ExtendBaseWidget(b)
	b.Hide()
	return b
}

// CreateRenderer implements fyne.Widget.
func (b *clipBanner) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(b.bg, container.NewCenter(b.text)))
}

// Tapped implements fyne.Tappable.
func (b *clipBanner) Tapped(*fyne.PointEvent) {
	if b.onReset != nil {
		b.onReset()
	}
}

func (b *clipBanner) set(clipped, recent bool, peakDB float64, now time.Time) {
	b.state = bannerStateFor(clipped, recent)
	switch b.state {
	case bannerOK:
		if b.Visible() {
			b.Hide()
			b.reflow()
		}
		return
	case bannerBlinking:
		b.text.Text = fmt.Sprintf("CLIP! IT IS IN THE RED  %+.1f dB", peakDB)
		if now.UnixMilli()/140%2 == 0 {
			b.bg.FillColor, b.bg.StrokeColor, b.text.Color = colWarnBG, colWhite, colWhite
		} else {
			b.bg.FillColor, b.bg.StrokeColor, b.text.Color = colWarnDark, colOver, colOver
		}
	case bannerLatched:
		b.text.Text = fmt.Sprintf("CLIPPED %+.1f dB - click to reset", peakDB)
		b.bg.FillColor, b.bg.StrokeColor, b.text.Color = colWarnDark, colOver, colOver
		b.text.TextSize = 13
	}
	if b.state == bannerBlinking {
		b.text.TextSize = 15
	}
	if !b.Visible() {
		b.Show()
		b.reflow()
	}
	b.bg.Refresh()
	b.text.Refresh()
}

func (b *clipBanner) reflow() {
	if b.relayout != nil {
		b.relayout()
	}
}
