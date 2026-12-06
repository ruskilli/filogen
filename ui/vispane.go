package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// Visuals layout. Every visual is a panel with the same three parts: a
// header strip (title left, optional controls right), a plot area and a
// footer strip (axis labels or names, empty when there is nothing to show).
// The heights are fixed (logical units), so the plot areas of side-by-side
// panels share exact top and bottom edges whatever the header or footer hold.
const (
	panelHeaderH  = 22
	panelFooterH  = 18
	panelPlotH    = 150
	panelGutter   = 8  // between panels
	meterGap      = 4  // between meter strips
	meterStripMin = 24 // narrowest meter strip before the bank stops shrinking
	meterStripOpt = 34 // preferred meter strip width
	panelMinPlotW = 120
)

// panelLayout stacks header, plot and footer (objects 0, 1, 2); the plot
// takes whatever height the fixed strips leave.
type panelLayout struct{}

func (panelLayout) Layout(o []fyne.CanvasObject, size fyne.Size) {
	plotH := max(size.Height-panelHeaderH-panelFooterH, 0)
	o[0].Move(fyne.NewPos(0, 0))
	o[0].Resize(fyne.NewSize(size.Width, panelHeaderH))
	o[1].Move(fyne.NewPos(0, panelHeaderH))
	o[1].Resize(fyne.NewSize(size.Width, plotH))
	o[2].Move(fyne.NewPos(0, panelHeaderH+plotH))
	o[2].Resize(fyne.NewSize(size.Width, panelFooterH))
}

func (panelLayout) MinSize(o []fyne.CanvasObject) fyne.Size {
	w := max(o[0].MinSize().Width, o[1].MinSize().Width, o[2].MinSize().Width)
	return fyne.NewSize(w, panelHeaderH+panelPlotH+panelFooterH)
}

// headerLayout puts the title at the left and the controls (if any) at the
// right, both centred vertically.
type headerLayout struct{}

func (headerLayout) Layout(o []fyne.CanvasObject, size fyne.Size) {
	for i, c := range o {
		ms := c.MinSize()
		c.Resize(ms)
		y := (size.Height - ms.Height) / 2
		if i == 0 {
			c.Move(fyne.NewPos(0, y))
		} else {
			c.Move(fyne.NewPos(size.Width-ms.Width, y))
		}
	}
}

func (headerLayout) MinSize(o []fyne.CanvasObject) fyne.Size {
	w := float32(0)
	for _, c := range o {
		w += c.MinSize().Width
	}
	return fyne.NewSize(w, panelHeaderH)
}

// visPanel is one visual: header, plot and footer in a fixed-height frame.
type visPanel struct {
	obj                  fyne.CanvasObject
	header, plot, footer fyne.CanvasObject
}

func emptyStrip() fyne.CanvasObject { return canvas.NewRectangle(color.Transparent) }

// newPanel builds a panel; controls and footer may be nil.
func newPanel(title string, controls, plot, footer fyne.CanvasObject) *visPanel {
	if controls == nil {
		controls = emptyStrip()
	}
	if footer == nil {
		footer = emptyStrip()
	}
	p := &visPanel{plot: plot, footer: footer}
	p.header = container.New(headerLayout{}, panelTitle(title), controls)
	p.obj = container.New(panelLayout{}, p.header, plot, footer)
	return p
}

// panelTitle is the one header style shared by every panel.
func panelTitle(s string) *canvas.Text {
	return monoText(s, 10, colText)
}

// columnsLayout gives each object an equal share of the width, separated by
// gap, at full height.
type columnsLayout struct{ gap float32 }

func (l columnsLayout) Layout(o []fyne.CanvasObject, size fyne.Size) {
	n := float32(len(o))
	if n == 0 {
		return
	}
	w := float32(int((size.Width - l.gap*(n-1)) / n))
	for i, c := range o {
		c.Move(fyne.NewPos(float32(i)*(w+l.gap), 0))
		c.Resize(fyne.NewSize(w, size.Height))
	}
}

func (l columnsLayout) MinSize(o []fyne.CanvasObject) fyne.Size {
	n := float32(len(o))
	return fyne.NewSize(max(n, 0)*meterStripMin+max(n-1, 0)*l.gap, 0)
}

// rowLayout places the scope, spectrum and meter panels side by side with
// equal gutters. The meters get an equal width per strip (preferred width,
// shrinking to the minimum, at most half the row); the other two share the
// rest.
type rowLayout struct{ strips func() int }

func (l rowLayout) metersW(avail float32) float32 {
	n := float32(max(l.strips(), 1))
	lo := n*meterStripMin + (n-1)*meterGap
	want := n*meterStripOpt + (n-1)*meterGap
	return min(max(want, lo), max(avail/2, lo))
}

