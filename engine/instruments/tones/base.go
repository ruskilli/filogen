// Package tones holds the tone generators of the tonal tracker instruments
// (pad, keys, epiano, piano, organ, harpsichord, guitar, ukulele and the
// mallets): the ToneGen and ToneVoice interfaces, the registry and the
// generators themselves. The chord layer that drives them is in package
// engine (chords.go).
package tones

import "github.com/ruskilli/filogen/engine/param"

// base is the parameter plumbing every tone generator embeds: call init in
// the constructor and read parameters in the voices with v(index). The
// parameters are atomic, so Set may be called from any goroutine.
type base struct{ param.Base }

func (b *base) init(typ string, specs ...param.ParamSpec) { b.Init(typ, specs...) }

// v returns the current value of parameter i.
func (b *base) v(i int) float64 { return b.V(i) }
