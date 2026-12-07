package ui

import (
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
	"github.com/ruskilli/filogen/ui/widgets"
)

// chordHelpText is the legend shown by the "?" next to the Chord row.
const chordHelpText = "Each step is one chord trigger. The number is how many steps it is held; " +
	"\"<\" plays the next bar's chord early (a push). The hold is the same in every bar.\n" +
	"The Bar chips 1-4 in the header row (left of the step numbers) choose which of the four bars the row " +
	"shows and edits; the same bar is highlighted in the Progression below. Click a step to set " +
	"its hold and, optionally, its own chord for that bar only: \"Cmaj7 | Dm7 G7 | Em7 | Am7\" is " +
	"G7 on step 9 of bar 2. A step without one plays the bar's chord from the Progression. " +
	"\"Copy to all bars\" in the step popup repeats a step's chord in every bar; \"Clear this bar's " +
	"chords\" (also a right-click on a Bar chip) removes the shown bar's own chords. While playing, the " +
	"row follows the playing bar until you click a chip.\n" +
	"Scroll over a step to change its hold, right-click to step back. The bass follows the chord " +
	"sounding at its step in the shown bar."

// chordStepLabels are the hold choices of a chord step: "-" is off, a number
// is the hold length in steps and a "<" prefix anticipates the next bar's
// chord.
var chordStepLabels = []string{"-", "1", "2", "3", "4", "6", "8", "12", "16", "<1", "<2", "<4"}

// chordStepLabel is the hold label of a step.
func chordStepLabel(s engine.ChordStep) string {
	if !s.On {
		return "-"
	}
	if s.Push {
		return fmt.Sprintf("<%d", s.Length)
	}
	return strconv.Itoa(s.Length)
}

// chordStepFromLabel applies a hold label to old: "-" is off, "<n" a push.
// The step's own chords live in Pattern.StepChords, see applyHold.
func chordStepFromLabel(l string, old engine.ChordStep) engine.ChordStep {
	push := strings.HasPrefix(l, "<")
	n, err := strconv.Atoi(strings.TrimPrefix(l, "<"))
	if err != nil {
		return engine.ChordStep{Strum: old.Strum}
	}
	return engine.ChordStep{On: true, Length: n, Push: push, Strum: old.Strum}
}

// applyHold sets the hold label l on step. Off and push (which plays the next
// bar's chord) have no own chords, in any bar.
func applyHold(p *engine.Pattern, step int, l string) {
	p.ChordSteps[step] = chordStepFromLabel(l, p.ChordSteps[step])
	if !p.ChordSteps[step].On || p.ChordSteps[step].Push {
		for bar := range p.StepChords {
			p.StepChords[bar][step] = theory.Chord{}
		}
	}
}

// hasOwnChord reports whether step has its own chord in any bar.
func hasOwnChord(p engine.Pattern, step int) bool {
	for bar := range p.StepChords {
		if _, ok := p.StepChord(bar, step); ok {
			return true
		}
	}
	return false
}

// maxCaptionRunes is the longest chord symbol a step cell shows in full; a
// column of the 16-step grid fits about six characters.
const maxCaptionRunes = 6

// chordStepCaption is the text of a step cell: the hold alone, or the step's
// own chord in the shown bar on a first line (shortened with "…" when it would
// not fit; the popup has the full symbol) and the hold below it.
func chordStepCaption(s engine.ChordStep, own theory.Chord) string {
	if s.On && own.Symbol != "" {
		sym := []rune(own.Symbol)
		if len(sym) > maxCaptionRunes {
			sym = append(sym[:maxCaptionRunes-1], '…')
		}
		return string(sym) + "\n" + chordStepLabel(s)
	}
	return chordStepLabel(s)
}

// holdOptions are the popup's hold choices in plain words, parallel to
// chordStepLabels.
var holdOptions = func() []string {
	out := make([]string, len(chordStepLabels))
	for i, l := range chordStepLabels {
		switch {
		case l == "-":
			out[i] = "off (no chord)"
		case strings.HasPrefix(l, "<"):
			out[i] = l + " push (next bar's chord)"
		case l == "1":
			out[i] = "1 step"
		default:
			out[i] = l + " steps"
		}
	}
	return out
}()

