package main

import (
	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
)

// Audition jobs for the bass glide (portamento): the three instrument modes
// on the same octave-jumping 16th line, a 303-style acid line with slide
// flags, and an 808-style sine sub with long glides.

func init() {
	extraJobs = append(extraJobs, []job{
		{"70-bass-glide-off.wav", glideLine(engine.GlideOff)},
		{"71-bass-glide-always.wav", glideLine(engine.GlideAlways)},
		{"72-bass-glide-legato.wav", glideLine(engine.GlideLegato)},
		{"73-bass-303-slides.wav", acidSlides},
		{"74-808-sub-glide.wav", sub808Glide},
	}...)
}

// staticChord fills the progression with one chord, so that the bass line is
// the same in every bar.
func staticChord(pat *engine.Pattern, sym string) {
	for i := range pat.Progression {
		pat.Progression[i] = theory.MustParseChord(sym)
	}
}

// glideLine is a 16th bass line that jumps by octaves and fifths, saw, glide
// time 80 ms.
func glideLine(mode engine.GlideMode) func() [][2]float32 {
	return func() [][2]float32 {
		p := solo("bass")
		p.Tempo, p.Swing = 100, 0
		p.Bass.Waveform = engine.Saw
		p.Bass.Cutoff, p.Bass.Resonance, p.Bass.EnvAmount = 700, 0.3, 0.4
		p.Bass.Decay, p.Bass.Level = 0.25, 0.6
		p.Bass.Glide, p.Bass.GlideTime = mode, 0.08
		pat := engine.DefaultPattern()
		staticChord(&pat, "Am")
		pat.Bass = [engine.StepsPerBar]engine.BassStep{}
		for s, semi := range []int{0, 12, 0, 12, 7, 19, 7, 12, 0, 12, 0, 12, 10, 22, 7, 12} {
			pat.Bass[s] = engine.BassStep{On: true, Semitone: semi}
		}
		return renderBars(p, pat, 4)
	}
}

// acidSlides is a classic acid line: saw, resonant filter with a strong
// envelope, and slide flags on a few steps. The instrument glide is off, so
// only the flagged steps glide.
func acidSlides() [][2]float32 {
	p := solo("bass")
	p.Tempo, p.Swing = 126, 0
	p.Bass.Waveform = engine.Saw
	p.Bass.Cutoff, p.Bass.Resonance, p.Bass.EnvAmount = 350, 0.75, 0.8
	p.Bass.Decay, p.Bass.Level = 0.22, 0.6
	p.Bass.Glide, p.Bass.GlideTime = engine.GlideOff, 0.06
	pat := engine.DefaultPattern()
	staticChord(&pat, "Am")
	pat.Bass = [engine.StepsPerBar]engine.BassStep{}
	type st struct {
		step, semi int
		slide      bool
	}
	for _, s := range []st{
		{0, 0, false}, {2, 0, false}, {3, 12, true}, {4, 0, false}, {6, 3, false}, {7, 7, true},
		{8, 0, false}, {10, 12, false}, {11, 10, true}, {12, 0, false}, {14, 5, false}, {15, 7, true},
	} {
		pat.Bass[s.step] = engine.BassStep{On: true, Semitone: s.semi, Slide: s.slide}
	}
	return renderBars(p, pat, 4)
}

// sub808Glide is a sine sub with long 200 ms glides between sparse low notes.
func sub808Glide() [][2]float32 {
	p := solo("bass")
	p.Tempo, p.Swing = 80, 0
	p.Bass.Waveform = engine.Sine
	p.Bass.Cutoff, p.Bass.Resonance, p.Bass.EnvAmount = 400, 0, 0
	p.Bass.Decay, p.Bass.Level = 1.2, 0.9
	p.Bass.Glide, p.Bass.GlideTime = engine.GlideAlways, 0.2
	pat := engine.DefaultPattern()
	staticChord(&pat, "F")
	pat.Bass = [engine.StepsPerBar]engine.BassStep{}
	for s, semi := range map[int]int{0: 0, 4: 7, 8: 3, 12: 10, 14: -5} {
		pat.Bass[s] = engine.BassStep{On: true, Semitone: semi}
	}
	return renderBars(p, pat, 4)
}
