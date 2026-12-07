package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// ColAccent is the orange accent of the grid: the selected bar chip and the
// highlight of the matching bar in the Progression.
var ColAccent = color.NRGBA{R: 255, G: 170, B: 80, A: 255}

// ColAccentSoft is the subtle version of ColAccent, for the Progression
// highlight.
var ColAccentSoft = color.NRGBA{R: 255, G: 170, B: 80, A: 26}

// barChipW is the width of one bar chip in the grid header.
const barChipW = 28

// BarChip is a small toggle chip in the grid header that selects the bar the
// Chord row shows. Tap selects, secondary tap clears that bar's own chords.
type BarChip struct {
	widget.BaseWidget
	bg        *canvas.Rectangle
	label     *canvas.Text
	selected  bool
	tapped    func()
	secondary func()
}

// NewBarChip returns a chip labelled text. tapped runs on a primary tap and
// secondary on a secondary tap; either may be nil.
func NewBarChip(text string, tapped, secondary func()) *BarChip {
	c := &BarChip{bg: canvas.NewRectangle(color.Transparent), tapped: tapped, secondary: secondary}
	c.label = canvas.NewText(text, theme.Color(theme.ColorNameForeground))
	c.label.Alignment = fyne.TextAlignCenter
	c.label.TextStyle = fyne.TextStyle{Bold: true}
	c.bg.CornerRadius = theme.InputRadiusSize()
	c.ExtendBaseWidget(c)
	c.SetSelected(false)
	return c
}

// Selected reports whether the chip is shown as selected.
func (c *BarChip) Selected() bool { return c.selected }

// SetSelected lights or dims the chip.
func (c *BarChip) SetSelected(on bool) {
	c.selected = on
	if on {
		c.bg.FillColor = ColAccent
		c.label.Color = color.NRGBA{A: 255}
	} else {
		c.bg.FillColor = color.NRGBA{R: 255, G: 255, B: 255, A: 18}
		c.label.Color = theme.Color(theme.ColorNameForeground)
	}
	c.bg.Refresh()
	c.label.Refresh()
}

// Tapped implements fyne.Tappable.
func (c *BarChip) Tapped(*fyne.PointEvent) {
	if c.tapped != nil {
		c.tapped()
	}
}

// TappedSecondary implements fyne.SecondaryTappable.
func (c *BarChip) TappedSecondary(*fyne.PointEvent) {
	if c.secondary != nil {
		c.secondary()
	}
}

// MinSize is fixed so four chips fit the header's strip area.
func (c *BarChip) MinSize() fyne.Size {
	return fyne.NewSize(barChipW, c.label.MinSize().Height)
}

// CreateRenderer implements fyne.Widget.
func (c *BarChip) CreateRenderer() fyne.WidgetRenderer {
	return &barChipRenderer{c: c}
}

type barChipRenderer struct{ c *BarChip }

func (r *barChipRenderer) Layout(s fyne.Size) {
	// A 1px inset keeps neighbouring chips apart.
	r.c.bg.Move(fyne.NewPos(1, 1))
	r.c.bg.Resize(fyne.NewSize(s.Width-2, s.Height-2))
	ls := r.c.label.MinSize()
	r.c.label.Resize(ls)
	r.c.label.Move(fyne.NewPos((s.Width-ls.Width)/2, (s.Height-ls.Height)/2))
}
func (r *barChipRenderer) MinSize() fyne.Size { return r.c.MinSize() }
func (r *barChipRenderer) Refresh()           { r.Layout(r.c.Size()); r.c.bg.Refresh(); r.c.label.Refresh() }
func (r *barChipRenderer) Destroy()           {}
func (r *barChipRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.c.bg, r.c.label}
}
