package main

import (
	"fmt"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/songs"
)

// Audition jobs for the drum voices (clap, cymbals, toms, rim, shaker): a
// one-shot per voice, a few behaviour demos and a groove through the tracker.

func init() {
	extraJobs = append(extraJobs, drumJobs()...)
}

// drumOneShotTypes are the registered drum voices in job order (80..89).
var drumOneShotTypes = []string{
	"clap", "crash", "openhat", "ride", "rim", "shaker", "splash", "tomhigh", "tomlow", "tommid",
}

func drumJobs() []job {
	var jobs []job
	for i, typ := range drumOneShotTypes {
		jobs = append(jobs, job{fmt.Sprintf("%d-drum-%s.wav", 80+i, typ), drumOneShots(typ)})
	}
	return append(jobs,
		job{"90-drums-toms-fill.wav", drumTomFill},
		job{"91-drums-shaker-twostroke.wav", drumShakerTwoStroke},
		job{"92-drums-openhat-choke.wav", drumOpenHatChoke},
		job{"93-drums-groove.wav", drumGroove},
	)
}

func newDrumVoice(typ string) engine.DrumVoice {
	v, err := engine.NewDrumVoice(typ)
	must(err)
	return v
}

// drumHit is one trigger at a sample offset.
type drumHit struct {
	at    int
	voice engine.DrumVoice
	vel   float64
	semis float64
}

// renderDrumHits plays the hits into a buffer of the given length in blocks
// of 256 frames. Triggers land on block boundaries: the audible offset is at
// most one block (6 ms), fine for auditioning.
func renderDrumHits(frames int, hits []drumHit) [][2]float32 {
	out := make([][2]float32, frames)
	const block = 256
	for pos := 0; pos < frames; pos += block {
		end := min(pos+block, frames)
		for _, h := range hits {
			if h.at >= pos && h.at < end {
				h.voice.Trigger(h.vel, h.semis)
			}
		}
		seen := map[engine.DrumVoice]bool{}
		for _, h := range hits {
			if !seen[h.voice] {
				seen[h.voice] = true
				h.voice.Process(out[pos:end])
			}
		}
	}
	return out
}

func sec(s float64) int { return int(s * engine.SampleRate) }

// drumOneShots plays 4 hits one second apart with a tail (longer for cymbals).
func drumOneShots(typ string) func() [][2]float32 {
	return func() [][2]float32 {
		v := newDrumVoice(typ)
		var hits []drumHit
		for i := 0; i < 4; i++ {
			hits = append(hits, drumHit{at: sec(float64(i) + 0.1), voice: v, vel: 1})
		}
		tail := 1.0
		if typ == "crash" || typ == "ride" {
			tail = 3
		}
		return renderDrumHits(sec(4.1+tail), hits)
	}
}

func drumTomFill() [][2]float32 {
	low, mid, high := newDrumVoice("tomlow"), newDrumVoice("tommid"), newDrumVoice("tomhigh")
	var hits []drumHit
	seq := []engine.DrumVoice{high, high, mid, mid, low, low}
	for i, v := range seq {
		hits = append(hits, drumHit{at: sec(0.1 + 0.22*float64(i)), voice: v, vel: 0.7 + 0.05*float64(i)})
	}
	// second pass: one voice played by note (C-4, then up a fourth, down)
	for i, s := range []float64{0, 5, 7, 12, 7, 0} {
		hits = append(hits, drumHit{at: sec(2 + 0.22*float64(i)), voice: low, vel: 0.9, semis: s})
	}
	return renderDrumHits(sec(4), hits)
}

func drumShakerTwoStroke() [][2]float32 {
	a, b := newDrumVoice("shaker"), newDrumVoice("shaker")
	b.Set("twostroke", 1)
	var hits []drumHit
	for i := 0; i < 4; i++ {
		hits = append(hits, drumHit{at: sec(0.1 + 0.5*float64(i)), voice: a, vel: 0.9})
		hits = append(hits, drumHit{at: sec(2.1 + 0.5*float64(i)), voice: b, vel: 0.9})
	}
	return renderDrumHits(sec(4.5), hits)
}

func drumOpenHatChoke() [][2]float32 {
	o := newDrumVoice("openhat")
	frames := sec(3)
	out := make([][2]float32, frames)
	const block = 256
	for pos := 0; pos < frames; pos += block {
		end := min(pos+block, frames)
		if pos == (sec(0.1)/block)*block {
			o.Trigger(1, 0)
		}
		if pos == (sec(1.6)/block)*block {
			o.Trigger(1, 0)
		}
		if pos == (sec(1.85)/block)*block {
			o.(engine.Choker).Choke()
		}
		o.Process(out[pos:end])
	}
	return out
}

// drumGroove renders the full-kit example song through the tracker: every
// drum voice is a real instrument there, with choke groups and mixer.
func drumGroove() [][2]float32 {
	data, err := songs.Open("full-kit")
	must(err)
	s, err := engine.UnmarshalFilo(data)
	must(err)
	e := engine.New()
	must(e.SetSong(s))
	return e.RenderSong(1)
}