func (l rowLayout) Layout(o []fyne.CanvasObject, size fyne.Size) {
	avail := size.Width - 2*panelGutter
	mw := float32(int(l.metersW(avail)))
	sw := float32(int((avail - mw) / 2))
	x := float32(0)
	for i, w := range []float32{sw, sw, mw} {
		o[i].Move(fyne.NewPos(x, 0))
		o[i].Resize(fyne.NewSize(w, size.Height))
		x += w + panelGutter
	}
}

func (l rowLayout) MinSize(o []fyne.CanvasObject) fyne.Size {
	n := float32(max(l.strips(), 1))
	w := 2*panelMinPlotW + n*meterStripMin + (n-1)*meterGap + 2*panelGutter
	return fyne.NewSize(w, panelHeaderH+panelPlotH+panelFooterH)
}

// chip is a compact toggle for panel headers; it is not focusable, so Space
// keeps toggling playback.
type chip struct {
	widget.BaseWidget
	text     *canvas.Text
	bg       *canvas.Rectangle
	on       bool
	onChange func(bool)
}

func newChip(label string, changed func(bool)) *chip {
	c := &chip{onChange: changed}
	c.text = monoText(label, 10, colTextDim)
	c.bg = canvas.NewRectangle(colBG)
	c.bg.StrokeWidth = 1
	c.bg.StrokeColor = colGrid
	c.bg.CornerRadius = 3
	c.ExtendBaseWidget(c)
	c.paint()
	return c
}

func (c *chip) paint() {
	if c.on {
		c.bg.FillColor, c.bg.StrokeColor, c.text.Color = mix(colBG, colGreen, 0.25), colGreen, colWhite
	} else {
		c.bg.FillColor, c.bg.StrokeColor, c.text.Color = colBG, colGrid, colTextDim
	}
	c.bg.Refresh()
	c.text.Refresh()
}

// SetOn sets the state without calling the callback.
func (c *chip) SetOn(on bool) { c.on = on; c.paint() }

// Tapped implements fyne.Tappable.
func (c *chip) Tapped(*fyne.PointEvent) {
	c.on = !c.on
	c.paint()
	if c.onChange != nil {
		c.onChange(c.on)
	}
}

// Cursor implements desktop.Cursorable.
func (c *chip) Cursor() desktop.Cursor { return desktop.PointerCursor }

// CreateRenderer implements fyne.Widget.
func (c *chip) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(c.bg, container.NewPadded(container.NewCenter(c.text))))
}

// MinSize implements fyne.Widget; a fixed small size keeps the header height.
func (c *chip) MinSize() fyne.Size {
	return fyne.NewSize(c.text.MinSize().Width+12, 16)
}

// tapBar is a tappable bar (the pane header); not focusable.
type tapBar struct {
	widget.BaseWidget
	content fyne.CanvasObject
	onTap   func()
}

func newTapBar(content fyne.CanvasObject, onTap func()) *tapBar {
	b := &tapBar{content: content, onTap: onTap}
	b.ExtendBaseWidget(b)
	return b
}

// Tapped implements fyne.Tappable.
func (b *tapBar) Tapped(*fyne.PointEvent) {
	if b.onTap != nil {
		b.onTap()
	}
}

// Cursor implements desktop.Cursorable.
func (b *tapBar) Cursor() desktop.Cursor { return desktop.PointerCursor }

// CreateRenderer implements fyne.Widget.
func (b *tapBar) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(b.content) }

// showVisualsKey is the Fyne preference holding whether the visuals pane is
// expanded (default true).
const showVisualsKey = "visualsShown"

// visState is the shared expanded/collapsed setting of the visuals pane. It
// lives in preferences and keeps the pane header and the View menu item in
// sync. Only touched from the UI goroutine.
type visState struct {
	shown     bool
	listeners map[int]func()
	next      int
}

var showVisuals = &visState{shown: true}

// load reads the preference and drops old listeners; build calls it before
// creating widgets.
func (s *visState) load() {
	s.listeners = nil
	s.shown = fyne.CurrentApp().Preferences().BoolWithFallback(showVisualsKey, true)
}

// set stores the state in preferences and notifies listeners.
func (s *visState) set(shown bool) {
	s.shown = shown
	fyne.CurrentApp().Preferences().SetBool(showVisualsKey, shown)
	for _, fn := range s.listeners {
		fn()
	}
}

// onChange registers fn and returns the function that removes it.
func (s *visState) onChange(fn func()) (remove func()) {
	if s.listeners == nil {
		s.listeners = map[int]func(){}
	}
	id := s.next
	s.next++
	s.listeners[id] = fn
	return func() { delete(s.listeners, id) }
}
