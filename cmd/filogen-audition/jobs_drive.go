package main

import "github.com/ruskilli/filogen/engine"

// Audition jobs for the drive and dynamics effects (overdrive, distortion,
// fuzz, autowah, compressor, eq).

func init() {
	extraJobs = append(extraJobs, driveJobs()...)
}

// driveSolo renders bars of one soloed instrument, dry except for spec on the
// given chain target.
func driveSolo(inst string, bars int, tune func(*engine.Params), target engine.ChainTarget, spec ...engine.EffectSpec) func() [][2]float32 {
	return func() [][2]float32 {
		p := solo(inst)
		if tune != nil {
			tune(&p)
		}
		e := newEngine(p, engine.DefaultPattern())
		must(e.SetChain(target, spec))
		return fadeOut(e.Render(bars * framesPerBar(p.Tempo)))
	}
}

func sawBass(p *engine.Params) { p.Bass.Waveform = engine.Saw }

func driveJobs() []job {
	return []job{
		{"36-fx-overdrive-bass.wav", driveSolo("bass", 2, sawBass, engine.Bass,
			fx("overdrive", map[string]float64{"gain": 0.6, "tone": 2500, "level": 3}))},
		{"37-fx-distortion-keys.wav", driveSolo("chords", 2, func(p *engine.Params) { p.Chords = engine.ChordDefaults(engine.ChordKeys) }, engine.Chords,
			fx("distortion", map[string]float64{"gain": 0.55, "hardness": 0.5, "lowcut": 150, "tone": 4000, "level": -8}))},
		{"38-fx-fuzz-bass.wav", driveSolo("bass", 2, sawBass, engine.Bass,
			fx("fuzz", map[string]float64{"gain": 0.7, "bias": 0.25, "tone": 2200, "level": -1.5}))},
		{"39-fx-autowah-bass.wav", driveSolo("bass", 2, sawBass, engine.Bass,
			fx("autowah", map[string]float64{"sensitivity": 0.7, "minfreq": 100, "maxfreq": 1500, "resonance": 0.6, "level": 6}))},
		{"40-fx-compressor-drums.wav", driveSolo("drums", 2, nil, engine.Drums,
			fx("compressor", map[string]float64{"threshold": -22, "ratio": 6, "attack": 5, "release": 150, "knee": 6, "makeup": 10}))},
		{"41-fx-eq-mix.wav", mix(2, chains{engine.Master: {
			fx("eq", map[string]float64{"lowgain": 4, "highgain": -6}),
		}})},
	}
}
