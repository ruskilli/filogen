package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// Colours of the lit toggle buttons.
var (
	// ColMSOff is the background of an unlit toggle (and of the chain LED
	// button).
	ColMSOff = color.RGBA{44, 56, 50, 255}
	// ColMSDark is the label colour on a lit toggle.
	ColMSDark = color.RGBA{14, 18, 16, 255}

	colMSText = color.RGBA{150, 200, 165, 255}
)

// MSButton is a small lit toggle (M, S, FX or INS). It is not Focusable, so a
// click leaves focus where it was and Space keeps toggling playback.
type MSButton struct {
	widget.BaseWidget
	text   string
	litCol color.RGBA
	on     bool
	toggle func()
	w      float32 // minimum width (0: square)
	bg     *canvas.Rectangle
	label  *canvas.Text
}

// NewMSButton returns an unlit toggle labelled text that shows lit as the lit
// background colour. toggle is called on every tap; the button does not flip
// itself, the caller reflects the state with Set.
func NewMSButton(text string, lit color.RGBA, toggle func()) *MSButton {
	b := &MSButton{text: text, litCol: lit, toggle: toggle}
	b.bg = canvas.NewRectangle(ColMSOff)
	b.bg.CornerRadius = 3
	b.label = canvas.NewText(text, colMSText)
	b.label.TextSize = 12
	b.label.TextStyle = fyne.TextStyle{Bold: true}
	b.label.Alignment = fyne.TextAlignCenter
	b.ExtendBaseWidget(b)
	return b
}

// Set lights or dims the button.
func (b *MSButton) Set(on bool) {
	b.on = on
	if on {
		b.bg.FillColor, b.label.Color = b.litCol, ColMSDark
	} else {
		b.bg.FillColor, b.label.Color = ColMSOff, colMSText
	}
	b.bg.Refresh()
	b.label.Refresh()
}

// Paint shows the button with a custom look instead of the plain lit/unlit
// one: label text, background, label colour and an outline of the given width
// (0 for none, which leaves the outline colour as it was).
func (b *MSButton) Paint(text string, fill, textCol, outline color.Color, outlineWidth float32) {
	b.label.Text = text
	b.bg.FillColor, b.label.Color = fill, textCol
	if outlineWidth > 0 {
		b.bg.StrokeColor = outline
	}
	b.bg.StrokeWidth = outlineWidth
	b.bg.Refresh()
	b.label.Refresh()
}

// On reports whether the button is lit.
func (b *MSButton) On() bool { return b.on }

// Text returns the label text.
func (b *MSButton) Text() string { return b.label.Text }

// FillColor returns the current background colour.
func (b *MSButton) FillColor() color.Color { return b.bg.FillColor }

// TextColor returns the current label colour.
func (b *MSButton) TextColor() color.Color { return b.label.Color }

// SetMinWidth widens the button beyond its default 22 unit square.
func (b *MSButton) SetMinWidth(w float32) { b.w = w }

// SetTextSize sets the label font size (default 12).
func (b *MSButton) SetTextSize(s float32) { b.label.TextSize = s }

// Tapped implements fyne.Tappable.
func (b *MSButton) Tapped(*fyne.PointEvent) { b.toggle() }

// MinSize implements fyne.Widget.
func (b *MSButton) MinSize() fyne.Size { return fyne.NewSize(max(22, b.w), 22) }

// CreateRenderer implements fyne.Widget.
func (b *MSButton) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(b.bg, container.NewCenter(b.label)))
}
