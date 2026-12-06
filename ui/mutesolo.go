package ui

import (
	"fmt"
	"image/color"
	"math"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
)

// Per-channel strip: name | M | S | volume knob | pan knob | chain on/off + FX. The grid rows
// are the channels (row i is channel i). channelStrip takes any channel index,
// so a dynamic list of rows can reuse it.
//
// Mute and solo are runtime-only engine state (see engine/mute.go); volume
// and pan are song settings saved in the .filo file.

var (
	colMuteOn = color.RGBA{236, 150, 30, 255} // amber
	colSoloOn = color.RGBA{200, 220, 50, 255} // yellow-green
	colMSOff  = color.RGBA{44, 56, 50, 255}
	colMSText = color.RGBA{150, 200, 165, 255}
	colMSDark = color.RGBA{14, 18, 16, 255}
)

// msButton is a small lit toggle (M or S). It is not Focusable, so a click
// leaves focus where it was and Space keeps toggling playback.
type msButton struct {
	widget.BaseWidget
	text   string
	litCol color.RGBA
	on     bool
	toggle func()
	w      float32 // minimum width (0: square)
	bg     *canvas.Rectangle
	label  *canvas.Text
}

func newMSButton(text string, lit color.RGBA, toggle func()) *msButton {
	b := &msButton{text: text, litCol: lit, toggle: toggle}
	b.bg = canvas.NewRectangle(colMSOff)
	b.bg.CornerRadius = 3
	b.label = canvas.NewText(text, colMSText)
	b.label.TextSize = 12
	b.label.TextStyle = fyne.TextStyle{Bold: true}
	b.label.Alignment = fyne.TextAlignCenter
	b.ExtendBaseWidget(b)
	return b
}

func (b *msButton) set(on bool) {
	b.on = on
	if on {
		b.bg.FillColor, b.label.Color = b.litCol, colMSDark
	} else {
		b.bg.FillColor, b.label.Color = colMSOff, colMSText
	}
	b.bg.Refresh()
	b.label.Refresh()
}

// Tapped implements fyne.Tappable.
func (b *msButton) Tapped(*fyne.PointEvent) { b.toggle() }

// MinSize implements fyne.Widget.
func (b *msButton) MinSize() fyne.Size { return fyne.NewSize(max(22, b.w), 22) }

// CreateRenderer implements fyne.Widget.
func (b *msButton) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(b.bg, container.NewCenter(b.label)))
}

// strip is the control group of one channel.
type strip struct {
	e        *engine.Engine
	ch       int
	m, s     *msButton
	vol, pan *knob
	label    *widget.Label // dimmed while the channel is silent; may be nil
}

var (
	stripsMu sync.Mutex
	strips   = map[*engine.Engine][]*strip{}
)

// refreshStrips updates every strip of e after a mute or solo change: solo on
// one channel changes the effective silence of the others.
func refreshStrips(e *engine.Engine) {
	stripsMu.Lock()
	list := append([]*strip(nil), strips[e]...)
	stripsMu.Unlock()
	for _, s := range list {
		s.refresh()
	}
}

func (s *strip) refresh() {
	s.m.set(s.e.ChannelMute(s.ch))
	s.s.set(s.e.ChannelSolo(s.ch))
	if s.label != nil {
		imp := widget.MediumImportance
		if !s.e.ChannelAudible(s.ch) {
			imp = widget.LowImportance
		}
		if s.label.Importance != imp {
			s.label.Importance = imp
			s.label.Refresh()
		}
	}
	s.vol.SetValue(gainToDB(s.e.ChannelVolume(s.ch)))
	s.pan.SetValue(s.e.ChannelPan(s.ch))
}

func gainToDB(g float64) float64  { return 20 * math.Log10(g) }
func dbToGain(db float64) float64 { return math.Pow(10, db/20) }

var volSpec = knobSpec{
	Min: gainToDB(0.01), Max: gainToDB(engine.VolumeMax), Default: 0,
	Format: func(db float64) string { return fmt.Sprintf("%+.1f dB", db) },
}

var panSpec = knobSpec{
	Min: -1, Max: 1, Default: 0, Bipolar: true,
	Format: func(p float64) string {
		n := int(math.Round(math.Abs(p) * 100))
		switch {
		case n == 0:
			return "C"
		case p < 0:
			return fmt.Sprintf("L%d", n)
		}
		return fmt.Sprintf("R%d", n)
	},
}

