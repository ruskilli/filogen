package ui

import (
	"image"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
)

var (
	colScopeMid = color.RGBA{70, 255, 130, 255}
	colScopeL   = color.RGBA{70, 220, 255, 255}
	colScopeR   = color.RGBA{255, 110, 200, 255}
)

// scopeView is the oscilloscope: the post-limiter master, triggered on a
// rising zero crossing, as the mid signal or as L and R overlaid. Columns
// that reach the limiter ceiling are drawn red.
type scopeView struct {
	obj     fyne.CanvasObject
	panel   *visPanel
	toggle  *chip // L/R overlay
	raster  *canvas.Raster
	buf     rasterBuf
	overlay bool
	mid     [scopeFetch]float32
	left    [scopeFetch]float32
	right   [scopeFetch]float32
	n       int // valid samples
	start   int // trigger offset into the arrays
}

func newScopeView() *scopeView {
	s := &scopeView{}
	s.raster = canvas.NewRaster(s.draw)
	s.raster.SetMinSize(fyne.NewSize(panelMinPlotW, panelPlotH))
	s.toggle = newChip("L/R", func(on bool) {
		s.overlay = on
		s.raster.Refresh()
	})
	s.panel = newPanel("SCOPE", s.toggle, s.raster, nil)
	s.obj = s.panel.obj
	return s
}

// set shows the newest frames (oldest first).
func (s *scopeView) set(frames [][2]float32) {
	s.n = min(len(frames), scopeFetch)
	for i := 0; i < s.n; i++ {
		l, r := frames[i][0], frames[i][1]
		s.left[i], s.right[i], s.mid[i] = l, r, (l+r)/2
	}
	s.start = triggerIndex(s.mid[:s.n])
	s.raster.Refresh()
}

// triggerIndex finds the first rising zero crossing in the first half of x
// so that scopeWindow samples follow it; 0 when there is none.
func triggerIndex(x []float32) int {
	last := min(len(x)-scopeWindow, scopeWindow)
	for i := 1; i < last; i++ {
		if x[i-1] < 0 && x[i] >= 0 {
			return i
		}
	}
	return 0
}

func (s *scopeView) draw(w, h int) image.Image {
	img := s.buf.frame(w, h, colBG)
	mid := h / 2
	for _, f := range []float64{-0.5, 0.5} {
		fillRect(img, 0, mid-int(f*float64(h)/2), w, mid-int(f*float64(h)/2)+1, colGrid)
	}
	for i := 1; i < 8; i++ {
		fillRect(img, i*w/8, 0, i*w/8+1, h, colGrid)
	}
	fillRect(img, 0, mid, w, mid+1, mix(colGrid, colText, 0.45))
	if s.n < scopeWindow {
		frameBorder(img)
		return img
	}
	if s.overlay {
		s.trace(img, s.left[:], colScopeL, w, h)
		s.trace(img, s.right[:], colScopeR, w, h)
	} else {
		s.trace(img, s.mid[:], colScopeMid, w, h)
	}
	frameBorder(img)
	return img
}

// trace draws one signal as a min/max envelope per pixel column, joined to
// the previous column so steep edges stay connected.
func (s *scopeView) trace(img *image.RGBA, x []float32, col color.RGBA, w, h int) {
	y := func(v float32) int {
		return int((1 - min(max(float64(v), -1), 1)) * 0.5 * float64(h-1))
	}
	thick := max(1, h/120)
	prev := y(x[s.start])
	for px := 0; px < w; px++ {
		i0 := s.start + px*scopeWindow/w
		i1 := max(s.start+(px+1)*scopeWindow/w, i0+1)
		lo, hi := x[i0], x[i0]
		for i := i0; i < i1; i++ {
			lo, hi = min(lo, x[i]), max(hi, x[i])
		}
		yTop, yBot := y(hi), y(lo)
		yTop, yBot = min(yTop, prev), max(yBot, prev)
		prev = y(x[i1-1])
		c := col
		if hi >= 0.97 || lo <= -0.97 {
			c = colOver
		}
		fillRect(img, px, yTop-thick/2, px+max(1, w/500), yBot+1+thick/2, c)
	}
}
