package ui

import (
	"fmt"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// control is a labelled slider row whose value can be set programmatically.
type control struct {
	obj fyne.CanvasObject
	set func(float64)
}

// sliderMap converts between slider position (0..1000) and a parameter value.
type sliderMap struct {
	toValue   func(pos float64) float64
	fromValue func(v float64) float64
}

func linearMap(lo, hi float64) sliderMap {
	return sliderMap{
		toValue:   func(p float64) float64 { return lo + p/1000*(hi-lo) },
		fromValue: func(v float64) float64 { return (v - lo) / (hi - lo) * 1000 },
	}
}

func logMap(lo, hi float64) sliderMap {
	r := math.Log(hi / lo)
	return sliderMap{
		toValue:   func(p float64) float64 { return lo * math.Exp(p/1000*r) },
		fromValue: func(v float64) float64 { return math.Log(v/lo) / r * 1000 },
	}
}

// newControl builds "label [slider] value". format renders the value text.
func newControl(label string, m sliderMap, initial float64, format string, onChange func(float64)) control {
	val := widget.NewLabel("")
	s := widget.NewSlider(0, 1000)
	s.Step = 1
	s.SetValue(m.fromValue(initial))
	s.OnChanged = func(pos float64) {
		v := m.toValue(pos)
		val.SetText(fmt.Sprintf(format, v))
		onChange(v)
	}
	val.SetText(fmt.Sprintf(format, initial))
	lbl := container.NewGridWrap(fyne.NewSize(66, 36), widget.NewLabel(label))
	valBox := container.NewGridWrap(fyne.NewSize(66, 36), val)
	row := container.NewBorder(nil, nil, lbl, valBox, s)
	return control{obj: row, set: func(v float64) { s.SetValue(m.fromValue(v)) }}
}

// column stacks controls vertically.
func column(cs ...control) fyne.CanvasObject {
	objs := make([]fyne.CanvasObject, len(cs))
	for i, c := range cs {
		objs[i] = c.obj
	}
	return container.NewVBox(objs...)
}
