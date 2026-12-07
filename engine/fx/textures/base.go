// Package textures holds the effects that generate sound and add it to the
// signal: vinyl, rain, wind and stream. Each registers itself with
// fx.RegisterEffect in init.
package textures

import (
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

// base is the parameter plumbing every texture embeds: call init in the
// constructor and read parameters in Process with v(index).
type base struct{ fx.Base }

func (b *base) init(typ string, kind fx.Kind, specs ...param.ParamSpec) {
	b.Init(typ, kind, specs...)
}

// v returns the current value of parameter i.
func (b *base) v(i int) float64 { return b.V(i) }
