package engine

import (
	"math"
	"slices"
	"testing"

	"github.com/ruskilli/filogen/theory"
)

var pluckTypes = []string{"guitar", "ukulele"}

func TestPluckPitchIsAccurateAcrossTheRange(t *testing.T) {
	for _, typ := range pluckTypes {
		for _, midi := range []float64{40, 45, 52, 57, 64, 69, 76, 81, 88} {
			x := renderTone(typ, midi, 0.9, 0.9, 0.1, nil)
			c := estimatePitch(x[secs(0.1):secs(0.5)], midiToFreq(midi), 3)
			if math.Abs(c) > 10 {
				t.Errorf("%s midi %v: %v cents off", typ, midi, c)
			}
		}
	}
}

func TestPluckBoundedFiniteAndReleases(t *testing.T) {
	for _, typ := range pluckTypes {
		g, _ := NewToneGen(typ)
		for _, sp := range g.Params() {
			for _, val := range []float64{sp.Min, sp.Max} {
				g.Set(sp.Name, val)
				v := g.NewVoice()
				for _, midi := range []float64{28, 60, 100} {
					v.Reset()
					v.NoteOn(midi, 1)
					buf := make([][2]float32, 256)
					for i := 0; i < secs(0.5)/256; i++ {
						clear(buf)
						v.Process(buf)
						for _, f := range buf {
							if f[0] != f[0] || math.Abs(float64(f[0])) > 1.5 {
								t.Fatalf("%s %s=%v midi %v: output %v", typ, sp.Name, val, midi, f[0])
							}
						}
					}
					v.NoteOff()
					done := false
					for i := 0; i < secs(4)/256; i++ {
						clear(buf)
						v.Process(buf)
						if !v.Active() {
							done = true
							break
						}
					}
					if !done {
						t.Fatalf("%s %s=%v midi %v: active 4 s after NoteOff", typ, sp.Name, val, midi)
					}
				}
			}
			g.Set(sp.Name, sp.Default)
		}
	}
}

func TestPluckVelocityBrightensAndParamsShapeTone(t *testing.T) {
	for _, typ := range pluckTypes {
		soft := renderTone(typ, 60, 0.2, 0.6, 0.1, nil)[:secs(0.4)]
		hard := renderTone(typ, 60, 1, 0.6, 0.1, nil)[:secs(0.4)]
		if r := brightnessOf(hard) / brightnessOf(soft); r < 1.1 {
			t.Errorf("%s: hard/soft brightness ratio %.2f", typ, r)
		}
		dark := renderTone(typ, 60, 0.8, 0.6, 0.1, map[string]float64{"brightness": 0.1})[:secs(0.4)]
		light := renderTone(typ, 60, 0.8, 0.6, 0.1, map[string]float64{"brightness": 0.9})[:secs(0.4)]
		if brightnessOf(light) < 1.3*brightnessOf(dark) {
			t.Errorf("%s: brightness param does not brighten", typ)
		}
		nylon := renderTone(typ, 60, 0.8, 1, 0.1, map[string]float64{"steel": 0, "decay": 2})
		steel := renderTone(typ, 60, 0.8, 1, 0.1, map[string]float64{"steel": 1, "decay": 2})
		if brightnessOf(steel[:secs(0.5)]) < 1.2*brightnessOf(nylon[:secs(0.5)]) {
			t.Errorf("%s: steel is not brighter than nylon", typ)
		}
		open := renderTone(typ, 60, 0.8, 1, 0.1, map[string]float64{"damping": 0})
		muted := renderTone(typ, 60, 0.8, 1, 0.1, map[string]float64{"damping": 1})
		if rmsOf(muted[secs(0.5):secs(0.9)]) > 0.5*rmsOf(open[secs(0.5):secs(0.9)]) {
			t.Errorf("%s: damping does not shorten the note", typ)
		}
		pk0 := renderTone(typ, 60, 1, 0.3, 0.1, map[string]float64{"pick": 0})[:secs(0.01)]
		pk1 := renderTone(typ, 60, 1, 0.3, 0.1, map[string]float64{"pick": 1})[:secs(0.01)]
		if slices.Equal(pk0, pk1) {
			t.Errorf("%s: pick has no effect", typ)
		}
	}
}

