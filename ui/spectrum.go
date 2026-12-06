package ui

import (
	"image"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"

	"github.com/ruskilli/filogen/engine"
)

// Spectrum analyser geometry and ballistics.
const (
	spectrumBands   = 32
	spectrumFFT     = 4096
	spectrumLoHz    = 20.0
	spectrumHiHz    = 20000.0
	spectrumMinDB   = -80.0
	spectrumSegDB   = 2.5
	spectrumFall    = 55.0 // dB per second
	spectrumCapHold = 0.8  // seconds
	spectrumCapFall = 30.0 // dB per second
)

// spectrumView is a 32-band log-spaced bar analyser of the post-limiter
// master (mid signal): the maximum FFT bin in each band, falling bars and
// peak caps, green to yellow to red towards 0 dBFS.
type spectrumView struct {
	obj    fyne.CanvasObject
	panel  *visPanel
	raster *canvas.Raster
	buf    rasterBuf
	fft    *engine.FFT

	bands   [spectrumBands][2]int // inclusive bin range per band
	centre  [spectrumBands]float64
	bins    []float64
	in      [spectrumFFT]float32
	bar     [spectrumBands]float64 // dBFS
	cap     [spectrumBands]float64
	capAt   [spectrumBands]time.Time
	lastSet time.Time
}

func bandEdge(i int) float64 {
	return spectrumLoHz * math.Pow(spectrumHiHz/spectrumLoHz, float64(i)/spectrumBands)
}

func newSpectrumView() *spectrumView {
	s := &spectrumView{fft: engine.NewFFT(spectrumFFT)}
	s.bins = make([]float64, s.fft.Bins())
	binHz := float64(engine.SampleRate) / spectrumFFT
	for i := range s.bands {
		lo, hi := bandEdge(i), bandEdge(i+1)
		s.centre[i] = math.Sqrt(lo*hi) / binHz
		a, b := int(math.Ceil(lo/binHz)), int(math.Floor(hi/binHz))
		a = max(a, 1)
		b = min(b, len(s.bins)-1)
		s.bands[i] = [2]int{a, b} // b < a: no bin inside, interpolate at the centre
		s.bar[i], s.cap[i] = spectrumMinDB, spectrumMinDB
	}
	s.raster = canvas.NewRaster(s.draw)
	s.raster.SetMinSize(fyne.NewSize(panelMinPlotW, panelPlotH))
	labels := container.New(freqLabels{hz: []float64{100, 1000, 10000}},
		monoText("100", 10, colTextDim), monoText("1k", 10, colTextDim), monoText("10k", 10, colTextDim))
	s.panel = newPanel("SPECTRUM", nil, s.raster, labels)
	s.obj = s.panel.obj
	return s
}

// settled reports whether every bar and cap has fallen to the floor.
func (s *spectrumView) settled() bool {
	for i := range s.bar {
		if s.bar[i] > spectrumMinDB || s.cap[i] > spectrumMinDB {
			return false
		}
	}
	return true
}

// set analyses the newest frames and advances the bar ballistics.
func (s *spectrumView) set(frames [][2]float32, now time.Time) {
	dt := 0.0
	if !s.lastSet.IsZero() {
		dt = math.Min(now.Sub(s.lastSet).Seconds(), 0.5)
	}
	s.lastSet = now
	if n := len(frames); n > 0 {
		off := max(n-spectrumFFT, 0)
		for i := 0; i < spectrumFFT; i++ {
			if off+i < n {
				s.in[i] = (frames[off+i][0] + frames[off+i][1]) / 2
			} else {
				s.in[i] = 0
			}
		}
		s.fft.Spectrum(s.in[:], s.bins)
	} else {
		for i := range s.bins {
			s.bins[i] = -200
		}
	}
	for i, r := range s.bands {
		var db float64
		if r[1] >= r[0] {
			db = -200
			for k := r[0]; k <= r[1]; k++ {
				db = math.Max(db, s.bins[k])
			}
		} else {
			k := int(s.centre[i])
			f := s.centre[i] - float64(k)
			db = s.bins[k]*(1-f) + s.bins[min(k+1, len(s.bins)-1)]*f
		}
		db = math.Max(db, spectrumMinDB)
		s.bar[i] = math.Max(db, s.bar[i]-spectrumFall*dt)
		switch {
		case s.bar[i] >= s.cap[i]:
			s.cap[i], s.capAt[i] = s.bar[i], now
		case now.Sub(s.capAt[i]).Seconds() > spectrumCapHold:
			s.cap[i] = math.Max(s.bar[i], s.cap[i]-spectrumCapFall*dt)
		}
	}
	s.raster.Refresh()
}

func (s *spectrumView) draw(w, h int) image.Image {
	img := s.buf.frame(w, h, colBG)
	nSeg := int(-spectrumMinDB / spectrumSegDB)
	gx := max(1, w/(spectrumBands*6))
	gy := max(1, h/(nSeg*5))
	for i := 0; i < spectrumBands; i++ {
		x0, x1 := i*w/spectrumBands+gx, (i+1)*w/spectrumBands-gx
		if x1 <= x0 {
			x1 = x0 + 1
		}
		for sgi := 0; sgi < nSeg; sgi++ {
			lo := spectrumMinDB + float64(sgi)*spectrumSegDB
			y1 := h - sgi*h/nSeg - gy
			y0 := h - (sgi+1)*h/nSeg + gy
			col := scaleColor(lo)
			if s.bar[i] < lo+spectrumSegDB*0.5 {
				col = mix(colBG, col, 0.1)
			}
			fillRect(img, x0, y0, x1, y1, col)
		}
		if s.cap[i] > spectrumMinDB+spectrumSegDB {
			y := h - int((s.cap[i]-spectrumMinDB)/-spectrumMinDB*float64(h))
			fillRect(img, x0, y-holdThick(h), x1, y, holdColor(s.cap[i]))
		}
	}
	frameBorder(img)
	return img
}

// freqLabels places child labels at their frequency (hz[i] for child i)
// along the log axis.
type freqLabels struct{ hz []float64 }

func (l freqLabels) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for i, o := range objs {
		frac := math.Log(l.hz[i]/spectrumLoHz) / math.Log(spectrumHiHz/spectrumLoHz)
		ms := o.MinSize()
		o.Resize(ms)
		o.Move(fyne.NewPos(float32(frac)*size.Width-ms.Width/2, 0))
	}
}

func (freqLabels) MinSize(objs []fyne.CanvasObject) fyne.Size {
	h := float32(0)
	for _, o := range objs {
		h = max(h, o.MinSize().Height)
	}
	return fyne.NewSize(0, h)
}
