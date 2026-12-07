package ui

import (
	"fmt"
	"image/color"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

// The FX control of a row: an on/off LED for the whole chain and an FX
// button that opens the chain's window (see fxwindow.go).
//
//	empty chain          LED dark, "FX" in dim grey
//	active, non-empty    LED green, "FX n" lit
//	chain bypassed       LED dark red, "FX n" in dim amber (not lit)
//	some effects bypassed  "FX a/n" (a active of n)
//	window open          light outline on the FX button
//
// Neither part is Focusable, so clicks never steal Space from the transport.

var (
	colFXOn      = color.RGBA{86, 168, 196, 255}
	colFXEmpty   = color.RGBA{92, 112, 102, 255}
	colFXOff     = color.RGBA{184, 128, 52, 255}
	colLEDOn     = color.RGBA{96, 220, 120, 255}
	colLEDOff    = color.RGBA{120, 56, 52, 255}
	colLEDIdle   = color.RGBA{54, 66, 60, 255}
	colFXOutline = color.RGBA{225, 235, 230, 255}
)

const (
	fxPowerW  = 22
	fxButtonW = 50
	// fxCellW is the width of a whole FX control, for placeholders.
	fxCellW = fxPowerW + fxButtonW + 4
)

// ledButton is the chain on/off switch: a small square with a round LED.
type ledButton struct {
	widget.BaseWidget
	toggle func()
	bg     *canvas.Rectangle
	led    *canvas.Circle
	col    color.RGBA
}

func newLEDButton(toggle func()) *ledButton {
	b := &ledButton{toggle: toggle, col: colLEDIdle}
	b.bg = canvas.NewRectangle(widgets.ColMSOff)
	b.bg.CornerRadius = 3
	b.led = canvas.NewCircle(colLEDIdle)
	b.ExtendBaseWidget(b)
	return b
}

func (b *ledButton) set(c color.RGBA) {
	b.col = c
	b.led.FillColor = c
	b.led.Refresh()
}

// Tapped implements fyne.Tappable.
func (b *ledButton) Tapped(*fyne.PointEvent) { b.toggle() }

// MinSize implements fyne.Widget.
func (b *ledButton) MinSize() fyne.Size { return fyne.NewSize(fxPowerW, 22) }

// CreateRenderer implements fyne.Widget.
func (b *ledButton) CreateRenderer() fyne.WidgetRenderer {
	b.led.Resize(fyne.NewSize(10, 10))
	dot := container.NewCenter(container.NewGridWrap(fyne.NewSize(10, 10), b.led))
	return widget.NewSimpleRenderer(container.NewStack(b.bg, dot))
}

// fxCtl is the FX control of one chain.
type fxCtl struct {
	e     *engine.Engine
	t     fxTarget
	obj   fyne.CanvasObject
	power *ledButton
	btn   *widgets.MSButton
}

var (
	fxCtlsMu sync.Mutex
	fxCtls   = map[*engine.Engine][]*fxCtl{}
)

// refreshFX updates every FX control of e (after chain edits, bypass changes
// and FX windows opening or closing).
func refreshFX(e *engine.Engine) {
	fxCtlsMu.Lock()
	list := append([]*fxCtl(nil), fxCtls[e]...)
	fxCtlsMu.Unlock()
	for _, c := range list {
		c.refresh()
	}
}

// fxControl returns the FX control for t; it keeps itself up to date.
func fxControl(e *engine.Engine, t fxTarget) *fxCtl {
	c := &fxCtl{e: e, t: t}
	c.btn = widgets.NewMSButton("FX", colFXOn, func() {
		if h := hubFor(e); h != nil {
			h.open(t)
		}
	})
	c.btn.SetMinWidth(fxButtonW)
	c.power = newLEDButton(func() {
		if !t.valid() {
			return
		}
		t.setBypassed(e, !t.bypassed(e))
		refreshFX(e)
	})
	c.obj = container.NewHBox(c.power, c.btn)
	fxCtlsMu.Lock()
	fxCtls[e] = append(fxCtls[e], c)
	fxCtlsMu.Unlock()
	c.refresh()
	return c
}

// fxLabel is the FX button text for a chain of n effects, bypassedSlots of
// which are bypassed.
func fxLabel(n, bypassedSlots int) string {
	switch {
	case n == 0:
		return "FX"
	case bypassedSlots > 0:
		return fmt.Sprintf("FX %d/%d", n-bypassedSlots, n)
	}
	return fmt.Sprintf("FX %d", n)
}

func (c *fxCtl) refresh() {
	var spec engine.ChainSpec
	off := false
	if c.t.valid() {
		spec = c.t.chain(c.e)
		off = c.t.bypassed(c.e)
	}
	nb := 0
	for _, es := range spec {
		if es.Bypass {
			nb++
		}
	}
	text := fxLabel(len(spec), nb)
	var fill, txt color.Color
	switch {
	case len(spec) == 0 || !c.t.valid():
		fill, txt = widgets.ColMSOff, colFXEmpty
		c.power.set(colLEDIdle)
	case off:
		fill, txt = widgets.ColMSOff, colFXOff
		c.power.set(colLEDOff)
	default:
		fill, txt = colFXOn, widgets.ColMSDark
		if nb == len(spec) {
			fill, txt = widgets.ColMSOff, colFXOff
		}
		c.power.set(colLEDOn)
	}
	open := false
	if h := hubFor(c.e); h != nil && c.t.valid() {
		open = h.isOpen(c.t)
	}
	var outline color.Color
	var outlineW float32
	if open {
		outline, outlineW = colFXOutline, 1.5
	}
	c.btn.Paint(text, fill, txt, outline, outlineW)
}

// instButtonW is the width of the instrument settings button.
const instButtonW = 34

// instButton opens the instrument window of a row ("INS").
func instButton(e *engine.Engine, t fxTarget) fyne.CanvasObject {
	b := widgets.NewMSButton("INS", colFXOn, func() {
		if h := hubFor(e); h != nil {
			h.open(t)
		}
	})
	b.SetMinWidth(instButtonW)
	b.SetTextSize(10)
	return b
}