// chordStepButton is one cell of the Chord row. It shows the step in the bar
// that bar() names. Tap opens the step editor (hold and optional own chord
// for that bar), the wheel steps through the hold values and secondary tap
// steps back.
type chordStepButton struct {
	widgets.Button
	e      *engine.Engine
	step   int
	bar    func() int // the bar shown and edited
	toggle func()     // Space inside the popup's chord entry
	// clearBar removes the own chords of the shown bar (popup button).
	clearBar func()

	pop *chordStepPopup // built on first use
}

func newChordStepButton(e *engine.Engine, step int, bar func() int, toggle func()) *chordStepButton {
	b := &chordStepButton{e: e, step: step, bar: bar, toggle: toggle}
	b.Importance = widget.LowImportance
	b.OnTapped = b.showPopup
	b.ExtendBaseWidget(b)
	b.refresh()
	return b
}

// current returns the step and its own chord in the shown bar.
func (b *chordStepButton) current() (engine.ChordStep, theory.Chord) {
	p := b.e.Pattern()
	own, _ := p.StepChord(b.bar(), b.step)
	return p.ChordSteps[b.step], own
}

// refresh redraws the caption from the engine.
func (b *chordStepButton) refresh() { b.SetText(chordStepCaption(b.current())) }

// update applies fn to the pattern and redraws.
func (b *chordStepButton) update(fn func(*engine.Pattern)) {
	b.e.UpdatePattern(fn)
	b.refresh()
}

// cycle moves the hold d values on. A step with an own chord (in any bar)
// skips the push values, which would drop the chords.
func (b *chordStepButton) cycle(d int) {
	p := b.e.Pattern()
	old := p.ChordSteps[b.step]
	labels := chordStepLabels
	if old.On && hasOwnChord(p, b.step) {
		labels = nil
		for _, l := range chordStepLabels {
			if !strings.HasPrefix(l, "<") {
				labels = append(labels, l)
			}
		}
	}
	idx := 0
	for i, l := range labels {
		if l == chordStepLabel(old) {
			idx = i
		}
	}
	next := labels[(idx+d+len(labels))%len(labels)]
	b.update(func(p *engine.Pattern) { applyHold(p, b.step, next) })
}

// TappedSecondary implements fyne.SecondaryTappable: previous hold value.
func (b *chordStepButton) TappedSecondary(*fyne.PointEvent) { b.cycle(-1) }

// Scrolled implements fyne.Scrollable: wheel up goes to the next value.
func (b *chordStepButton) Scrolled(ev *fyne.ScrollEvent) {
	switch {
	case ev.Scrolled.DY > 0:
		b.cycle(1)
	case ev.Scrolled.DY < 0:
		b.cycle(-1)
	}
}

// MinSize keeps the cell narrow so 16 columns fit; the caption of a step
// with a chord has two lines.
func (b *chordStepButton) MinSize() fyne.Size {
	return fyne.NewSize(30, b.Button.MinSize().Height)
}

func (b *chordStepButton) showPopup() {
	c := fyne.CurrentApp().Driver().CanvasForObject(b)
	if c == nil {
		return
	}
	if b.pop == nil {
		b.pop = newChordStepPopup(b)
	}
	b.pop.show(c)
}

// chordStepPopup is the step editor: the hold and the chord picker of
// chordpicker.go, plus a way back to the bar's chord. It is built once per
// button and re-synced from the engine every time it opens.
type chordStepPopup struct {
	owner   *chordStepButton
	content fyne.CanvasObject
	title   *widget.Label
	hold    *widgets.Select
	state   *widget.Label
	entry   *widgets.ChordEntry
	bar     *chordBar
	pu      *widget.PopUp
	syncing bool
}

