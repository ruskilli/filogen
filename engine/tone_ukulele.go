package engine

import "github.com/ruskilli/filogen/theory"

// Ukulele: the plucked-string voice of tone_pluck_common.go with four
// re-entrant strings (G4 C4 E4 A4), a smaller body (resonances near 330, 660
// and 1100 Hz), shorter sustain and a snappier nail transient. Parameters are
// those of the guitar (see tone_guitar.go).
func init() {
	registerPluck(&pluckProfile{
		name:      "ukulele",
		voicer:    theory.UkuleleVoicer,
		maxVoices: 4,
		refFreq:   330,
		modes:     [3]pluckMode{{330, 7, 1.0}, {660, 8, 0.7}, {1100, 6, 0.4}},
		layer:     LayerDefaults{Cutoff: 8500, Level: 1.0},
		outGain:   0.3,
		specs:     pluckSpecs(0.5, 0.6, 0.2, 1.5, 0, 0.1, 0.25, 0),
	})
}