func TestPluckBodyBusColoursTheSum(t *testing.T) {
	for _, typ := range pluckTypes {
		g, _ := NewToneGen(typ)
		bus, ok := g.(ToneBus)
		if !ok {
			t.Fatalf("%s is not a ToneBus", typ)
		}
		run := func(body float64) []float32 {
			g.Set("body", body)
			buf := make([][2]float32, 4096)
			buf[0] = [2]float32{1, 1} // impulse
			bus.ProcessBus(buf)
			out := make([]float32, len(buf))
			for i, f := range buf {
				out[i] = f[0]
			}
			return out
		}
		dry := run(0)
		wet := run(1)
		if dry[100] != 0 || wet[100] == 0 {
			t.Errorf("%s: body 0 should be transparent and body 1 ring (%v, %v)", typ, dry[100], wet[100])
		}
		for _, v := range wet {
			if v != v || math.Abs(float64(v)) > 4 {
				t.Fatalf("%s: unstable body filter", typ)
			}
		}
	}
}

func TestPluckVoicingAndLayerDefaults(t *testing.T) {
	want := map[string]struct {
		strings int
		first   int
	}{"guitar": {6, 40}, "ukulele": {4, 67}}
	for _, typ := range pluckTypes {
		g, _ := NewToneGen(typ)
		st := g.Voicing()
		if st.MaxVoices != want[typ].strings {
			t.Errorf("%s MaxVoices %d", typ, st.MaxVoices)
		}
		v := st.Voicer.Voice(theory.MustParseChord("Em"), nil, st.MaxVoices)
		if v.Count == 0 || v.Count > st.MaxVoices {
			t.Errorf("%s Em voiced with %d notes", typ, v.Count)
		}
		if d := layerDefaultsOf(g); d.Cutoff < 3000 || d.Level <= 0 || d.Level > 1 {
			t.Errorf("%s layer defaults %+v", typ, d)
		}
	}
	g, _ := NewToneGen("guitar")
	v := g.Voicing().Voicer.Voice(theory.MustParseChord("Em"), nil, 6)
	if v.Notes[0] != 40 {
		t.Errorf("guitar Em bass %d, want E2 (40)", v.Notes[0])
	}
}

// TestPluckStrumPlaysStringByString checks that a layer strums a guitar chord
// string by string and that a single note works as well.
func TestPluckStrumPlaysStringByString(t *testing.T) {
	for _, typ := range pluckTypes {
		g, _ := NewToneGen(typ)
		l := newChordLayer(g)
		v := l.voicing(theory.MustParseChord("G"), nil)
		l.strumDir = 0
		l.trigger(&v, 0, 25, 0.9)
		delays := map[int]bool{}
		for i := range l.slots {
			if l.slots[i].active {
				delays[l.slots[i].delay] = true
			}
		}
		if len(delays) != v.Count {
			t.Errorf("%s: %d distinct strum delays for %d notes", typ, len(delays), v.Count)
		}
		var peak float64
		for i := 0; i < secs(1); i++ {
			a, _ := l.next()
			peak = math.Max(peak, math.Abs(a))
		}
		if peak < 0.02 || peak > 1 {
			t.Errorf("%s: strummed chord peak %v", typ, peak)
		}

		// A single note (lead/arp line) sounds on one voice.
		l2 := newChordLayer(g)
		one := theory.Voicing{Count: 1}
		one.Notes[0] = 64
		l2.trigger(&one, 0, 0, 1)
		n := 0
		for i := range l2.slots {
			if l2.slots[i].active {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: single note used %d voices", typ, n)
		}
	}
}
