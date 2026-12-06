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

// stepGrid is the 16-step editor plus its playhead row.
type stepGrid struct {
	obj      fyne.CanvasObject
	playhead [engine.StepsPerBar]*canvas.Rectangle
	last     int
}

func newStepGrid(e *engine.Engine) *stepGrid {
	g := &stepGrid{last: -1}
	pat := e.Pattern()

	head := []fyne.CanvasObject{widget.NewLabel("")}
	for i := range g.playhead {
		r := canvas.NewRectangle(idleColor(i))
		r.SetMinSize(fyne.NewSize(0, 6))
		g.playhead[i] = r
		head = append(head, r)
	}
	rows := []fyne.CanvasObject{container.NewGridWithColumns(engine.StepsPerBar+1, head...)}

	toggleRow := func(name string, get func(*engine.Pattern, int) *bool) {
		objs := []fyne.CanvasObject{widget.NewLabel(name)}
		for i := 0; i < engine.StepsPerBar; i++ {
			i := i
			c := widget.NewCheck("", func(on bool) {
				e.UpdatePattern(func(p *engine.Pattern) { *get(p, i) = on })
			})
			c.Checked = *get(&pat, i)
			objs = append(objs, container.NewCenter(c))
		}
		rows = append(rows, container.NewGridWithColumns(engine.StepsPerBar+1, objs...))
	}
	toggleRow("Kick", func(p *engine.Pattern, i int) *bool { return &p.Kick[i] })
	toggleRow("Snare", func(p *engine.Pattern, i int) *bool { return &p.Snare[i] })
	toggleRow("Hat", func(p *engine.Pattern, i int) *bool { return &p.Hat[i] })

	bassObjs := []fyne.CanvasObject{widget.NewLabel("Bass")}
	for i := 0; i < engine.StepsPerBar; i++ {
		i := i
		s := widget.NewSelect(bassNoteLabels, func(l string) {
			e.UpdatePattern(func(p *engine.Pattern) { p.Bass[i] = bassStep(l) })
		})
		s.Selected = bassLabel(pat.Bass[i])
		bassObjs = append(bassObjs, s)
	}
	rows = append(rows, container.NewGridWithColumns(engine.StepsPerBar+1, bassObjs...))

	chordObjs := []fyne.CanvasObject{widget.NewLabel("Chord")}
	for i := 0; i < engine.StepsPerBar; i++ {
		i := i
		s := widget.NewSelect(chordStepLabels, func(l string) {
			e.UpdatePattern(func(p *engine.Pattern) { p.ChordSteps[i] = chordStepFromLabel(l, p.ChordSteps[i]) })
		})
		s.Selected = chordStepLabel(pat.ChordSteps[i])
		chordObjs = append(chordObjs, s)
	}
	rows = append(rows, container.NewGridWithColumns(engine.StepsPerBar+1, chordObjs...))

	g.obj = container.NewVBox(rows...)
	return g
}

func idleColor(step int) color.Color {
	if step%4 == 0 {
		return color.NRGBA{R: 90, G: 90, B: 110, A: 255}
	}
	return color.NRGBA{R: 55, G: 55, B: 70, A: 255}
}

// setStep highlights the given step (-1 clears). Call on the UI goroutine.
func (g *stepGrid) setStep(step int) {
	if step == g.last {
		return
	}
	if g.last >= 0 {
		g.playhead[g.last].FillColor = idleColor(g.last)
		g.playhead[g.last].Refresh()
	}
	if step >= 0 {
		g.playhead[step].FillColor = color.NRGBA{R: 255, G: 170, B: 80, A: 255}
		g.playhead[step].Refresh()
	}
	g.last = step
}
