package ui

import (
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"github.com/ruskilli/filogen/engine"
)

// FX windows: the chain editor of one channel (or of the master) lives in
// its own non-modal window, opened from the FX button of a grid row or of the
// master row. There is one window per chain; tapping FX again focuses it.
// Windows edit the engine live, so there is nothing to sync back; when the
// song is replaced (File > New/Open) the body is rebuilt and every window is
// closed (fxHub.closeAll from the body's stop function).
//
// Group chains (the Drums, Bass and Chords targets of engine.SetChain) are no
// longer reachable from the UI: every row edits its own instrument. When real
// buses exist, a group header row ("Drums bus") gets its own FX button by
// building an fxTarget for the bus and calling fxControl like a row does.

const (
	fxWinW = 420
	fxWinH = 520
)

// fxTarget names the chain an FX control edits: the master chain or the
// chain of one instrument. name is the row name ("Kick", "Master").
type fxTarget struct {
	master bool
	inst   int
	name   string
	// instrument selects the instrument settings window (instwindow.go)
	// instead of the effect chain window.
	instrument bool
}

func (t fxTarget) title() string {
	if t.instrument {
		return t.name + " — instrument"
	}
	return t.name + " — effects"
}

// valid reports whether the target exists (a row may have no instrument).
func (t fxTarget) valid() bool { return (t.master && !t.instrument) || t.inst > 0 }

func (t fxTarget) chain(e *engine.Engine) engine.ChainSpec {
	if t.master {
		return e.Chain(engine.Master)
	}
	return e.InstrumentChain(t.inst)
}

func (t fxTarget) bypassed(e *engine.Engine) bool {
	if t.master {
		return e.MasterChainBypass()
	}
	return e.InstrumentChainBypass(t.inst)
}

func (t fxTarget) setBypassed(e *engine.Engine, on bool) {
	if t.master {
		e.SetMasterChainBypass(on)
	} else if err := e.SetInstrumentChainBypass(t.inst, on); err != nil {
		fyne.LogError("chain bypass", err)
	}
}

func (t fxTarget) editor(e *engine.Engine) *chainEditor {
	if t.master {
		return newChainEditor(e, engine.Master)
	}
	return newInstrumentChainEditor(e, t.inst)
}

// fxWindow is one open chain editor window.
type fxWindow struct {
	t   fxTarget
	win fyne.Window
	ed  *chainEditor // effect windows
	// inst is set for instrument windows.
	inst *instEditor
}

// fxHub tracks the open FX windows of one engine.
type fxHub struct {
	e      *engine.Engine
	toggle func() // play/stop, for Space inside an FX window

	mu   sync.Mutex
	wins map[fxTarget]*fxWindow
}

var (
	hubsMu sync.Mutex
	hubs   = map[*engine.Engine]*fxHub{}
)

// newFXHub registers the hub of e (replacing an older one, whose windows are
// closed).
func newFXHub(e *engine.Engine, toggle func()) *fxHub {
	h := &fxHub{e: e, toggle: toggle, wins: map[fxTarget]*fxWindow{}}
	hubsMu.Lock()
	old := hubs[e]
	hubs[e] = h
	hubsMu.Unlock()
	if old != nil {
		old.closeAll()
	}
	return h
}

func hubFor(e *engine.Engine) *fxHub {
	hubsMu.Lock()
	defer hubsMu.Unlock()
	return hubs[e]
}

// release closes the windows and unregisters the hub.
func (h *fxHub) release() {
	h.closeAll()
	hubsMu.Lock()
	if hubs[h.e] == h {
		delete(hubs, h.e)
	}
	hubsMu.Unlock()
	fxCtlsMu.Lock()
	delete(fxCtls, h.e)
	fxCtlsMu.Unlock()
}

// isOpen reports whether t has an open window.
func (h *fxHub) isOpen(t fxTarget) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.wins[t] != nil
}

// open shows the window of t, creating it on first use and otherwise
// focusing it.
func (h *fxHub) open(t fxTarget) *fxWindow {
	if !t.valid() || fyne.CurrentApp() == nil {
		return nil
	}
	h.mu.Lock()
	w := h.wins[t]
	h.mu.Unlock()
	if w != nil {
		if w.ed != nil {
			w.ed.refresh() // the engine may have changed under it
		}
		w.win.Show()
		w.win.RequestFocus()
		return w
	}
	win := fyne.CurrentApp().NewWindow(t.title())
	w = &fxWindow{t: t, win: win}
	var body fyne.CanvasObject
	if t.instrument {
		w.inst = newInstEditor(h.e, t.inst)
		body = w.inst.obj
	} else {
		w.ed = t.editor(h.e)
		w.ed.onChange = func() { refreshFX(h.e) }
		body = w.ed.obj
	}
	win.SetContent(container.NewVScroll(container.NewPadded(body)))
	win.Canvas().SetOnTypedKey(func(k *fyne.KeyEvent) {
		switch k.Name {
		case fyne.KeyEscape:
			h.closeWindow(t)
		case fyne.KeySpace:
			if h.toggle != nil {
				h.toggle()
			}
		}
	})
	win.SetOnClosed(func() { h.forget(t, w) })
	win.Resize(fyne.NewSize(fxWinW, fxWinH))
	h.mu.Lock()
	h.wins[t] = w
	h.mu.Unlock()
	win.Show()
	refreshFX(h.e)
	return w
}

func (h *fxHub) forget(t fxTarget, w *fxWindow) {
	h.mu.Lock()
	if h.wins[t] == w {
		delete(h.wins, t)
	}
	h.mu.Unlock()
	refreshFX(h.e)
}

func (h *fxHub) closeWindow(t fxTarget) {
	h.mu.Lock()
	w := h.wins[t]
	h.mu.Unlock()
	if w != nil {
		h.forget(t, w)
		w.win.Close()
	}
}

func (h *fxHub) closeAll() {
	h.mu.Lock()
	ws := make([]*fxWindow, 0, len(h.wins))
	for _, w := range h.wins {
		ws = append(ws, w)
	}
	h.wins = map[fxTarget]*fxWindow{}
	h.mu.Unlock()
	for _, w := range ws {
		w.win.Close()
	}
}

// count is the number of open windows.
func (h *fxHub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.wins)
}
