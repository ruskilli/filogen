package main

import (
	"math"

	"github.com/ruskilli/filogen/engine"
)

// Audition jobs for the autowah. A wah needs mid-range harmonics and
// articulation, so these use staccato keys, a mid-register saw lead, held pads
// and a hand-swept pedal rather than a low sustained bass.

func init() {
	extraJobs = append(extraJobs, wahJobs()...)
}

// wahSteps turns step indices into chord triggers of the given length.
func wahSteps(length int, steps ...int) [engine.StepsPerBar]engine.ChordStep {
	var cs [engine.StepsPerBar]engine.ChordStep
	for _, s := range steps {
		cs[s] = engine.ChordStep{On: true, Length: length}
	}
	return cs
}

// wahKeys is the funk-keys setup: soloed chords in Keys mode, 16th stabs.
func wahKeys() (engine.Params, engine.Pattern) {
	p := solo("chords")
	p.Chords = engine.ChordDefaults(engine.ChordKeys)
	p.Chords.Release = 0.08
	p.Chords.Level = 0.7
	pat := engine.DefaultPattern()
	pat.ChordSteps = wahSteps(1, 0, 3, 4, 6, 7, 10, 12, 14, 15)
	return p, pat
}

func wahSawLead() (engine.Params, engine.Pattern) {
	p := solo("bass")
	p.Bass.Waveform = engine.Saw
	p.Bass.Cutoff = 5000
	p.Bass.EnvAmount = 0
	p.Bass.Glide = 0.01
	p.Bass.Decay = 0.35
	p.Bass.Level = 0.5
	pat := engine.DefaultPattern()
	pat.Transpose = 12
	pat.Bass = [engine.StepsPerBar]engine.BassStep{}
	for s, semi := range map[int]int{0: 12, 2: 15, 4: 17, 6: 19, 8: 22, 10: 19, 12: 17, 14: 15} {
		pat.Bass[s] = engine.BassStep{On: true, Semitone: semi}
	}
	return p, pat
}

func wahRender(p engine.Params, pat engine.Pattern, target engine.ChainTarget, bars int, spec ...engine.EffectSpec) func() [][2]float32 {
	return func() [][2]float32 {
		e := newEngine(p, pat)
		must(e.SetChain(target, spec))
		return fadeOut(e.Render(bars * framesPerBar(p.Tempo)))
	}
}

// wahManualSweep moves the pedal 0 to 1 to 0 over bars bars, setting the
// parameter every 1/32 note, while keys chords ring on every beat.
func wahManualSweep(bars int) func() [][2]float32 {
	return func() [][2]float32 {
		p, pat := wahKeys()
		p.Chords.Release = 0.4
		pat.ChordSteps = wahSteps(4, 0, 4, 8, 12)
		e := newEngine(p, pat)
		must(e.SetChain(engine.Chords, []engine.EffectSpec{fx("autowah", map[string]float64{"source": 2, "resonance": 0.7})}))
		total := bars * framesPerBar(p.Tempo)
		n := bars * 32
		var out [][2]float32
		for i := 0; i < n; i++ {
			pedal := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
			must(e.UpdateEffectParam(engine.Chords, 0, "pedal", pedal))
			out = append(out, e.Render(total*(i+1)/n-total*i/n)...)
		}
		return fadeOut(out)
	}
}

func wahJobs() []job {
	kp, kpat := wahKeys()
	sp, spat := wahSawLead()
	padP := solo("chords")
	padP.Chords = engine.ChordDefaults(engine.ChordPad)
	padP.Chords.Level = 0.7
	lfoHz := padP.Tempo / 60 * 2 // 1/8 note; TODO use a division once effects get the tempo
	return []job{
		{"39b-wah-funk-keys.wav", wahRender(kp, kpat, engine.Chords, 4, fx("autowah", nil))},
		{"39c-wah-saw-lead.wav", wahRender(sp, spat, engine.Bass, 4, fx("autowah", map[string]float64{"sensitivity": 0.7}))},
		{"39d-wah-lfo.wav", wahRender(padP, engine.DefaultPattern(), engine.Chords, 4,
			fx("autowah", map[string]float64{"source": 1, "rate": lfoHz, "resonance": 0.65}))},
		{"39e-wah-manual-sweep.wav", wahManualSweep(4)},
	}
}
