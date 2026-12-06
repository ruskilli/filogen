package main

import "github.com/ruskilli/filogen/engine"

// groove renders the existing kick/snare/hat from the engine on a dry master
// and mixes the new voices on top at the matching step times. It is kept in
// its own file because it depends on the engine's fixed pattern API.
func groove() [][2]float32 {
	const bpm, bars = 88, 4
	p := engine.DefaultParams()
	p.Tempo, p.Swing = bpm, 0
	p.Bass.Level, p.Chords.Level = 0, 0
	pat := engine.DefaultPattern()
	pat.Bass = [16]engine.BassStep{}
	pat.Hat = [16]bool{}
	e := engine.New()
	if err := e.SetChain(engine.Master, nil); err != nil {
		panic(err)
	}
	e.SetParams(p)
	e.SetPattern(pat)
	e.Play()

	var tempo float64 = bpm
	stepFrames := int(60 / tempo / 4 * engine.SampleRate)
	frames := bars * 16 * stepFrames
	base := e.Render(frames)

	shaker, ohat := newVoice("shaker"), newVoice("openhat")
	clap, rim := newVoice("clap"), newVoice("rim")
	crash, ride := newVoice("crash"), newVoice("ride")
	tl, tm, th := newVoice("tomlow"), newVoice("tommid"), newVoice("tomhigh")
	shaker.Set("level", 0.5)
	clap.Set("level", 0.6)
	ride.Set("level", 0.5)

	var hits []hit
	add := func(bar, step int, v engine.DrumVoice, vel float64) {
		hits = append(hits, hit{at: (bar*16 + step) * stepFrames, voice: v, vel: vel})
	}
	for bar := 0; bar < bars; bar++ {
		for s := 0; s < 16; s++ {
			vel := 0.5
			if s%4 == 0 {
				vel = 0.8
			}
			if bar%2 == 0 {
				add(bar, s, shaker, vel)
			} else if s%2 == 0 {
				add(bar, s, ride, vel+0.1)
			}
		}
		add(bar, 4, clap, 0.9)
		add(bar, 12, clap, 0.9)
		add(bar, 6, ohat, 0.7)
		add(bar, 14, ohat, 0.8)
		add(bar, 11, rim, 0.6)
	}
	add(0, 0, crash, 0.9)
	add(3, 12, th, 0.9)
	add(3, 13, tm, 0.9)
	add(3, 14, tl, 0.9)
	add(3, 15, tl, 1)

	mix := renderHits(frames, hits)
	for i := range base {
		base[i][0] += mix[i][0]
		base[i][1] += mix[i][1]
	}
	return base
}
