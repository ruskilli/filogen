package engine

import "github.com/ruskilli/filogen/theory"

// Guitar: nylon/acoustic Karplus-Strong, six strings in standard tuning
// (E2 A2 D3 G3 B3 E4) with playable shapes from theory.FretboardVoicer.
//
// Parameters:
//
//	body        soundboard resonance blend (bus, shared by all strings)
//	brightness  pluck and loop brightness (also follows velocity)
//	pluckpos    plucking position along the string (comb), fraction of length
//	decay       sustain time of a middle string in seconds
//	damping     palm mute: shorter, darker notes
//	release     fret-off damping time after NoteOff
//	pick        pick/nail transient noise
//	steel       0 nylon .. 1 steel: brighter, longer, more attack
//
// Strum (Sxx, 15-35 ms is natural) and strumdir come from the chord layer.
// See tone_pluck_common.go for the retrigger behaviour.
func init() {
	registerPluck(&pluckProfile{
		name:      "guitar",
		voicer:    theory.GuitarVoicer,
		maxVoices: 6,
		refFreq:   196,
		modes:     [3]pluckMode{{100, 6, 1.0}, {205, 8, 0.8}, {410, 5, 0.5}},
		layer:     LayerDefaults{Cutoff: 7000, Level: 0.85},
		outGain:   0.3,
		specs:     pluckSpecs(0.5, 0.5, 0.17, 3.0, 0, 0.12, 0.3, 0),
	})
}
