// Package widgets holds the reusable, application-independent building blocks
// of the filogen UI: the rotary Knob, the lit M/S/FX toggle, the bar chip,
// labelled slider rows and focus-releasing wrappers around Fyne's standard
// widgets. It knows nothing about the engine and does not import package ui.
//
// # Focus-releasing, so Space toggles play
//
// Fyne delivers a key press to the canvas-level handler only when nothing is
// focused; otherwise the focused widget gets it (a Check or Button activates
// on Space, an Entry types it). filogen wants Space to always toggle playback,
// so Button, Check, Slider and Select hand focus straight back to the canvas
// when they gain it: clicks still work, they just never leave a focus that
// would swallow Space. Knob, BarChip and MSButton are simply not Focusable.
// ChordEntry is the one widget that legitimately keeps focus (it is a text
// entry), so it forwards Space to a toggle callback instead of typing it.
// Any new widget placed in the main window should follow the same convention.
package widgets
