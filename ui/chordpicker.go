package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"github.com/ruskilli/filogen/theory"

	"github.com/ruskilli/filogen/ui/widgets"
)

// groupTags are the short names put in front of the first quality of each
// group, since Select has no group headers.
var groupTags = []string{"Major", "Minor", "Dom", "Dim/aug", "Sus"}

const noBassLabel = "–"

// chordBar is the inline chord picker for one progression bar: Root, Quality
// and Bass dropdowns plus an edit button that reveals the free-text entry.
// The entry stays the single source of truth: every dropdown change sets its
// text (which the panel's OnChanged applies to the engine) and every text
// change refreshes the dropdowns.
type chordBar struct {
	entry               *widgets.ChordEntry
	root, quality, bass *widgets.Select
	edit                *widgets.Button
	obj                 fyne.CanvasObject
	rootSp, suffix, bsp string
	syncing             bool
	qualitySuffixes     []string // parallel to quality.Options
	roots               []theory.RootName
	groups              []theory.QualityGroup
}

// newChordBar wraps entry. Call it after the entry's OnChanged is set; it
// chains onto it and preselects from the entry's current text.
func newChordBar(entry *widgets.ChordEntry) *chordBar {
	b := &chordBar{entry: entry, roots: theory.Roots(), groups: theory.QualityGroups()}

	b.root = widgets.NewSelect(nil, func(string) { b.fromDropdowns() })
	b.bass = widgets.NewSelect(nil, func(string) { b.fromDropdowns() })
	b.quality = widgets.NewSelect(nil, func(string) { b.fromDropdowns() })
	for _, s := range []*widgets.Select{b.root, b.bass, b.quality} {
		s.PlaceHolder = "?"
	}
	b.edit = widgets.NewButton("✎", func() {
		if entry.Hidden {
			entry.Show()
		} else {
			entry.Hide()
		}
	})
	entry.Hide()

	b.relabel()
	noteNames.onChange(b.relabel)

	prev := entry.OnChanged
	entry.OnChanged = func(text string) {
		if prev != nil {
			prev(text)
		}
		b.syncFromText(text)
	}
	b.syncFromText(entry.Text)

	top := container.NewBorder(nil, nil, nil, container.NewHBox(b.bass, b.edit), b.root)
	b.obj = container.NewVBox(top, b.quality, entry)
	return b
}

// relabel names the Root and Bass options in the chosen note style, keeping
// the selection (option index is the pitch class, +1 for Bass).
func (b *chordBar) relabel() {
	rootOpts := make([]string, len(b.roots))
	bassOpts := []string{noBassLabel}
	for i := range b.roots {
		name := theory.SpellRoot(i, noteNames.mode)
		rootOpts[i] = name
		bassOpts = append(bassOpts, name)
	}
	ri, bi := b.root.SelectedIndex(), b.bass.SelectedIndex()
	b.syncing = true
	defer func() { b.syncing = false }()
	b.root.Options, b.bass.Options = rootOpts, bassOpts
	b.root.Refresh()
	b.bass.Refresh()
	if ri >= 0 {
		b.root.SetSelectedIndex(ri)
	}
	if bi >= 0 {
		b.bass.SetSelectedIndex(bi)
	}
}

// rebuildQuality lists every catalog quality plus, when suffix is not one of
// them, a trailing "custom: <suffix>" entry. It returns the index of suffix.
func (b *chordBar) rebuildQuality(suffix string) int {
	var opts []string
	b.qualitySuffixes = b.qualitySuffixes[:0]
	idx := -1
	for gi, g := range b.groups {
		for qi, q := range g.Qualities {
			label := q.Label
			if qi == 0 {
				label = groupTags[gi] + ": " + label
			}
			if q.Suffix == suffix {
				idx = len(opts)
			}
			opts = append(opts, label)
			b.qualitySuffixes = append(b.qualitySuffixes, q.Suffix)
		}
	}
	if idx < 0 {
		idx = len(opts)
		opts = append(opts, "custom: "+suffix)
		b.qualitySuffixes = append(b.qualitySuffixes, suffix)
	}
	b.quality.Options = opts
	b.quality.Refresh()
	return idx
}

// syncFromText refreshes the dropdowns from a chord symbol; unparseable text
// leaves them as they were.
func (b *chordBar) syncFromText(text string) {
	root, suffix, bass, ok := theory.SplitChordSymbol(text)
	if !ok {
		return
	}
	b.syncing = true
	defer func() { b.syncing = false }()
	b.rootSp, b.suffix, b.bsp = root, suffix, bass
	rpc, _ := theory.ParseNote(root)
	b.root.SetSelectedIndex(rpc)
	b.quality.SetSelectedIndex(b.rebuildQuality(suffix))
	if bass == "" {
		b.bass.SetSelectedIndex(0)
	} else {
		bpc, _ := theory.ParseNote(bass)
		b.bass.SetSelectedIndex(bpc + 1)
	}
}

// symbol is the chord symbol the dropdowns currently describe.
func (b *chordBar) symbol() string {
	s := b.rootSp + b.suffix
	if b.bsp != "" {
		s += "/" + b.bsp
	}
	return s
}

// fromDropdowns applies the dropdown state to the entry.
func (b *chordBar) fromDropdowns() {
	if b.syncing {
		return
	}
	if i := b.root.SelectedIndex(); i >= 0 {
		if pc := theory.PitchClass(i); b.rootSp == "" || noteOf(b.rootSp) != pc {
			b.rootSp = theory.PickSpelling(pc, noteNames.mode)
		}
	}
	if i := b.quality.SelectedIndex(); i >= 0 && i < len(b.qualitySuffixes) {
		b.suffix = b.qualitySuffixes[i]
	}
	switch i := b.bass.SelectedIndex(); {
	case i <= 0:
		b.bsp = ""
	case noteOf(b.bsp) != i-1 || b.bsp == "":
		b.bsp = theory.PickSpelling(i-1, noteNames.mode)
	}
	b.entry.SetText(b.symbol())
}

func noteOf(s string) int {
	pc, ok := theory.ParseNote(s)
	if !ok {
		return -1
	}
	return pc
}
