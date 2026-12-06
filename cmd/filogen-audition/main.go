// Command filogen-audition renders short, isolated WAV files of each engine
// instrument and a few full mixes so sound design can be judged by ear and by
// level numbers, without any UI.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
)

type job struct {
	file   string
	render func() [][2]float32
}

// extraJobs lets other files in this package contribute jobs from init().
var extraJobs []job

func main() {
	out := flag.String("out", "", "output directory (required)")
	only := flag.String("only", "", "only render files whose name contains this substring (e.g. kick, bass-saw, mix)")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "usage: filogen-audition -out DIR [-only NAME]")
		os.Exit(2)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("%-34s %8s %9s %9s %9s\n", "file", "dur(s)", "peak dB", "rms dB", "dc")
	for _, j := range append(jobs(), extraJobs...) {
		if *only != "" && !strings.Contains(j.file, *only) {
			continue
		}
		frames := j.render()
		if err := writeFile(filepath.Join(*out, j.file), frames); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		peak, rms, dc := measure(frames)
		fmt.Printf("%-34s %8.2f %9.1f %9.1f %9.4f\n", j.file,
			float64(len(frames))/engine.SampleRate, db(peak), db(rms), dc)
	}
}

func writeFile(path string, frames [][2]float32) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := engine.WriteWAV(f, frames, engine.SampleRate); err != nil {
		f.Close()
		return err
	}
	return f.Close()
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

func framesPerBar(bpm float64) int {
	return int(float64(engine.StepsPerBar) * 60 / bpm / 4 * engine.SampleRate)
}

// fadeOut applies a short linear fade to avoid a click at the end.
func fadeOut(f [][2]float32) [][2]float32 {
	n := min(len(f), engine.SampleRate/50)
	for i := 0; i < n; i++ {
		g := float32(n-i) / float32(n)
		f[len(f)-n+i][0] *= g
		f[len(f)-n+i][1] *= g
	}
	return f
}

// solo returns params with only the named instrument audible (render it on a dry engine).
func solo(inst string) engine.Params {
	p := engine.DefaultParams()
	p.Drums = engine.DrumParams{}
	p.Bass.Level = 0
	p.Chords.Level = 0
	switch inst {
	case "kick":
		p.Drums.KickLevel = 1
	case "snare":
		p.Drums.SnareLevel = 1
	case "hat":
		p.Drums.HatLevel = 1
	case "drums":
		p.Drums = engine.DefaultParams().Drums
	case "bass":
		p.Bass.Level = engine.DefaultParams().Bass.Level
	case "chords":
		p.Chords.Level = engine.DefaultParams().Chords.Level
	}
	return p
}

