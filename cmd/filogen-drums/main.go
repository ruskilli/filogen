// Command filogen-drums renders each registered drum voice as one-shots
// (and a short groove) to WAV files so the voices can be judged by ear and by
// level numbers.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/ruskilli/filogen/engine"
)

type job struct {
	file   string
	render func() [][2]float32
}

func main() {
	out := flag.String("out", "", "output directory (required)")
	only := flag.String("only", "", "only render files whose name contains this substring")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "usage: filogen-drums -out DIR [-only NAME]")
		os.Exit(2)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var jobs []job
	for _, typ := range engine.DrumVoiceTypes() {
		jobs = append(jobs, job{typ + "-oneshot.wav", oneShots(typ)})
	}
	jobs = append(jobs,
		job{"toms-fill.wav", tomFill},
		job{"shaker-twostroke.wav", shakerTwoStroke},
		job{"openhat-choke.wav", openHatChoke},
		job{"groove.wav", groove},
	)

	fmt.Printf("%-26s %8s %9s %9s %9s\n", "file", "dur(s)", "peak dB", "rms dB", "dc")
	for _, j := range jobs {
		if *only != "" && !strings.Contains(j.file, *only) {
			continue
		}
		frames := j.render()
		f, err := os.Create(filepath.Join(*out, j.file))
		if err == nil {
			err = engine.WriteWAV(f, frames, engine.SampleRate)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		peak, rms, dc := measure(frames)
		fmt.Printf("%-26s %8.2f %9.1f %9.1f %9.4f\n", j.file,
			float64(len(frames))/engine.SampleRate, db(peak), db(rms), dc)
	}
}

func db(v float64) float64 {
	if v < 1e-9 {
		return -180
	}
	return 20 * math.Log10(v)
}

func measure(frames [][2]float32) (peak, rms, dc float64) {
	var sum, sq float64
	for _, f := range frames {
		for _, s := range f {
			v := float64(s)
			peak = math.Max(peak, math.Abs(v))
			sum += v
			sq += v * v
		}
	}
	n := float64(2 * len(frames))
	if n == 0 {
		return 0, 0, 0
	}
	return peak, math.Sqrt(sq / n), sum / n
}

func newVoice(typ string) engine.DrumVoice {
	v, err := engine.NewDrumVoice(typ)
	if err != nil {
		panic(err)
	}
	return v
}

// hit is one trigger at a sample offset.
type hit struct {
	at    int
	voice engine.DrumVoice
	vel   float64
	semis float64
}

// renderHits plays the hits into a buffer of the given length in blocks of 256.
func renderHits(frames int, hits []hit) [][2]float32 {
	out := make([][2]float32, frames)
	const block = 256
	for pos := 0; pos < frames; pos += block {
		end := min(pos+block, frames)
		for _, h := range hits {
			if h.at >= pos && h.at < end {
				// Triggers land on block boundaries: the audible offset is
				// at most one block (6 ms), fine for auditioning.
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

// oneShots plays 4 hits one second apart with a tail.
func oneShots(typ string) func() [][2]float32 {
	return func() [][2]float32 {
		v := newVoice(typ)
		var hits []hit
		for i := 0; i < 4; i++ {
			hits = append(hits, hit{at: sec(float64(i) + 0.1), voice: v, vel: 1})
		}
		tail := 1.0
		if typ == "crash" || typ == "ride" {
			tail = 3
		}
		// Re-spaced for long cymbals: still 1 s apart, tail is the last hit's ring.
		return renderHits(sec(4.1+tail), hits)
	}
}

func tomFill() [][2]float32 {
	low, mid, high := newVoice("tomlow"), newVoice("tommid"), newVoice("tomhigh")
	var hits []hit
	seq := []engine.DrumVoice{high, high, mid, mid, low, low}
	for i, v := range seq {
		hits = append(hits, hit{at: sec(0.1 + 0.22*float64(i)), voice: v, vel: 0.7 + 0.05*float64(i)})
	}
	// second pass: one voice played by note (C-4, then up a fourth, down)
	for i, s := range []float64{0, 5, 7, 12, 7, 0} {
		hits = append(hits, hit{at: sec(2 + 0.22*float64(i)), voice: low, vel: 0.9, semis: s})
	}
	return renderHits(sec(4), hits)
}

func shakerTwoStroke() [][2]float32 {
	a, b := newVoice("shaker"), newVoice("shaker")
	b.Set("twostroke", 1)
	var hits []hit
	for i := 0; i < 4; i++ {
		hits = append(hits, hit{at: sec(0.1 + 0.5*float64(i)), voice: a, vel: 0.9})
		hits = append(hits, hit{at: sec(2.1 + 0.5*float64(i)), voice: b, vel: 0.9})
	}
	return renderHits(sec(4.5), hits)
}

func openHatChoke() [][2]float32 {
	o := newVoice("openhat")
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
