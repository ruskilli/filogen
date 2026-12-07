package widgets

import (
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestBarChipSelectionAndTaps(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	var tapped, secondary int
	c := NewBarChip("1", func() { tapped++ }, func() { secondary++ })
	if c.Selected() {
		t.Fatal("a new chip is not selected")
	}
	c.SetSelected(true)
	if !c.Selected() {
		t.Fatal("SetSelected(true)")
	}
	test.Tap(c)
	test.TapSecondary(c)
	if tapped != 1 || secondary != 1 {
		t.Fatalf("taps: %d primary, %d secondary", tapped, secondary)
	}
	NewBarChip("2", nil, nil).Tapped(nil) // nil callbacks are fine
}

func TestMSButtonLitState(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	n := 0
	lit := color.RGBA{236, 150, 30, 255}
	b := NewMSButton("M", lit, func() { n++ })
	test.Tap(b)
	if n != 1 || b.On() {
		t.Fatal("a tap calls toggle but does not flip the state itself")
	}
	b.Set(true)
	if !b.On() || b.FillColor() != color.Color(lit) {
		t.Fatalf("lit: on=%v fill=%v", b.On(), b.FillColor())
	}
	b.Set(false)
	if b.FillColor() != color.Color(ColMSOff) {
		t.Fatal("unlit fill")
	}
	b.SetMinWidth(40)
	if b.MinSize().Width != 40 || b.MinSize().Height != 22 {
		t.Fatalf("min size %v", b.MinSize())
	}
}

func TestSliderMaps(t *testing.T) {
	for _, m := range []SliderMap{LinearMap(20, 2000), LogMap(20, 2000)} {
		if math.Abs(m.ToValue(0)-20) > 1e-9 || math.Abs(m.ToValue(1000)-2000) > 1e-6 {
			t.Fatal("range ends")
		}
		if math.Abs(m.FromValue(m.ToValue(321))-321) > 1e-6 {
			t.Fatal("round trip")
		}
	}
	if v := LogMap(20, 20000).ToValue(500); math.Abs(v-632.455) > 0.1 {
		t.Fatalf("log midpoint %v", v)
	}
}

func TestNewControlSetAndChange(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	var got float64
	m := LinearMap(0, 1)
	c := NewControl("Level", m, 0.25, "%.2f", func(v float64) { got = v })
	var sl *Slider
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if s, ok := o.(*Slider); ok {
			sl = s
		}
		if cc, ok := o.(*fyne.Container); ok {
			for _, ch := range cc.Objects {
				walk(ch)
			}
		}
	}
	walk(c.Obj)
	if sl == nil || math.Abs(m.ToValue(sl.Value)-0.25) > 1e-9 {
		t.Fatal("initial slider position")
	}
	sl.SetValue(500)
	if math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("OnChanged got %v", got)
	}
	c.Set(1)
	if sl.Value != 1000 {
		t.Fatalf("Set(1) left slider at %v", sl.Value)
	}
}

func TestChordEntryForwardsSpace(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	n := 0
	e := NewChordEntry([]string{"Am7"}, func() { n++ })
	e.TypedRune(' ')
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeySpace})
	if e.Text != "" || n != 1 {
		t.Fatalf("text %q toggles %d: a space must not be typed and must toggle", e.Text, n)
	}
	e.TypedRune('A')
	if e.Text != "A" {
		t.Fatalf("other runes are typed, got %q", e.Text)
	}
}

func TestButtonReleasesFocus(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	b := NewButton("Go", nil)
	w := test.NewWindow(b)
	defer w.Close()
	w.Canvas().Focus(b)
	if w.Canvas().Focused() != nil {
		t.Fatal("a focus-releasing button must not keep focus")
	}
}
