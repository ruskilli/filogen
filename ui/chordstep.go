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
)

// chordHelpText is the legend shown by the "?" next to the Chord row.
const chordHelpText = "Each step is one chord trigger. The number is how many steps it is held; " +
	"\"<\" plays the next bar's chord early (a push).\n" +
	"Click a step to set its hold and, optionally, its own chord: several steps with their own " +
	"chords give several chords in one bar. A step without one plays the bar's chord from the Progression.\n" +
	"Scroll over a step to change its hold, right-click to step back. A step chord applies to every bar, " +
	"and the bass follows the chord sounding at its step."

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

// chordStepFromLabel applies a hold label to old. The step's own chord is
// kept, except that "-" (off) and a push ("<n", which plays the next bar's
// chord) have none.
func chordStepFromLabel(l string, old engine.ChordStep) engine.ChordStep {
	push := strings.HasPrefix(l, "<")
	n, err := strconv.Atoi(strings.TrimPrefix(l, "<"))
	if err != nil {
		return engine.ChordStep{Strum: old.Strum}
	}
	cs := engine.ChordStep{On: true, Length: n, Push: push, Strum: old.Strum}
	if !push {
		cs.Chord = old.Chord
	}
	return cs
}

// maxCaptionRunes is the longest chord symbol a step cell shows in full; a
// column of the 16-step grid fits about six characters.
const maxCaptionRunes = 6

// chordStepCaption is the text of a step cell: the hold alone, or the step's
// chord on a first line (shortened with "…" when it would not fit; the popup
// has the full symbol) and the hold below it.
func chordStepCaption(s engine.ChordStep) string {
	if s.On && s.HasChord() {
		sym := []rune(s.Chord.Symbol)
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

// chordStepButton is one cell of the Chord row. Tap opens the step editor
// (hold and optional own chord), the wheel steps through the hold values and
// secondary tap steps back.
type chordStepButton struct {
	plainButton
	e      *engine.Engine
	step   int
	toggle func() // Space inside the popup's chord entry

	pop *chordStepPopup // built on first use
}

func newChordStepButton(e *engine.Engine, step int, toggle func()) *chordStepButton {
	b := &chordStepButton{e: e, step: step, toggle: toggle}
	b.Importance = widget.LowImportance
	b.OnTapped = b.showPopup
	b.ExtendBaseWidget(b)
	b.refresh()
	return b
}

func (b *chordStepButton) current() engine.ChordStep { return b.e.Pattern().ChordSteps[b.step] }

// refresh redraws the caption from the engine.
func (b *chordStepButton) refresh() { b.SetText(chordStepCaption(b.current())) }

// update applies fn to the step and redraws.
func (b *chordStepButton) update(fn func(*engine.ChordStep)) {
	b.e.UpdatePattern(func(p *engine.Pattern) { fn(&p.ChordSteps[b.step]) })
	b.refresh()
}

// cycle moves the hold d values on. A step with its own chord skips the push
// values, which would drop the chord.
func (b *chordStepButton) cycle(d int) {
	old := b.current()
	labels := chordStepLabels
	if old.On && old.HasChord() {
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
	b.update(func(s *engine.ChordStep) { *s = chordStepFromLabel(next, old) })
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
	return fyne.NewSize(30, b.plainButton.MinSize().Height)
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
	hold    *plainSelect
	state   *widget.Label
	entry   *chordEntry
	bar     *chordBar
	pu      *widget.PopUp
	syncing bool
}

func newChordStepPopup(owner *chordStepButton) *chordStepPopup {
	p := &chordStepPopup{owner: owner}
	p.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	p.hold = newSelect(holdOptions, func(opt string) {
		if p.syncing {
			return
		}
		for i, o := range holdOptions {
			if o == opt {
				l := chordStepLabels[i]
				owner.update(func(s *engine.ChordStep) { *s = chordStepFromLabel(l, *s) })
			}
		}
		p.sync()
	})
	p.state = widget.NewLabel("")
	p.state.Wrapping = fyne.TextWrapWord
	p.entry = newChordEntry(engine.ChordPresets(), owner.toggle)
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
		owner.update(func(s *engine.ChordStep) {
			if !s.On {
				s.On, s.Length = true, 4
			}
			s.Chord, s.Push = c, false
		})
		p.syncHoldAndState()
	}
	p.bar = newChordBar(p.entry)
	useBar := newButton("Use the bar's chord", func() {
		owner.update(func(s *engine.ChordStep) { s.Chord = theory.Chord{} })
		p.sync()
	})
	p.content = container.NewGridWrap(fyne.NewSize(300, 270), container.NewVBox(
		p.title,
		container.NewBorder(nil, nil, widget.NewLabel("Hold"), nil, p.hold),
		widget.NewSeparator(),
		p.state,
		p.bar.obj,
		useBar,
	))
	return p
}

// syncHoldAndState shows the step's hold and what it plays.
func (p *chordStepPopup) syncHoldAndState() {
	cs := p.owner.current()
	p.syncing = true
	defer func() { p.syncing = false }()
	p.hold.SetSelected(holdOptions[indexOf(chordStepLabels, chordStepLabel(cs))])
	switch {
	case cs.On && cs.HasChord():
		p.state.SetText("Own chord: " + cs.Chord.Symbol)
	case cs.On && cs.Push:
		p.state.SetText("Plays the next bar's chord. Pick a chord to give this step its own.")
	case cs.On:
		p.state.SetText("Plays the bar's chord. Pick a chord to give this step its own.")
	default:
		p.state.SetText("Off. Pick a chord to switch the step on with its own chord.")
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
	cs := pat.ChordSteps[p.owner.step]
	sym := pat.Progression[0].Symbol
	if cs.On && cs.HasChord() {
		sym = cs.Chord.Symbol
	}
	p.title.SetText(fmt.Sprintf("Step %d", p.owner.step+1))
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