func newChordStepPopup(owner *chordStepButton) *chordStepPopup {
	p := &chordStepPopup{owner: owner}
	p.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	p.hold = widgets.NewSelect(holdOptions, func(opt string) {
		if p.syncing {
			return
		}
		for i, o := range holdOptions {
			if o == opt {
				l := chordStepLabels[i]
				owner.update(func(pt *engine.Pattern) { applyHold(pt, owner.step, l) })
			}
		}
		p.sync()
	})
	p.state = widget.NewLabel("")
	p.state.Wrapping = fyne.TextWrapWord
	p.entry = widgets.NewChordEntry(engine.ChordPresets(), owner.toggle)
	p.entry.Validator = func(text string) error {
		_, err := theory.ParseChord(text)
		return err
	}
	p.entry.OnChanged = func(text string) {
		if p.syncing {
			return
		}
		c, err := theory.ParseChord(text)
		if err != nil {
			return
		}
		owner.update(func(pt *engine.Pattern) {
			if s := &pt.ChordSteps[owner.step]; !s.On {
				s.On, s.Length = true, 4
			}
			pt.SetStepChord(owner.bar(), owner.step, c)
		})
		p.syncHoldAndState()
	}
	p.bar = newChordBar(p.entry)
	useBar := widgets.NewButton("Use the bar's chord", func() {
		owner.update(func(pt *engine.Pattern) { pt.SetStepChord(owner.bar(), owner.step, theory.Chord{}) })
		p.sync()
	})
	copyAll := widgets.NewButton("Copy to all bars", func() {
		owner.update(func(pt *engine.Pattern) {
			own, _ := pt.StepChord(owner.bar(), owner.step)
			pt.SetStepChordAllBars(owner.step, own)
		})
		p.sync()
	})
	clearThis := widgets.NewButton("Clear this bar's chords", func() {
		if owner.clearBar != nil {
			owner.clearBar()
		}
		p.sync()
	})
	p.content = container.NewGridWrap(fyne.NewSize(300, 340), container.NewVBox(
		p.title,
		container.NewBorder(nil, nil, widget.NewLabel("Hold"), nil, p.hold),
		widget.NewSeparator(),
		p.state,
		p.bar.obj,
		container.NewGridWithColumns(2, useBar, copyAll),
		clearThis,
	))
	return p
}

// syncHoldAndState shows the step's hold and what it plays.
func (p *chordStepPopup) syncHoldAndState() {
	cs, own := p.owner.current()
	bar := p.owner.bar() + 1
	p.syncing = true
	defer func() { p.syncing = false }()
	p.hold.SetSelected(holdOptions[indexOf(chordStepLabels, chordStepLabel(cs))])
	switch {
	case cs.On && own.Symbol != "":
		p.state.SetText(fmt.Sprintf("Own chord in bar %d: %s", bar, own.Symbol))
	case cs.On && cs.Push:
		p.state.SetText(fmt.Sprintf("Plays the next bar's chord. Pick a chord to give this step its own in bar %d.", bar))
	case cs.On:
		p.state.SetText(fmt.Sprintf("Plays bar %d's chord. Pick a chord to give this step its own in bar %d.", bar, bar))
	default:
		p.state.SetText(fmt.Sprintf("Off. Pick a chord to switch the step on with its own chord in bar %d.", bar))
	}
}

func indexOf(l []string, v string) int {
	for i, s := range l {
		if s == v {
			return i
		}
	}
	return 0
}

// sync loads the step's state into the widgets without writing it back.
func (p *chordStepPopup) sync() {
	pat := p.owner.e.Pattern()
	bar := p.owner.bar()
	sym := pat.Progression[bar].Symbol
	if own, ok := pat.StepChord(bar, p.owner.step); ok {
		sym = own.Symbol
	}
	p.title.SetText(fmt.Sprintf("Step %d, bar %d", p.owner.step+1, bar+1))
	p.syncing = true
	p.entry.SetText(sym)
	p.syncing = false
	p.syncHoldAndState()
}

func (p *chordStepPopup) show(c fyne.Canvas) {
	p.sync()
	if p.pu != nil {
		p.pu.Hide()
	}
	p.pu = widget.NewPopUp(p.content, c)
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(p.owner)
	pos = pos.Add(fyne.NewPos(0, p.owner.Size().Height))
	size, cs := p.content.MinSize(), c.Size()
	pos.X = max(0, min(pos.X, cs.Width-size.Width))
	pos.Y = max(0, min(pos.Y, cs.Height-size.Height))
	p.pu.ShowAtPosition(pos)
}
