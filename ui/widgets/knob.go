package widgets

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// KnobSpec describes the value range of a knob. It is deliberately free of
// engine types so effect parameters can use it later.
type KnobSpec struct {
	Min, Max, Default float64
	// Log maps the value logarithmically over the sweep (Min must be > 0).
	Log bool
	// Bipolar fills the value arc from 12 o'clock (the middle of the sweep)
	// instead of from the start; for pan-like parameters.
	Bipolar bool
	// Format renders the value for the tooltip; nil uses %.2f.
	Format func(float64) string
}

func (s KnobSpec) format(v float64) string {
	if s.Format != nil {
		return s.Format(v)
	}
	return fmt.Sprintf("%.2f", v)
}

// norm maps v onto 0..1 along the sweep.
func (s KnobSpec) norm(v float64) float64 {
	v = math.Min(math.Max(v, s.Min), s.Max)
	if s.Log {
		return math.Log(v/s.Min) / math.Log(s.Max/s.Min)
	}
	return (v - s.Min) / (s.Max - s.Min)
}

// value is the inverse of norm.
func (s KnobSpec) value(n float64) float64 {
	n = math.Min(math.Max(n, 0), 1)
	if s.Log {
		return s.Min * math.Pow(s.Max/s.Min, n)
	}
	return s.Min + n*(s.Max-s.Min)
}

// KnobSize is the default edge length of a knob in logical units.
const KnobSize = 30

// Knob geometry: a 270 degree sweep from 7:30 (t=0) through 12:00 (t=0.5) to
// 4:30 (t=1).
const (
	knobSweepDeg = 270.0
	// knobDragPx is the drag length that sweeps the whole range.
	knobDragPx = 140.0
)

var (
	colKnobTrack = color.RGBA{96, 124, 108, 255}
	colKnobValue = color.RGBA{236, 168, 60, 255}
	colKnobPtr   = color.RGBA{232, 240, 235, 255}
)

// Knob is a small rotary control: vertical drag (Shift for fine), scroll
// wheel, double-click to reset. It is not Focusable, so using it never steals
// Space from the transport (see the package comment).
type Knob struct {
	widget.BaseWidget
	spec     KnobSpec
	val      float64
	onChange func(float64)
	// size is the edge length in logical units; 0 means KnobSize.
	size float32

	tip     *widget.PopUp
	tipText *canvas.Text
	hideAt  time.Time
}

// NewKnob returns a knob with the given range, initial value (clamped to the
// range) and change callback, which may be nil.
func NewKnob(spec KnobSpec, value float64, onChange func(float64)) *Knob {
	k := &Knob{spec: spec, val: value, onChange: onChange}
	k.val = math.Min(math.Max(value, spec.Min), spec.Max)
	k.ExtendBaseWidget(k)
	return k
}

// NewKnobSized is NewKnob with a custom edge length (for the compact
// transport knobs).
func NewKnobSized(spec KnobSpec, value float64, size float32, onChange func(float64)) *Knob {
	k := NewKnob(spec, value, onChange)
	k.size = size
	return k
}

func (k *Knob) edge() float32 {
	if k.size > 0 {
		return k.size
	}
	return KnobSize
}

// Spec returns the range the knob was built with.
func (k *Knob) Spec() KnobSpec { return k.spec }

// Value returns the current value.
func (k *Knob) Value() float64 { return k.val }

// SetValue sets the value (clamped) without calling onChange.
func (k *Knob) SetValue(v float64) {
	v = math.Min(math.Max(v, k.spec.Min), k.spec.Max)
	if v == k.val {
		return
	}
	k.val = v
	k.Refresh()
}

// SetUser sets the value as a user gesture does: clamp, call the change
// callback and show the tip.
func (k *Knob) SetUser(v float64) {
	v = math.Min(math.Max(v, k.spec.Min), k.spec.Max)
	if v == k.val {
		return
	}
	k.val = v
	if k.onChange != nil {
		k.onChange(v)
	}
	k.Refresh()
	k.showTip()
}

// nudge moves the value by a fraction of the sweep.
func (k *Knob) nudge(frac float64) {
	n := k.spec.norm(k.val) + frac
	v := k.spec.value(n)
	if k.spec.Bipolar && math.Abs(n-0.5) < 0.012 {
		v = k.spec.value(0.5) // detent at the centre
	}
	k.SetUser(v)
}

// FineMod reports whether the fine-adjust modifier (Shift) is held.
func FineMod() bool {
	if d, ok := fyne.CurrentApp().Driver().(desktop.Driver); ok {
		return d.CurrentKeyModifiers()&fyne.KeyModifierShift != 0
	}
	return false
}

// Dragged implements fyne.Draggable: dragging up raises the value.
func (k *Knob) Dragged(ev *fyne.DragEvent) {
	f := -float64(ev.Dragged.DY) / knobDragPx
	if FineMod() {
		f /= 10
	}
	k.hideAt = time.Time{}
	k.nudge(f)
}

// DragEnd implements fyne.Draggable.
func (k *Knob) DragEnd() { k.hideTip() }

// Scrolled implements fyne.Scrollable: wheel up raises the value.
func (k *Knob) Scrolled(ev *fyne.ScrollEvent) {
	step := 0.02
	if FineMod() {
		step = 0.002
	}
	if ev.Scrolled.DY < 0 {
		step = -step
	}
	k.nudge(step)
	k.hideAt = time.Now().Add(700 * time.Millisecond)
	time.AfterFunc(750*time.Millisecond, func() {
		fyne.Do(func() {
			if !k.hideAt.IsZero() && time.Now().After(k.hideAt) {
				k.hideTip()
			}
		})
	})
}

