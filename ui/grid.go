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
	"github.com/ruskilli/filogen/theory"
)

// bassInterval is one choice of the bass step picker: its label, the
// semitone offset from the bar's chord root and a plain-language hint.
type bassInterval struct {
	Label string
	Semi  int
	Hint  string
	Group int // index into bassGroups
	// Degree is 3, 5 or 7 for chord-following steps (Semi is then only the
	// octave shift), 0 for a fixed interval.
	Degree int
}

// bassGroups names the picker sections.
var bassGroups = []string{"Low (octave below)", "Main octave", "High (octave above)", "Chord tones (follow the chord)"}

// bassChordTones are the chord-following choices. They resolve against the
// bar's chord, so changing the chord moves the note.
var bassChordTones = []bassInterval{
	{"3rd", 0, "chord's third", 3, 3},
	{"5th", 0, "chord's fifth", 3, 5},
	{"7th", 0, "chord's seventh", 3, 7},
	{"3rd↑", 12, "chord's third, octave up", 3, 3},
	{"7th↓", -12, "chord's seventh, octave below", 3, 7},
}

// bassIntervals lists every choice, low to high. Semitone values -12, -5, 0,
// 3, 5, 7, 10 and 12 are the original set and keep their meaning.
var bassIntervals = []bassInterval{
	{"R↓", -12, "root, octave below", 0, 0},
	{"5↓", -5, "fifth below the root", 0, 0},
	{"b7↓", -2, "minor 7th below the root", 0, 0},
	{"7↓", -1, "major 7th below the root", 0, 0},
	{"R", 0, "root", 1, 0},
	{"b2", 1, "minor 2nd", 1, 0},
	{"2", 2, "major 2nd", 1, 0},
	{"b3", 3, "minor 3rd", 1, 0},
	{"3", 4, "major 3rd", 1, 0},
	{"4", 5, "fourth", 1, 0},
	{"b5", 6, "flat fifth", 1, 0},
	{"5", 7, "fifth", 1, 0},
	{"b6", 8, "minor 6th", 1, 0},
	{"6", 9, "major 6th", 1, 0},
	{"b7", 10, "minor 7th", 1, 0},
	{"7", 11, "major 7th", 1, 0},
	{"R↑", 12, "root, octave above", 2, 0},
	{"9", 14, "major 9th (2nd, octave up)", 2, 0},
	{"5↑", 19, "fifth, octave up", 2, 0},
}

// bassOffLabel is the label of an empty bass step.
const bassOffLabel = "-"

// bassNoteLabels and bassNoteSemis are the parallel label/semitone lists
// derived from bassIntervals, with the off step ("-") first.
var bassNoteLabels, bassNoteSemis = func() ([]string, []int) {
	ls, ss := []string{bassOffLabel}, []int{0}
	for _, iv := range bassIntervals {
		ls, ss = append(ls, iv.Label), append(ss, iv.Semi)
	}
	return ls, ss
}()

func bassLabel(s engine.BassStep) string {
	if !s.On {
		return bassOffLabel
	}
	if s.Degree != 0 {
		for _, iv := range bassChordTones {
			if iv.Degree == s.Degree && iv.Semi == s.Semitone {
				return iv.Label
			}
		}
	}
	for i := 1; i < len(bassNoteSemis); i++ {
		if bassNoteSemis[i] == s.Semitone {
			return bassNoteLabels[i]
		}
	}
	return fmt.Sprintf("%+d", s.Semitone) // not in the picker (e.g. a hand-made song)
}

func bassStep(label string) engine.BassStep {
	for _, iv := range bassChordTones {
		if iv.Label == label {
			return engine.BassStep{On: true, Semitone: iv.Semi, Degree: iv.Degree}
		}
	}
	for i := 1; i < len(bassNoteLabels); i++ {
		if bassNoteLabels[i] == label {
			return engine.BassStep{On: true, Semitone: bassNoteSemis[i]}
		}
	}
	return engine.BassStep{}
}

// bassHelpText is the legend shown by the "?" next to the Bass row.
const bassHelpText = "Numbers are steps above the chord root: R root, 3 major third, " +
	"b3 minor third, 5 fifth, 6 sixth, b7 minor seventh, 7 major seventh. " +
	"↓/↑ = octave below/above.\n" +
	"3rd/5th/7th follow the chord: they pick the right third/fifth/seventh automatically when you change chords.\n" +
	"Tip: on major chords use 3, on minor chords b3.\n" +
	"Click a step to pick a note, right-click to clear it, scroll to step through."

// bassPicker is a bass step cell: a compact button showing the interval
// label. Tap opens a menu of all intervals, secondary tap clears the step
// and the scroll wheel steps through the values.
type bassPicker struct {
	plainButton
	cur   engine.BassStep
	root  func() theory.Chord // the bar chord, for menu hints
	apply func(engine.BassStep)
}

func newBassPicker(cur engine.BassStep, root func() theory.Chord, apply func(engine.BassStep)) *bassPicker {
	b := &bassPicker{cur: cur, root: root, apply: apply}
	b.Text = bassLabel(cur)
	b.Importance = widget.LowImportance
	b.OnTapped = b.showMenu
	b.ExtendBaseWidget(b)
	return b
}

