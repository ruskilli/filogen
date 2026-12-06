package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
)

// bassNotes maps the per-step bass selector labels to semitone offsets
// from the current chord root.
var bassNoteLabels = []string{"-", "8vb", "5vb", "R", "b3", "4", "5", "b7", "8va"}
var bassNoteSemis = []int{0, -12, -5, 0, 3, 5, 7, 10, 12}

func bassLabel(s engine.BassStep) string {
	if !s.On {
		return bassNoteLabels[0]
	}
	for i := 1; i < len(bassNoteSemis); i++ {
		if bassNoteSemis[i] == s.Semitone {
			return bassNoteLabels[i]
		}
	}
	return "R"
}

func bassStep(label string) engine.BassStep {
	for i := 1; i < len(bassNoteLabels); i++ {
		if bassNoteLabels[i] == label {
			return engine.BassStep{On: true, Semitone: bassNoteSemis[i]}
		}
	}
	return engine.BassStep{}
}

// chordStepLabels are the chord rhythm choices: "-" is off, a number is the
// hold length in steps and a "<" prefix anticipates the next bar's chord.
var chordStepLabels = []string{"-", "1", "2", "3", "4", "6", "8", "12", "16", "<1", "<2", "<4"}

func chordStepLabel(s engine.ChordStep) string {
	if !s.On {
		return "-"
	}
	if s.Push {
		return fmt.Sprintf("<%d", s.Length)
	}
	return strconv.Itoa(s.Length)
}

func chordStepFromLabel(l string, old engine.ChordStep) engine.ChordStep {
	push := strings.HasPrefix(l, "<")
	n, err := strconv.Atoi(strings.TrimPrefix(l, "<"))
	if err != nil {
		return engine.ChordStep{Strum: old.Strum}
	}
	return engine.ChordStep{On: true, Length: n, Push: push, Strum: old.Strum}
}

// cycleButton is a compact button that advances through a fixed list of
// labels on tap and steps backwards on secondary tap.
type cycleButton struct {
	plainButton
	back func()
}

func newCycleButton(text string, next, back func()) *cycleButton {
	b := &cycleButton{back: back}
	b.Text = text
	b.Importance = widget.LowImportance
	b.OnTapped = next
	b.ExtendBaseWidget(b)
	return b
}

// TappedSecondary implements fyne.SecondaryTappable.
func (b *cycleButton) TappedSecondary(*fyne.PointEvent) { b.back() }

// MinSize keeps the cell narrow so 16 columns fit.
func (b *cycleButton) MinSize() fyne.Size { return fyne.NewSize(30, b.plainButton.MinSize().Height) }

// cycler wires a cycleButton to a label list; get/set translate the label.
func cycler(labels []string, current string, apply func(label string)) *cycleButton {
	idx := 0
	for i, l := range labels {
		if l == current {
			idx = i
		}
	}
	var b *cycleButton
	step := func(d int) {
		idx = (idx + d + len(labels)) % len(labels)
		b.SetText(labels[idx])
		apply(labels[idx])
	}
	b = newCycleButton(labels[idx], func() { step(1) }, func() { step(-1) })
	return b
}

// stepGrid is the 16-step editor. Each column has a background that shows
// the beat grouping and, for the current step, the playhead.
type stepGrid struct {
	obj  fyne.CanvasObject
	cols [engine.StepsPerBar]*canvas.Rectangle
	last int
	rpb  int
}

func newStepGrid(e *engine.Engine) *stepGrid {
	rpb, _ := e.Meter()
	g := &stepGrid{last: -1, rpb: rpb}
	pat := e.Pattern()
	n := engine.StepsPerBar
	// row puts a fixed-width name column left of the 16 step cells.
	row := func(name string, cells []fyne.CanvasObject) fyne.CanvasObject {
		l := widget.NewLabelWithStyle(name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		return container.NewBorder(nil, nil, container.NewGridWrap(fyne.NewSize(56, 32), l), nil,
			container.NewGridWithColumns(n, cells...))
	}

	cell := func(i int, o fyne.CanvasObject) fyne.CanvasObject {
		return container.NewStack(g.cols[i], o)
	}
	for i := range g.cols {
		g.cols[i] = canvas.NewRectangle(idleColor(i, rpb))
	}

	var head []fyne.CanvasObject
	for i := 0; i < engine.StepsPerBar; i++ {
		head = append(head, cell(i, widget.NewLabelWithStyle(strconv.Itoa(i+1), fyne.TextAlignCenter, fyne.TextStyle{})))
	}
	rows := []fyne.CanvasObject{row("", head)}

	toggleRow := func(name string, get func(*engine.Pattern, int) *bool) {
		var objs []fyne.CanvasObject
		for i := 0; i < engine.StepsPerBar; i++ {
			i := i
			c := newCheck("", func(on bool) {
				e.UpdatePattern(func(p *engine.Pattern) { *get(p, i) = on })
			})
			c.Checked = *get(&pat, i)
			objs = append(objs, cell(i, container.NewCenter(c)))
		}
		rows = append(rows, row(name, objs))
	}
	toggleRow("Kick", func(p *engine.Pattern, i int) *bool { return &p.Kick[i] })
	toggleRow("Snare", func(p *engine.Pattern, i int) *bool { return &p.Snare[i] })
	toggleRow("Hat", func(p *engine.Pattern, i int) *bool { return &p.Hat[i] })

	var bassObjs, chordObjs []fyne.CanvasObject
	for i := 0; i < engine.StepsPerBar; i++ {
		i := i
		bassObjs = append(bassObjs, cell(i, cycler(bassNoteLabels, bassLabel(pat.Bass[i]), func(l string) {
			e.UpdatePattern(func(p *engine.Pattern) { p.Bass[i] = bassStep(l) })
		})))
		chordObjs = append(chordObjs, cell(i, cycler(chordStepLabels, chordStepLabel(pat.ChordSteps[i]), func(l string) {
			e.UpdatePattern(func(p *engine.Pattern) { p.ChordSteps[i] = chordStepFromLabel(l, p.ChordSteps[i]) })
		})))
	}
	rows = append(rows, row("Bass", bassObjs), row("Chord", chordObjs))

	g.obj = container.NewVBox(rows...)
	return g
}

// idleColor alternates the background per beat (RowsPerBeat steps, 3 for
// triplets) so beat groups stand out.
func idleColor(step, rowsPerBeat int) color.Color {
	if (step/rowsPerBeat)%2 == 0 {
		return color.NRGBA{R: 255, G: 255, B: 255, A: 18}
	}
	return color.NRGBA{R: 255, G: 255, B: 255, A: 4}
}

var playheadColor = color.NRGBA{R: 255, G: 170, B: 80, A: 110}

// setStep highlights the given step (-1 clears). Call on the UI goroutine.
func (g *stepGrid) setStep(step int) {
	if step == g.last {
		return
	}
	if g.last >= 0 {
		g.cols[g.last].FillColor = idleColor(g.last, g.rpb)
		g.cols[g.last].Refresh()
	}
	if step >= 0 {
		g.cols[step].FillColor = playheadColor
		g.cols[step].Refresh()
	}
	g.last = step
}

// FocusGained implements fyne.Focusable; see releaseFocus.
func (b *cycleButton) FocusGained() { releaseFocus(b) }
