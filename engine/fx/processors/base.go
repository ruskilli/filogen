// Package processors holds the effects that transform the signal running
// through them: tape, telephone, crush, tone, saturation, chorus, flanger,
// phaser, tremolo, delay, reverb, autowah, overdrive, distortion, fuzz,
// compressor and eq. Each registers itself with fx.RegisterEffect in init.
package processors

import (
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

// base is the parameter plumbing every processor embeds: call init in the
// constructor and read parameters in Process with v(index).
type base struct{ fx.Base }

func (b *base) init(typ string, kind fx.Kind, specs ...param.ParamSpec) {
	b.Init(typ, kind, specs...)
}

// v returns the current value of parameter i.
func (b *base) v(i int) float64 { return b.V(i) }