func (b *bassPicker) set(s engine.BassStep) {
	b.cur = s
	b.SetText(bassLabel(s))
	b.apply(s)
}

// bassMenu builds the popup menu; pick is called with the chosen step.
func bassMenu(chord theory.Chord, cur engine.BassStep, pick func(engine.BassStep)) *fyne.Menu {
	items := []*fyne.MenuItem{fyne.NewMenuItem("-  off (no bass)", func() { pick(engine.BassStep{}) })}
	items[0].Checked = !cur.On
	rootPC := chord.BassPC()
	last := -1
	all := append(append([]bassInterval{}, bassChordTones...), bassIntervals...)
	for _, iv := range all {
		if iv.Group != last {
			last = iv.Group
			items = append(items, fyne.NewMenuItemSeparator())
			h := fyne.NewMenuItem(bassGroups[iv.Group], nil)
			h.Disabled = true
			items = append(items, h)
		}
		iv := iv
		step := engine.BassStep{On: true, Semitone: iv.Semi, Degree: iv.Degree}
		var txt string
		if iv.Degree != 0 {
			txt = fmt.Sprintf("%s — %s (%s on %s)", iv.Label, iv.Hint,
				theory.NoteName(chord.Root+chord.DegreeSemitones(iv.Degree)), chord.Symbol)
		} else {
			txt = fmt.Sprintf("%s — %s (%s over %s)", iv.Label, iv.Hint,
				theory.NoteName(rootPC+iv.Semi), theory.NoteName(rootPC))
		}
		it := fyne.NewMenuItem(txt, func() { pick(step) })
		it.Checked = cur.On && cur.Semitone == iv.Semi && cur.Degree == iv.Degree
		items = append(items, it)
	}
	return fyne.NewMenu("", items...)
}

func (b *bassPicker) showMenu() {
	c := fyne.CurrentApp().Driver().CanvasForObject(b)
	if c == nil {
		return
	}
	m := widget.NewPopUpMenu(bassMenu(b.root(), b.cur, b.set), c)
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(b)
	m.ShowAtPosition(pos.Add(fyne.NewPos(0, b.Size().Height)))
}

// TappedSecondary implements fyne.SecondaryTappable: clear the step.
func (b *bassPicker) TappedSecondary(*fyne.PointEvent) { b.set(engine.BassStep{}) }

// Scrolled implements fyne.Scrollable: wheel up goes to higher notes.
func (b *bassPicker) Scrolled(ev *fyne.ScrollEvent) {
	if ev.Scrolled.DY == 0 {
		return
	}
	idx := 0 // index into bassNoteLabels
	if b.cur.On {
		idx = -1
		for i := 1; i < len(bassNoteSemis); i++ {
			if b.cur.Degree == 0 && bassNoteSemis[i] == b.cur.Semitone {
				idx = i
			}
		}
		if idx < 0 {
			idx = 5 // an unlisted value: start from the root
		}
	}
	if ev.Scrolled.DY > 0 {
		idx++
	} else {
		idx--
	}
	idx = max(0, min(len(bassNoteLabels)-1, idx))
	b.set(bassStep(bassNoteLabels[idx]))
}

// MinSize keeps the cell narrow so 16 columns fit.
func (b *bassPicker) MinSize() fyne.Size { return fyne.NewSize(30, b.plainButton.MinSize().Height) }

// FocusGained implements fyne.Focusable; see releaseFocus.
func (b *bassPicker) FocusGained() { releaseFocus(b) }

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
		return container.NewBorder(nil, nil, rowStrip(e, name, container.NewGridWrap(fyne.NewSize(56, 32), l), l), nil,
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
		bassObjs = append(bassObjs, cell(i, newBassPicker(pat.Bass[i],
			func() theory.Chord { return e.Pattern().Progression[0] },
			func(s engine.BassStep) {
				e.UpdatePattern(func(p *engine.Pattern) { p.Bass[i] = s })
			})))
		chordObjs = append(chordObjs, cell(i, cycler(chordStepLabels, chordStepLabel(pat.ChordSteps[i]), func(l string) {
			e.UpdatePattern(func(p *engine.Pattern) { p.ChordSteps[i] = chordStepFromLabel(l, p.ChordSteps[i]) })
		})))
	}
	help := newButton("?", nil)
	help.Importance = widget.LowImportance
	help.OnTapped = func() {
		if c := fyne.CurrentApp().Driver().CanvasForObject(help); c != nil {
			l := widget.NewLabel(bassHelpText)
			l.Wrapping = fyne.TextWrapWord
			pu := widget.NewPopUp(container.NewGridWrap(fyne.NewSize(360, 170), l), c)
			pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(help)
			pu.ShowAtPosition(pos.Add(fyne.NewPos(0, help.Size().Height)))
		}
	}
	bassLabel := widget.NewLabelWithStyle("Bass", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	bassName := container.NewHBox(bassLabel, help)
	rows = append(rows, container.NewBorder(nil, nil, rowStrip(e, "Bass", container.NewGridWrap(fyne.NewSize(56, 32), bassName), bassLabel), nil,
		container.NewGridWithColumns(n, bassObjs...)), row("Chord", chordObjs))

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