// Tapped implements fyne.Tappable (a plain click does nothing).
func (k *Knob) Tapped(*fyne.PointEvent) {}

// DoubleTapped implements fyne.DoubleTappable: reset to the default.
func (k *Knob) DoubleTapped(*fyne.PointEvent) { k.SetUser(k.spec.Default) }

func (k *Knob) showTip() {
	c := fyne.CurrentApp().Driver().CanvasForObject(k)
	if c == nil {
		return
	}
	txt := k.spec.format(k.val)
	if k.tip == nil {
		k.tipText = canvas.NewText(txt, theme.Color(theme.ColorNameForeground))
		k.tipText.TextSize = 12
		k.tipText.TextStyle = fyne.TextStyle{Bold: true}
		k.tip = widget.NewPopUp(container.NewPadded(k.tipText), c)
	}
	k.tipText.Text = txt
	k.tipText.Refresh()
	k.tip.Resize(k.tip.MinSize())
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(k)
	k.tip.ShowAtPosition(pos.Add(fyne.NewPos((k.Size().Width-k.tip.Size().Width)/2, -k.tip.Size().Height-2)))
}

func (k *Knob) hideTip() {
	if k.tip != nil {
		k.tip.Hide()
	}
}

// arcRange returns the swept part of the value arc as sweep positions 0..1,
// from the start (or from 12 o'clock when bipolar) to the value.
func (k *Knob) arcRange() (t0, t1 float64) {
	n := k.spec.norm(k.val)
	if k.spec.Bipolar {
		return math.Min(0.5, n), math.Max(0.5, n)
	}
	return 0, n
}

// MinSize implements fyne.Widget.
func (k *Knob) MinSize() fyne.Size { return fyne.NewSize(k.edge(), k.edge()) }

// CreateRenderer implements fyne.Widget. The knob is rasterised at device
// resolution with anti-aliasing: Fyne's line primitive drops very short
// segments, which makes polyline arcs ragged.
func (k *Knob) CreateRenderer() fyne.WidgetRenderer {
	r := canvas.NewRaster(k.draw)
	r.ScaleMode = canvas.ImageScalePixels
	return widget.NewSimpleRenderer(r)
}

func covClamp(v float64) float64 { return math.Min(1, math.Max(0, v)) }

// over blends col with the given coverage over dst (straight alpha).
func over(dst *color.NRGBA, col color.RGBA, cov float64) {
	if cov <= 0 {
		return
	}
	da := float64(dst.A) / 255
	oa := cov + da*(1-cov)
	mix := func(s, d uint8) uint8 {
		return uint8(math.Round((float64(s)*cov + float64(d)*da*(1-cov)) / oa))
	}
	*dst = color.NRGBA{mix(col.R, dst.R), mix(col.G, dst.G), mix(col.B, dst.B), uint8(math.Round(oa * 255))}
}

// draw renders the knob into a w x h pixel image.
func (k *Knob) draw(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	px := float64(w) / float64(k.edge()) // pixels per logical unit
	cx, cy := float64(w)/2, float64(h)/2
	rad := math.Min(cx, cy) - 3*px
	ring := 2.6 * px
	t0, t1 := k.arcRange()
	tv := k.spec.norm(k.val)
	sweepLen := knobSweepDeg * math.Pi / 180 * rad // arc length of the full sweep, in pixels
	// pointer segment
	ax, ay := knobDir(tv)
	px0, py0, px1, py1 := cx+ax*rad*0.2, cy+ay*rad*0.2, cx+ax*rad*0.82, cy+ay*rad*0.82
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := math.Hypot(dx, dy)
			var c color.NRGBA
			if ringCov := covClamp(ring/2 - math.Abs(d-rad) + 0.5); ringCov > 0 {
				t := (math.Atan2(dx, -dy)*180/math.Pi + knobSweepDeg/2) / knobSweepDeg
				// angular coverage of [lo,hi] along the arc, in pixels
				arc := func(lo, hi float64) float64 {
					return covClamp((t-lo)*sweepLen+0.5) * covClamp((hi-t)*sweepLen+0.5)
				}
				over(&c, colKnobTrack, ringCov*arc(0, 1))
				if t1 > t0 {
					over(&c, colKnobValue, ringCov*arc(t0, t1))
				}
			}
			over(&c, colKnobPtr, covClamp(1*px+0.5-segDist(dx+cx, dy+cy, px0, py0, px1, py1)))
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// knobDir is the unit vector (screen coordinates) at sweep position t.
func knobDir(t float64) (float64, float64) {
	a := (-knobSweepDeg/2 + knobSweepDeg*t) * math.Pi / 180
	return math.Sin(a), -math.Cos(a)
}

// segDist is the distance from (x,y) to the segment (x0,y0)-(x1,y1).
func segDist(x, y, x0, y0, x1, y1 float64) float64 {
	vx, vy := x1-x0, y1-y0
	u := covClamp(((x-x0)*vx + (y-y0)*vy) / (vx*vx + vy*vy))
	return math.Hypot(x-(x0+u*vx), y-(y0+u*vy))
}
