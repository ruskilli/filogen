package main

import "github.com/ruskilli/filogen/engine"

// keysThrough renders the default chords (Keys mode, solo, dry master) for
// bars bars through the given effects on the Chords chain.
func keysThrough(bars int, spec ...engine.EffectSpec) func() [][2]float32 {
	return func() [][2]float32 {
		p := solo("chords")
		p.Chords = engine.ChordDefaults(engine.ChordKeys)
		e := newEngine(p, engine.DefaultPattern())
		must(e.SetChain(engine.Chords, spec))
		return fadeOut(e.Render(bars * framesPerBar(p.Tempo)))
	}
}

func init() {
	extraJobs = append(extraJobs, []job{
		{"29-fx-chorus.wav", keysThrough(2, fx("chorus", nil))},
		{"30-fx-flanger.wav", keysThrough(2, fx("flanger", nil))},
		{"31-fx-phaser.wav", keysThrough(2, fx("phaser", nil))},
		{"32-fx-tremolo.wav", keysThrough(2, fx("tremolo", nil))},
		{"33-fx-delay.wav", keysThrough(2, fx("delay", nil))},
		{"34-fx-reverb.wav", keysThrough(2, fx("reverb", nil))},
		{"35-mix-keys-chorus-reverb.wav", mix(4, chains{engine.Chords: {fx("chorus", nil), fx("reverb", nil)}})},
	}...)
}
