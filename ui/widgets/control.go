package widgets

import (
	"fmt"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// Control is a labelled slider row whose value can be set programmatically.
type Control struct {
	// Obj is the row to place in a layout.
	Obj fyne.CanvasObject
	// Set moves the slider to the parameter value v without a user gesture.
	Set func(v float64)
}

// SliderMap converts between slider position (0..1000) and a parameter value.
type SliderMap struct {
	// ToValue maps a slider position to a parameter value.
	ToValue func(pos float64) float64
	// FromValue is the inverse of ToValue.
	FromValue func(v float64) float64
}

// LinearMap maps the slider linearly onto lo..hi.
func LinearMap(lo, hi float64) SliderMap {
	return SliderMap{
		ToValue:   func(p float64) float64 { return lo + p/1000*(hi-lo) },
		FromValue: func(v float64) float64 { return (v - lo) / (hi - lo) * 1000 },
	}
}

// LogMap maps the slider logarithmically onto lo..hi (lo must be > 0).
func LogMap(lo, hi float64) SliderMap {
	r := math.Log(hi / lo)
	return SliderMap{
		ToValue:   func(p float64) float64 { return lo * math.Exp(p/1000*r) },
		FromValue: func(v float64) float64 { return math.Log(v/lo) / r * 1000 },
	}
}

// NewControl builds "label [slider] value". format is the fmt verb that
// renders the value text; onChange receives the parameter value.
func NewControl(label string, m SliderMap, initial float64, format string, onChange func(float64)) Control {
	val := widget.NewLabel("")
	s := NewSlider(0, 1000)
	s.Step = 1
	s.SetValue(m.FromValue(initial))
	s.OnChanged = func(pos float64) {
		v := m.ToValue(pos)
		val.SetText(fmt.Sprintf(format, v))
		onChange(v)
	}
	val.SetText(fmt.Sprintf(format, initial))
	lbl := container.NewGridWrap(fyne.NewSize(66, 36), widget.NewLabel(label))
	valBox := container.NewGridWrap(fyne.NewSize(66, 36), val)
	row := container.NewBorder(nil, nil, lbl, valBox, s)
	return Control{Obj: row, Set: func(v float64) { s.SetValue(m.FromValue(v)) }}
}