// channelStrip returns name followed by M, S, volume and pan for channel ch.
// label, when not nil, is the name's label and is dimmed while the channel is
// effectively silent. The strip refreshes itself after any mute/solo change
// made through it or through the keyboard shortcuts.
func channelStrip(e *engine.Engine, ch int, rowName string, name fyne.CanvasObject, label *widget.Label) fyne.CanvasObject {
	s := &strip{e: e, ch: ch, label: label}
	s.m = newMSButton("M", colMuteOn, func() {
		e.SetChannelMute(ch, !e.ChannelMute(ch))
		refreshStrips(e)
	})
	s.s = newMSButton("S", colSoloOn, func() {
		e.SetChannelSolo(ch, !e.ChannelSolo(ch))
		refreshStrips(e)
	})
	s.vol = newKnob(volSpec, gainToDB(e.ChannelVolume(ch)), func(db float64) {
		e.SetChannelVolume(ch, dbToGain(db))
	})
	s.pan = newKnob(panSpec, e.ChannelPan(ch), func(p float64) {
		if math.Abs(p) < 0.02 {
			p = 0
		}
		e.SetChannelPan(ch, p)
	})
	stripsMu.Lock()
	strips[e] = append(strips[e], s)
	stripsMu.Unlock()
	s.refresh()
	inst := instrumentForRow(e, rowName)
	return container.NewHBox(name, s.m, s.s, s.vol, s.pan,
		instButton(e, fxTarget{inst: inst, name: rowName, instrument: true}),
		fxControl(e, fxTarget{inst: inst, name: rowName}).obj)
}

// stripPlaceholder is an empty cell as wide as a strip, for header rows.
func stripPlaceholder(name fyne.CanvasObject) fyne.CanvasObject {
	return container.NewHBox(name,
		container.NewGridWrap(fyne.NewSize(22, 22)),
		container.NewGridWrap(fyne.NewSize(22, 22)),
		container.NewGridWrap(fyne.NewSize(knobSize, knobSize)),
		container.NewGridWrap(fyne.NewSize(knobSize, knobSize)),
		container.NewGridWrap(fyne.NewSize(instButtonW, 22)),
		container.NewGridWrap(fyne.NewSize(fxCellW-4, 22)))
}

// gridRowChannel maps a step-grid row name to its channel; -1 for none.
func gridRowChannel(name string) int {
	switch name {
	case "Kick":
		return engine.ChanKick
	case "Snare":
		return engine.ChanSnare
	case "Hat":
		return engine.ChanHat
	case "Bass":
		return engine.ChanBass
	case "Chord":
		return engine.ChanChords
	}
	return -1
}

// rowStrip is the grid hook: the name cell of a grid row with its strip.
func rowStrip(e *engine.Engine, rowName string, name fyne.CanvasObject, label *widget.Label) fyne.CanvasObject {
	if ch := gridRowChannel(rowName); ch >= 0 {
		return channelStrip(e, ch, rowName, name, label)
	}
	return stripPlaceholder(name)
}

// installMuteSoloShortcuts binds Ctrl+1..9 to mute and Ctrl+Shift+1..9 to
// solo on channels 1..9 (the main menu uses Ctrl+0 and other letters/arrows).
func installMuteSoloShortcuts(c fyne.Canvas, e *engine.Engine) {
	keys := []fyne.KeyName{fyne.Key1, fyne.Key2, fyne.Key3, fyne.Key4, fyne.Key5, fyne.Key6, fyne.Key7, fyne.Key8, fyne.Key9}
	for i, k := range keys {
		i := i
		c.AddShortcut(&desktop.CustomShortcut{KeyName: k, Modifier: fyne.KeyModifierControl}, func(fyne.Shortcut) {
			e.SetChannelMute(i, !e.ChannelMute(i))
			refreshStrips(e)
		})
		c.AddShortcut(&desktop.CustomShortcut{KeyName: k, Modifier: fyne.KeyModifierControl | fyne.KeyModifierShift}, func(fyne.Shortcut) {
			e.SetChannelSolo(i, !e.ChannelSolo(i))
			refreshStrips(e)
		})
	}
}

// instrumentForRow is the instrument a grid row plays (and whose effect chain
// and settings its buttons edit); 0 when the song has none.
func instrumentForRow(e *engine.Engine, rowName string) int {
	if ch := gridRowChannel(rowName); ch >= 0 {
		return e.GridInstrument(ch)
	}
	return 0
}
