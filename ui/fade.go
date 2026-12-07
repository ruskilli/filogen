package ui

import (
	"fyne.io/fyne/v2"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/ui/widgets"
)

// Fade transport: a second button next to Play that fades in when stopped
// and out when playing (Shift+Space). The lengths are chosen in the
// Transport menu and kept in preferences, one for each direction.

const (
	fadeInKey  = "fadeInSeconds"
	fadeOutKey = "fadeOutSeconds"

	defaultFadeIn  = 2.0
	defaultFadeOut = 4.0
)

// fadePresets are the lengths offered in the menu, in seconds.
var fadePresets = []float64{1, 2, 4, 8, 16}

// Fade button labels.
const (
	fadeStartLabel = "Fade in"
	fadeStopLabel  = "Fade out"
	fadingInLabel  = "Fading in…"
	fadingOutLabel = "Fading out…"
)

// fadeSeconds returns the stored fade length for key, or def when unset or
// not positive.
func fadeSeconds(key string, def float64) float64 {
	if v := fyne.CurrentApp().Preferences().FloatWithFallback(key, def); v > 0 {
		return v
	}
	return def
}

func fadeInSeconds() float64  { return fadeSeconds(fadeInKey, defaultFadeIn) }
func fadeOutSeconds() float64 { return fadeSeconds(fadeOutKey, defaultFadeOut) }

func setFadeSeconds(key string, v float64) {
	fyne.CurrentApp().Preferences().SetFloat(key, v)
}

// toggleFade is what the fade button and Shift+Space do: fade in when
// stopped, fade out when playing, and turn a running fade around.
func toggleFade(e *engine.Engine) {
	switch mode, _ := e.FadeState(); {
	case mode == engine.FadeDown:
		e.FadeIn(fadeInSeconds())
	case mode == engine.FadeUp, e.IsPlaying():
		e.FadeOut(fadeOutSeconds())
	default:
		e.FadeIn(fadeInSeconds())
	}
}

// fadeLabel is the fade button text for the engine's present state.
func fadeLabel(e *engine.Engine) string {
	switch mode, _ := e.FadeState(); {
	case mode == engine.FadeUp:
		return fadingInLabel
	case mode == engine.FadeDown:
		return fadingOutLabel
	case e.IsPlaying():
		return fadeStopLabel
	}
	return fadeStartLabel
}

// shiftHeld reports whether Shift is down; a variable so tests can set it.
var shiftHeld = widgets.FineMod

// installTransportKeys makes Space call toggle and Shift+Space call fade
// whenever nothing is focused. Fyne reports Shift+Space as a plain Space key
// event (it only turns Ctrl/Alt/Super combinations into shortcuts), so the
// modifier is read from the driver.
func installTransportKeys(c fyne.Canvas, toggle, fade func()) {
	c.SetOnTypedKey(func(k *fyne.KeyEvent) {
		if k.Name != fyne.KeySpace {
			return
		}
		if shiftHeld() {
			fade()
		} else {
			toggle()
		}
	})
}
