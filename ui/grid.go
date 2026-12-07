package ui

import (
	"fmt"
	"image/color"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
	"github.com/ruskilli/filogen/ui/widgets"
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

// bassGroupOrder is the order of the picker's submenus, most used first.
var bassGroupOrder = []int{3, 1, 0, 2}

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

// nameColWidth is the width of the row-name column left of the step cells.
const nameColWidth = 80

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

// bassSlideMark prefixes the label of a step that slides into its note.
const bassSlideMark = "↗"

func bassLabel(s engine.BassStep) string {
	if !s.On {
		return bassOffLabel
	}
	if s.Slide {
		s.Slide = false
		return bassSlideMark + bassLabel(s)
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
	widgets.Button
	cur   engine.BassStep
	chord func() theory.Chord // the chord sounding at this step, for menu hints
	apply func(engine.BassStep)
}

func newBassPicker(cur engine.BassStep, chord func() theory.Chord, apply func(engine.BassStep)) *bassPicker {
	b := &bassPicker{cur: cur, chord: chord, apply: apply}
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

// bassMenu builds the popup menu: "off" and one submenu per interval group,
// so the popup stays a handful of rows tall. chord is the chord sounding at
// the step; pick is called with the chosen step.
func bassMenu(chord theory.Chord, cur engine.BassStep, pick func(engine.BassStep)) *fyne.Menu {
	off := fyne.NewMenuItem("-  off (no bass)", func() { pick(engine.BassStep{}) })
	off.Checked = !cur.On
	slide := fyne.NewMenuItem(bassSlideMark+"  Slide into this note (glide from the previous one)", func() {
		cur.Slide = !cur.Slide
		pick(cur)
	})
	slide.Checked = cur.On && cur.Slide
	slide.Disabled = !cur.On
	items := []*fyne.MenuItem{off, slide}
	rootPC := chord.BassPC()
	all := append(append([]bassInterval{}, bassChordTones...), bassIntervals...)
	for _, g := range bassGroupOrder {
		var sub []*fyne.MenuItem
		hasCur := false
		for _, iv := range all {
			if iv.Group != g {
				continue
			}
			iv := iv
			step := engine.BassStep{On: true, Semitone: iv.Semi, Degree: iv.Degree, Slide: cur.Slide}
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
			hasCur = hasCur || it.Checked
			sub = append(sub, it)
		}
		name := bassGroups[g]
		if hasCur {
			name = "● " + name
		}
		parent := fyne.NewMenuItem(name, nil)
		parent.ChildMenu = fyne.NewMenu("", sub...)
		items = append(items, parent)
	}
	return fyne.NewMenu("", items...)
}

func (b *bassPicker) showMenu() {
	c := fyne.CurrentApp().Driver().CanvasForObject(b)
	if c == nil {
		return
	}
	m := widget.NewPopUpMenu(bassMenu(b.chord(), b.cur, b.set), c)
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
	st := bassStep(bassNoteLabels[idx])
	st.Slide = st.On && b.cur.Slide
	b.set(st)
}

// MinSize keeps the cell narrow so 16 columns fit.
func (b *bassPicker) MinSize() fyne.Size { return fyne.NewSize(30, b.Button.MinSize().Height) }

// FocusGained implements fyne.Focusable; see widgets.ReleaseFocus.
func (b *bassPicker) FocusGained() { widgets.ReleaseFocus(b) }

// stepGrid is the 16-step editor. Each column has a background that shows
// the beat grouping and, for the current step, the playhead.
type stepGrid struct {
	obj  fyne.CanvasObject
	cols [engine.StepsPerBar]*canvas.Rectangle
	last int
	rpb  int

	// The Chord row shows and edits one bar of the loop at a time.
	bar      int  // the shown bar, 0..BarsPerLoop-1
	pinned   bool // the user picked the bar: do not follow the playing bar
	barBtns  [engine.BarsPerLoop]*widgets.BarChip
	chordBtn [engine.StepsPerBar]*chordStepButton
	header   fyne.CanvasObject // the step-number row, with the bar chips
	// onBar is told whenever the shown bar changes (the Progression
	// highlights the matching bar).
	onBar func(bar int)
}

// shownBar is the bar the Chord row shows and edits.
func (g *stepGrid) shownBar() int { return g.bar }

// selectBar shows bar in the Chord row and redraws it.
func (g *stepGrid) selectBar(bar int) {
	g.bar = max(0, min(engine.BarsPerLoop-1, bar))
	for i, b := range g.barBtns {
		if b != nil {
			b.SetSelected(i == g.bar)
		}
	}
	g.refreshChords()
	if g.onBar != nil {
		g.onBar(g.bar)
	}
}

// clearBar removes the own chords of bar (the rhythm and the Progression
// stay) and redraws the Chord row.
func (g *stepGrid) clearBar(e *engine.Engine, bar int) {
	e.UpdatePattern(func(p *engine.Pattern) {
		for st := range p.StepChords[bar] {
			p.StepChords[bar][st] = theory.Chord{}
		}
	})
	g.refreshChords()
}

// refreshChords redraws every cell of the Chord row from the engine.
func (g *stepGrid) refreshChords() {
	for _, b := range g.chordBtn {
		if b != nil {
			b.refresh()
		}
	}
}

// followBar moves the Chord row to the bar being played, unless the user
// picked a bar. bar is -1 when stopped, which also ends the pick.
func (g *stepGrid) followBar(bar int) {
	if bar < 0 {
		g.pinned = false
		return
	}
	if !g.pinned && bar%engine.BarsPerLoop != g.bar {
		g.selectBar(bar % engine.BarsPerLoop)
	}
}

func newStepGrid(e *engine.Engine, togglePlay func()) *stepGrid {
	rpb, _ := e.Meter()
	g := &stepGrid{last: -1, rpb: rpb}
	pat := e.Pattern()
	n := engine.StepsPerBar
	// row puts a fixed-width name column left of the 16 step cells.
	row := func(name string, cells []fyne.CanvasObject) fyne.CanvasObject {
		l := widget.NewLabelWithStyle(name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		return container.NewBorder(nil, nil, rowStrip(e, name, container.NewGridWrap(fyne.NewSize(nameColWidth, 32), l), l), nil,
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
	// The header's strip area holds the bar selector, as wide as a channel
	// strip so the step numbers stay over their columns.
	stripSize := stripPlaceholder(container.NewGridWrap(fyne.NewSize(nameColWidth, 32))).MinSize()
	hdrH := widget.NewLabel("1").MinSize().Height
	stripSize.Height = hdrH
	var chips []fyne.CanvasObject
	for i := range g.barBtns {
		i := i
		c := widgets.NewBarChip(strconv.Itoa(i+1),
			func() {
				g.pinned = true
				g.selectBar(i)
			},
			func() { g.clearBar(e, i) })
		g.barBtns[i] = c
		chips = append(chips, c)
	}
	barLabel := widget.NewLabelWithStyle("Bar", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	selector := container.NewBorder(nil, nil,
		container.NewGridWrap(fyne.NewSize(nameColWidth, hdrH), barLabel), nil,
		container.NewHBox(chips...))
	g.header = container.NewBorder(nil, nil, container.NewGridWrap(stripSize, selector), nil,
		container.NewGridWithColumns(n, head...))
	rows := []fyne.CanvasObject{g.header}

	toggleRow := func(name string, get func(*engine.Pattern, int) *bool) {
		var objs []fyne.CanvasObject
		for i := 0; i < engine.StepsPerBar; i++ {
			i := i
			c := widgets.NewCheck("", func(on bool) {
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
			func() theory.Chord { p := e.Pattern(); return p.ChordAt(g.bar, i) },
			func(s engine.BassStep) {
				e.UpdatePattern(func(p *engine.Pattern) { p.Bass[i] = s })
			})))
		cb := newChordStepButton(e, i, g.shownBar, togglePlay)
		cb.clearBar = func() { g.clearBar(e, g.bar) }
		g.chordBtn[i] = cb
		chordObjs = append(chordObjs, cell(i, cb))
	}
	help := widgets.NewButton("?", nil)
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
	chordHelp := widgets.NewButton("?", nil)
	chordHelp.Importance = widget.LowImportance
	chordHelp.OnTapped = func() {
		if c := fyne.CurrentApp().Driver().CanvasForObject(chordHelp); c != nil {
			l := widget.NewLabel(chordHelpText)
			l.Wrapping = fyne.TextWrapWord
			pu := widget.NewPopUp(container.NewGridWrap(fyne.NewSize(360, 190), l), c)
			pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(chordHelp)
			pu.ShowAtPosition(pos.Add(fyne.NewPos(0, chordHelp.Size().Height)))
		}
	}
	chordLabel := widget.NewLabelWithStyle("Chord", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	chordName := container.NewHBox(chordLabel, chordHelp)
	g.selectBar(0)
	rows = append(rows, container.NewBorder(nil, nil, rowStrip(e, "Bass", container.NewGridWrap(fyne.NewSize(nameColWidth, 32), bassName), bassLabel), nil,
		container.NewGridWithColumns(n, bassObjs...)),
		container.NewBorder(nil, nil, rowStrip(e, "Chord", container.NewGridWrap(fyne.NewSize(nameColWidth, 32), chordName), chordLabel), nil,
			container.NewGridWithColumns(n, chordObjs...)))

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
