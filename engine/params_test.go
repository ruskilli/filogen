package engine

import (
	"math"
	"testing"
)

func TestSetParamsClampsEachFieldToItsRange(t *testing.T) {
	fields := []struct {
		name   string
		set    func(*Params, float64)
		get    func(Params) float64
		lo, hi float64
	}{
		{"Tempo", func(p *Params, v float64) { p.Tempo = v }, func(p Params) float64 { return p.Tempo }, 40, 200},
		{"Swing", func(p *Params, v float64) { p.Swing = v }, func(p Params) float64 { return p.Swing }, 0, SwingMax},
		{"Master", func(p *Params, v float64) { p.Master = v }, func(p Params) float64 { return p.Master }, 0, 1},
		{"Kick", func(p *Params, v float64) { p.Drums.KickLevel = v }, func(p Params) float64 { return p.Drums.KickLevel }, 0, 1},
		{"Bass.Cutoff", func(p *Params, v float64) { p.Bass.Cutoff = v }, func(p Params) float64 { return p.Bass.Cutoff }, 30, 12000},
		{"Bass.Resonance", func(p *Params, v float64) { p.Bass.Resonance = v }, func(p Params) float64 { return p.Bass.Resonance }, 0, 1},
		{"Bass.Decay", func(p *Params, v float64) { p.Bass.Decay = v }, func(p Params) float64 { return p.Bass.Decay }, 0.02, 3},
		{"Bass.Glide", func(p *Params, v float64) { p.Bass.Glide = v }, func(p Params) float64 { return p.Bass.Glide }, 0.0005, 0.5},
		{"Chords.Cutoff", func(p *Params, v float64) { p.Chords.Cutoff = v }, func(p Params) float64 { return p.Chords.Cutoff }, 100, 12000},
		{"Chords.Attack", func(p *Params, v float64) { p.Chords.Attack = v }, func(p Params) float64 { return p.Chords.Attack }, 0.001, 3},
		{"Chords.Release", func(p *Params, v float64) { p.Chords.Release = v }, func(p Params) float64 { return p.Chords.Release }, 0.01, 4},
		{"FX.Tone", func(p *Params, v float64) { p.FX.Tone = v }, func(p Params) float64 { return p.FX.Tone }, 0, 1},
		{"FX.Saturation", func(p *Params, v float64) { p.FX.Saturation = v }, func(p Params) float64 { return p.FX.Saturation }, 0, 1},
	}
	e := New()
	for _, f := range fields {
		for _, v := range []float64{-1e9, math.Inf(-1), math.NaN()} {
			p := e.Params()
			f.set(&p, v)
			e.SetParams(p)
			if got := f.get(e.Params()); got != f.lo {
				t.Fatalf("%s set to %v: got %v, want lo %v", f.name, v, got, f.lo)
			}
		}
		for _, v := range []float64{1e9, math.Inf(1)} {
			p := e.Params()
			f.set(&p, v)
			e.UpdateParams(func(dst *Params) { *dst = p })
			if got := f.get(e.Params()); got != f.hi {
				t.Fatalf("%s set to %v: got %v, want hi %v", f.name, v, got, f.hi)
			}
		}
	}
}

// extremeParams returns a parameter set with every continuous control at
// one end of its range (or NaN), plus invalid enum values.
func extremeParams(v float64) Params {
	p := DefaultParams()
	p.Tempo, p.Swing, p.Master = v, v, v
	p.Drums = DrumParams{v, v, v}
	p.Bass = BassParams{Waveform: Waveform(99), Cutoff: v, Resonance: v, EnvAmount: v,
		Decay: v, Level: v, Glide: v}
	p.Chords = ChordParams{Mode: ChordMode(99), Cutoff: v, Attack: v, Release: v, Level: v}
	p.FX = FXParams{WowFlutter: v, Tone: v, Crush: v, Vinyl: v, Saturation: v}
	return p
}

func TestExtremeParamsNeverProduceNaNOrClipping(t *testing.T) {
	for _, v := range []float64{-1e9, 1e9, math.Inf(1), math.Inf(-1), math.NaN(), 0} {
		e := New()
		e.SetParams(extremeParams(v))
		e.Play()
		out := e.Render(2 * SampleRate)
		peak, _, finite := stats(out)
		if !finite {
			t.Fatalf("value %v: output contains NaN/Inf", v)
		}
		if peak > 1 {
			t.Fatalf("value %v: peak %v exceeds 1", v, peak)
		}
	}
}

func TestSetPatternClampsAndPlaysSafely(t *testing.T) {
	p := DefaultPattern()
	p.Transpose = 100
	p.Bass[0].Semitone = 1000
	p.Bass[6].Semitone = -1000
	p.Progression[1].Count = 99
	p.Progression[2].Root = -7
	e := New()
	e.SetPattern(p)
	got := e.Pattern()
	if got.Transpose != 12 || got.Bass[0].Semitone != 24 || got.Bass[6].Semitone != -12 {
		t.Fatalf("transpose/bass not clamped: %d %d %d", got.Transpose, got.Bass[0].Semitone, got.Bass[6].Semitone)
	}
	if got.Progression[1].Count != 5 || got.Progression[2].Root != 5 {
		t.Fatalf("progression not clamped: count %d root %d", got.Progression[1].Count, got.Progression[2].Root)
	}
	e.Play()
	peak, _, finite := stats(e.Render(2 * SampleRate))
	if !finite || peak > 1 {
		t.Fatalf("clamped pattern output: finite=%v peak=%v", finite, peak)
	}
}
