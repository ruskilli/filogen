package widgets

import (
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestKnobDragScrollClampReset(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	var got float64
	k := NewKnob(KnobSpec{Min: 0, Max: 10, Default: 4}, 4, func(v float64) { got = v })
	k.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DY: -knobDragPx / 10}})
	if math.Abs(k.Value()-5) > 1e-9 || got != k.Value() {
		t.Fatalf("drag up 1/10 sweep: %v", k.Value())
	}
	k.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DY: 100000}})
	if k.Value() != 0 {
		t.Fatalf("clamp low: %v", k.Value())
	}
	k.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.Delta{DY: 1}})
	if math.Abs(k.Value()-0.2) > 1e-9 {
		t.Fatalf("scroll up: %v", k.Value())
	}
	for i := 0; i < 100; i++ {
		k.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.Delta{DY: 1}})
	}
	if k.Value() != 10 {
		t.Fatalf("clamp high: %v", k.Value())
	}
	k.DoubleTapped(nil)
	if k.Value() != 4 || got != 4 {
		t.Fatalf("double tap should reset: %v", k.Value())
	}
}

func TestKnobLogMapping(t *testing.T) {
	s := KnobSpec{Min: 20, Max: 20000, Log: true}
	if math.Abs(s.norm(632.455)-0.5) > 1e-3 || math.Abs(s.value(0.5)-632.455) > 0.1 {
		t.Fatal("log mapping")
	}
}

func TestBipolarArcStartsAtCentre(t *testing.T) {
	k := NewKnob(KnobSpec{Min: -1, Max: 1, Bipolar: true}, 0.5, nil)
	if t0, t1 := k.arcRange(); t0 != 0.5 || t1 <= 0.5 {
		t.Fatalf("right of centre: %v %v", t0, t1)
	}
	k.SetValue(-0.5)
	if t0, t1 := k.arcRange(); t1 != 0.5 || t0 >= 0.5 {
		t.Fatalf("left of centre: %v %v", t0, t1)
	}
	u := NewKnob(KnobSpec{Min: -40, Max: 6}, -10, nil)
	if t0, _ := u.arcRange(); t0 != 0 {
		t.Fatal("unipolar arc starts at the start")
	}
	// Geometry: for a right-hand pan the arc is lit at 45 degrees right of
	// 12 o'clock and still track-coloured at 45 degrees left.
	k.SetValue(0.5)
	img := k.draw(KnobSize*4, KnobSize*4)
	at := func(deg float64) color.NRGBA {
		a := deg * math.Pi / 180
		r := float64(KnobSize*4)/2 - 3*4
		c := float64(KnobSize*4) / 2
		return color.NRGBAModel.Convert(img.At(int(c+r*math.Sin(a)), int(c-r*math.Cos(a)))).(color.NRGBA)
	}
	lit := func(c color.NRGBA) bool { return c.R > 200 && c.B < 100 }
	if !lit(at(45)) || lit(at(-45)) || at(-45).A == 0 {
		t.Fatalf("arc geometry: right %v left %v", at(45), at(-45))
	}
	k.SetValue(0)
	img = k.draw(KnobSize*4, KnobSize*4)
	if lit(at(45)) || lit(at(-45)) {
		t.Fatal("centre pan should draw no arc")
	}
}