// newEngine returns a playing engine with every effect chain empty (dry).
func newEngine(p engine.Params, pat engine.Pattern) *engine.Engine {
	e := engine.New()
	must(e.SetChain(engine.Master, nil))
	e.SetParams(p)
	e.SetPattern(pat)
	e.Play()
	return e
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func renderBars(p engine.Params, pat engine.Pattern, bars int) [][2]float32 {
	e := newEngine(p, pat)
	return fadeOut(e.Render(bars * framesPerBar(p.Tempo)))
}

// oneShot plays a single hit on step 0 of each of 4 bars at 120 BPM (2 s apart).
func oneShot(inst string) func() [][2]float32 {
	return func() [][2]float32 {
		p := solo(inst)
		p.Tempo, p.Swing = 120, 0
		pat := engine.DefaultPattern()
		pat.Kick, pat.Snare, pat.Hat = [16]bool{}, [16]bool{}, [16]bool{}
		pat.Bass = [16]engine.BassStep{}
		switch inst {
		case "kick":
			pat.Kick[0] = true
		case "snare":
			pat.Snare[0] = true
		case "hat":
			pat.Hat[0] = true
		}
		return renderBars(p, pat, 4)
	}
}

func drumLoop() [][2]float32 {
	p := solo("drums")
	pat := engine.DefaultPattern()
	return renderBars(p, pat, 2)
}

// swingTour plays the drum loop with 16th hats, 2 bars at each of swing
// 0%, 33%, 67% and 100%, dry, on the given swing grid.
func swingTour(grid engine.SwingGrid) func() [][2]float32 {
	return func() [][2]float32 {
		p := solo("drums")
		p.SwingGrid = grid
		pat := engine.DefaultPattern()
		for i := range pat.Hat {
			pat.Hat[i] = true
		}
		e := newEngine(p, pat)
		var out [][2]float32
		for _, sw := range []float64{0, 1.0 / 3, 2.0 / 3, 1} {
			e.UpdateParams(func(q *engine.Params) { q.Swing = sw })
			out = append(out, e.Render(2*framesPerBar(p.Tempo))...)
		}
		return fadeOut(out)
	}
}

// metronomeSolo is the monitor-only click: one count-in bar plus 2 bars.
func metronomeSolo() [][2]float32 {
	e := engine.New()
	e.UpdateParams(func(p *engine.Params) { p.Tempo = 100; p.Metronome.Level = 0.8 })
	return fadeOut(e.RenderMetronomeBars(2))
}

func bassWave(w engine.Waveform) func() [][2]float32 {
	return func() [][2]float32 {
		p := solo("bass")
		p.Bass.Waveform = w
		return renderBars(p, engine.DefaultPattern(), 2)
	}
}

func bassSweep() [][2]float32 {
	p := solo("bass")
	p.Bass.Waveform = engine.Saw
	e := newEngine(p, engine.DefaultPattern())
	const bars, chunksPerBar = 4, 16
	total := bars * framesPerBar(p.Tempo)
	n := bars * chunksPerBar
	var out [][2]float32
	for i := 0; i < n; i++ {
		cutoff := 80 * math.Pow(5000.0/80, float64(i)/float64(n-1))
		e.UpdateParams(func(q *engine.Params) { q.Bass.Cutoff = cutoff })
		out = append(out, e.Render(total*(i+1)/n-total*i/n)...)
	}
	return fadeOut(out)
}

func chordsMode(m engine.ChordMode) func() [][2]float32 {
	return func() [][2]float32 {
		p := solo("chords")
		p.Chords = engine.ChordDefaults(m)
		return renderBars(p, engine.DefaultPattern(), 4)
	}
}

// voicingTour plays one bar of each chord symbol, held, chords solo and dry.
func voicingTour() [][2]float32 {
	syms := []string{"Cmaj9", "Cm9", "C9", "Cdim7", "Caug", "Csus4", "C7sus4", "F7#5", "Cm7b5", "Cmaj7/G", "D/F#", "C13"}
	pat := engine.Pattern{}
	pat.ChordSteps[0] = engine.ChordStep{On: true, Length: engine.StepsPerBar}
	p := solo("chords")
	p.Swing = 0
	e := newEngine(p, pat)
	var out [][2]float32
	for _, s := range syms {
		e.UpdatePattern(func(q *engine.Pattern) {
			for i := range q.Progression {
				q.Progression[i] = theory.MustParseChord(s)
			}
		})
		out = append(out, e.Render(framesPerBar(p.Tempo))...)
	}
	return fadeOut(out)
}

// compPattern is a lo-fi comp: a long hit on the one, an off-beat stab, a
// strummed push into the next bar.
func compPattern() engine.Pattern {
	pat := engine.DefaultPattern()
	pat.ChordSteps = [engine.StepsPerBar]engine.ChordStep{}
	pat.ChordSteps[0] = engine.ChordStep{On: true, Length: 5, Strum: 12}
	pat.ChordSteps[6] = engine.ChordStep{On: true, Length: 2}
	pat.ChordSteps[10] = engine.ChordStep{On: true, Length: 3, Strum: 8}
	pat.ChordSteps[15] = engine.ChordStep{On: true, Length: 1, Push: true}
	return pat
}

func compSolo() [][2]float32 {
	return renderBars(solo("chords"), compPattern(), 4)
}

// chains maps targets to the effect chains of a render.
type chains map[engine.ChainTarget]engine.ChainSpec

// mix renders the default song for bars bars with the given chains installed
// on an otherwise dry engine.
func mix(bars int, c chains) func() [][2]float32 {
	return func() [][2]float32 {
		e := newEngine(engine.DefaultParams(), engine.DefaultPattern())
		for t, spec := range c {
			must(e.SetChain(t, spec))
		}
		return fadeOut(e.Render(bars * framesPerBar(e.Params().Tempo)))
	}
}

// lofiMaster is the "Lo-fi classic" master chain: the original lo-fi sound.
func lofiMaster() chains { return chains{engine.Master: engine.LofiClassicChain()} }

func fx(typ string, params map[string]float64) engine.EffectSpec {
	return engine.EffectSpec{Type: typ, Params: params}
}

// textureSolo renders seconds of silence (empty pattern) through one texture
// on the master chain.
func textureSolo(seconds int, spec ...engine.EffectSpec) func() [][2]float32 {
	return func() [][2]float32 {
		e := newEngine(engine.DefaultParams(), engine.Pattern{})
		must(e.SetChain(engine.Master, spec))
		return fadeOut(e.Render(seconds * engine.SampleRate))
	}
}

func jobs() []job {
	heavy := engine.ChainSpec{
		fx("tape", map[string]float64{"wow": 0.9, "flutter": 0.5, "saturation": 0.5, "tone": 0.6, "hiss": 0.3}),
		fx("crush", map[string]float64{"bits": 8, "downsample": 8}),
		fx("tone", map[string]float64{"cutoff": 1500}),
		fx("saturation", map[string]float64{"drive": 0.6}),
		fx("vinyl", map[string]float64{"crackle": 0.8, "dust": 0.5, "hiss": 0.8}),
	}
	rainWind := append(engine.LofiClassicChain(),
		fx("rain", map[string]float64{"density": 0.5, "intensity": 0.5, "brightness": 0.5, "mix": 0.5}),
		fx("wind", map[string]float64{"strength": 0.5, "gustiness": 0.6, "pitch": 500, "mix": 0.5}))
	streamBg := append(engine.LofiClassicChain(),
		fx("stream", map[string]float64{"mix": 0.3}))
	return []job{
		{"01-kick.wav", oneShot("kick")},
		{"02-snare.wav", oneShot("snare")},
		{"03-hat.wav", oneShot("hat")},
		{"04-drums-loop-dry.wav", drumLoop},
		{"05-bass-sine.wav", bassWave(engine.Sine)},
		{"06-bass-saw.wav", bassWave(engine.Saw)},
		{"07-bass-square.wav", bassWave(engine.Square)},
		{"08-bass-triangle.wav", bassWave(engine.Triangle)},
		{"09-bass-saw-filter-sweep.wav", bassSweep},
		{"10-chords-pad.wav", chordsMode(engine.ChordPad)},
		{"11-chords-keys.wav", chordsMode(engine.ChordKeys)},
		{"12-mix-dry.wav", mix(4, nil)},
		{"13-mix-lofi.wav", mix(4, lofiMaster())},
		{"14-mix-lofi-heavy.wav", mix(4, chains{engine.Master: heavy})},
		{"15-chords-voicing-tour.wav", voicingTour},
		{"16-chords-comp-pattern.wav", compSolo},
		{"17-mix-new-default.wav", mix(4, lofiMaster())},
		{"18-swing16-tour.wav", swingTour(engine.Swing16)},
		{"19-swing8-tour.wav", swingTour(engine.Swing8)},
		{"20-metronome.wav", metronomeSolo},
		{"21-fx-tape-drums.wav", mix(4, chains{engine.Drums: {
			fx("tape", map[string]float64{"wow": 0.7, "flutter": 0.5, "saturation": 0.6, "tone": 0.5, "hiss": 0.2}),
		}})},
		{"22-fx-telephone-chords.wav", mix(4, chains{engine.Chords: {fx("telephone", nil)}})},
		{"23-fx-rain.wav", textureSolo(8, fx("rain", map[string]float64{"mix": 1}))},
		{"24-fx-wind.wav", textureSolo(8, fx("wind", map[string]float64{"mix": 1}))},
		{"25-fx-vinyl.wav", textureSolo(8, fx("vinyl", map[string]float64{"crackle": 0.5, "dust": 0.4, "hiss": 0.5, "rumble": 0.3, "mix": 1}))},
		{"26-mix-rain-wind.wav", mix(4, chains{engine.Master: rainWind})},
		{"27-fx-stream.wav", textureSolo(8, fx("stream", map[string]float64{"mix": 1}))},
		{"28-mix-stream.wav", mix(4, chains{engine.Master: streamBg})},
	}
}
