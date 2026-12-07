package engine

// Effects, tone generators and drum voices register themselves in init()
// functions of their packages. Linking them here means every program that
// uses the engine gets all of them, and the registries are never empty.
import (
	_ "github.com/ruskilli/filogen/engine/fx/processors"
	_ "github.com/ruskilli/filogen/engine/fx/textures"
	_ "github.com/ruskilli/filogen/engine/instruments/drums"
	_ "github.com/ruskilli/filogen/engine/instruments/tones"
)
