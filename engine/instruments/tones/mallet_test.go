package tones

import (
	"math"
	"slices"
	"testing"

	"github.com/ruskilli/filogen/engine/dsp"
)

// malletTones are tested here (not in wantTones: they are inharmonic, so the
// harmonic-pitch tests of the other tones do not apply).
var malletTones = []string{"glockenspiel", "kalimba", "marimba", "vibes", "xylophone"}

// malletShift is the default octave shift of the sounding pitch.
func malletShift(typ string) float64 {
	if typ == "glockenspiel" {
		return 24
	}
	return 0
}

func TestMalletRegistryAndParams(t *testing.T) {
	want := map[string][]string{
		"marimba":      {"hardness", "decay", "resonator", "release"},
		"xylophone":    {"hardness", "decay", "release"},
		"vibes":        {"hardness", "decay", "motor", "depth", "pedal", "release"},
		"glockenspiel": {"hardness", "decay", "octave", "release"},
		"kalimba":      {"buzz", "hardness", "decay", "release"},
	}
	for _, typ := range malletTones {
		g, err := NewToneGen(typ)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, sp := range g.Params() {
			names = append(names, sp.Name)
			if sp.Default < sp.Min || sp.Default > sp.Max {
				t.Errorf("%s.%s default outside range", typ, sp.Name)
			}
			g.Set(sp.Name, sp.Max+1e9)
			if g.Get(sp.Name) != sp.Max {
				t.Errorf("%s.%s not clamped", typ, sp.Name)
			}
		}
		slices.Sort(names)
		w := slices.Clone(want[typ])
		slices.Sort(w)
		if !slices.Equal(names, w) {
			t.Errorf("%s params = %v, want %v", typ, names, w)
		}
		if _, ok := g.(ToneLayerDefaulter); !ok {
			t.Errorf("%s lacks layer defaults", typ)
		}
		if _, ok := g.(ToneBus); ok != (typ == "vibes") {
			t.Errorf("%s ToneBus = %v", typ, ok)
		}
	}
}

func TestMalletPitch(t *testing.T) {
	for _, typ := range malletTones {
		for _, midi := range []float64{48, 60, 72} {
			x := renderTone(typ, midi, 0.9, 0.5, 0.1, nil)
			win := x[secs(0.03):secs(0.4)]
			f0 := dsp.MidiToFreq(midi + malletShift(typ))
			if c := estimatePitch(win, f0, 1); math.Abs(c) > 10 {
				t.Errorf("%s midi %v: fundamental %v cents off", typ, midi, c)
			}
		}
	}
	// glockenspiel octave param: 0 sounds the written pitch.
	x := renderTone("glockenspiel", 72, 0.9, 0.5, 0.1, map[string]float64{"octave": 0})
	if c := estimatePitch(x[secs(0.03):secs(0.4)], dsp.MidiToFreq(72), 1); math.Abs(c) > 10 {
		t.Errorf("glockenspiel octave 0: %v cents off", c)
	}
}

func TestMalletBoundedFiniteAndLevel(t *testing.T) {
	for _, typ := range malletTones {
		for _, midi := range []float64{24, 48, 60, 84, 108} {
			for _, extra := range []map[string]float64{nil, {"hardness": 1, "resonator": 1, "buzz": 1, "decay": 100, "depth": 1}} {
				x := renderTone(typ, midi, 1, 1, 1, extra)
				var peak float64
				for _, s := range x {
					if s != s || math.IsInf(float64(s), 0) {
						t.Fatalf("%s %v: non-finite", typ, midi)
					}
					peak = math.Max(peak, math.Abs(float64(s)))
				}
				if peak > 0.8 {
					t.Errorf("%s midi %v: peak %v too high", typ, midi, peak)
				}
				if extra == nil && midi >= 48 && midi <= 84 && peak < 0.05 {
					t.Errorf("%s midi %v: peak %v too low", typ, midi, peak)
				}
			}
		}
	}
}

func TestMalletDecaysAfterNoteOff(t *testing.T) {
	for _, typ := range malletTones {
		g, _ := NewToneGen(typ)
		if typ == "vibes" {
			g.Set("pedal", 0)
		}
		for _, midi := range []float64{36, 60, 96} {
			v := g.NewVoice()
			v.Reset()
			v.NoteOn(midi, 1)
			if !v.Active() {
				t.Fatalf("%s: inactive after NoteOn", typ)
			}
			buf := make([][2]float32, 256)
			for i := 0; i < secs(0.3)/256; i++ {
				v.Process(buf)
			}
			v.NoteOff()
			done := false
			for i := 0; i < secs(5)/256 && !done; i++ {
				clear(buf)
				v.Process(buf)
				done = !v.Active()
			}
			if !done {
				t.Errorf("%s midi %v: still active 5 s after NoteOff", typ, midi)
			}
		}
	}
}

func TestVibesPedalKeepsNotesRinging(t *testing.T) {
	tail := func(pedal float64) float64 {
		x := renderTone("vibes", 60, 0.9, 0.5, 2, map[string]float64{"pedal": pedal})
		return rmsOf(x[secs(0.9):secs(1.4)])
	}
	up, down := tail(0), tail(1)
	if up > 1e-3 {
		t.Errorf("pedal 0: still ringing after NoteOff (rms %g)", up)
	}
	if down < 0.01 {
		t.Errorf("pedal 1: note died after NoteOff (rms %g)", down)
	}
	if mid := tail(0.5); mid <= up {
		t.Errorf("pedal 0.5 (%g) does not ring longer than pedal 0 (%g)", mid, up)
	}
}

func TestVibesMotorModulatesAmplitude(t *testing.T) {
	g, _ := NewToneGen("vibes")
	bus := g.(ToneBus)
	g.Set("motor", 5)
	g.Set("depth", 1)
	buf := make([][2]float32, secs(1))
	for i := range buf {
		buf[i] = [2]float32{0.5, 0.5}
	}
	bus.ProcessBus(buf)
	lo, hi := float32(9), float32(-9)
	for _, f := range buf {
		lo, hi = min(lo, f[0]), max(hi, f[0])
	}
	if hi-lo < 0.4 {
		t.Fatalf("motor swing %v too small", hi-lo)
	}
	g.Set("motor", 0)
	for i := range buf {
		buf[i] = [2]float32{0.5, 0.5}
	}
	bus.ProcessBus(buf)
	if buf[100][0] != 0.5 {
		t.Fatal("motor 0 should be transparent")
	}
}

// centroidOf is the spectral centroid in Hz of the first 4096 samples.
func centroidOf(x []float32) float64 {
	f := dsp.NewFFT(4096)
	db := make([]float64, f.Bins())
	f.Spectrum(x, db)
	var num, den float64
	for k, d := range db {
		p := math.Pow(10, d/10)
		num += f.BinHz(k, dsp.SampleRate) * p
		den += p
	}
	return num / den
}

func TestMalletVelocityShapesBrightnessAndLevel(t *testing.T) {
	for _, typ := range malletTones {
		soft := renderTone(typ, 60, 0.2, 0.5, 0.1, nil)[:secs(0.3)]
		hard := renderTone(typ, 60, 1, 0.5, 0.1, nil)[:secs(0.3)]
		cs, ch := centroidOf(soft), centroidOf(hard)
		if ch < cs*1.05 {
			t.Errorf("%s: centroid soft %.0f Hz, hard %.0f Hz, want a clear rise", typ, cs, ch)
		}
		if rmsOf(hard) < 1.2*rmsOf(soft) {
			t.Errorf("%s: velocity barely changes level", typ)
		}
	}
	// the hardness param brightens too
	a := renderTone("marimba", 60, 0.7, 0.5, 0.1, map[string]float64{"hardness": 0})[:secs(0.3)]
	b := renderTone("marimba", 60, 0.7, 0.5, 0.1, map[string]float64{"hardness": 1})[:secs(0.3)]
	if centroidOf(b) < centroidOf(a)*1.1 {
		t.Error("marimba hardness does not brighten")
	}
}

func TestMalletHighNotesDropAliasingModes(t *testing.T) {
	g, _ := NewToneGen("glockenspiel")
	v := g.NewVoice().(*malletVoice)
	v.NoteOn(100, 1) // sounds at midi 124, about 13 kHz
	for k := 0; k < v.n; k++ {
		if v.cs[k] == 1 && v.sn[k] == 0 {
			continue // muted
		}
		f := math.Atan2(v.sn[k], v.cs[k]) * dsp.SampleRate / (2 * math.Pi)
		if f > malletMaxHz {
			t.Errorf("mode %d at %v Hz is above the limit", k, f)
		}
	}
	if v.re[1] != 0 || v.re[3] != 0 {
		t.Error("upper modes of a very high note are not muted")
	}
}

func TestKalimbaBuzzAddsNoise(t *testing.T) {
	a := renderTone("kalimba", 60, 0.8, 0.5, 0.1, map[string]float64{"buzz": 0})[secs(0.1):secs(0.4)]
	b := renderTone("kalimba", 60, 0.8, 0.5, 0.1, map[string]float64{"buzz": 1})[secs(0.1):secs(0.4)]
	if brightnessOf(b) < brightnessOf(a)*1.1 {
		t.Error("buzz does not add high-frequency content")
	}
}

func TestMalletVoicesDoNotAllocate(t *testing.T) {
	for _, typ := range malletTones {
		g, _ := NewToneGen(typ)
		v := g.NewVoice()
		buf := make([][2]float32, 64)
		n := testing.AllocsPerRun(20, func() {
			v.Reset()
			v.NoteOn(60, 0.8)
			v.Process(buf)
			v.SetPitch(61)
			v.Process(buf[:1])
			v.NoteOff()
			v.Process(buf)
		})
		if n != 0 {
			t.Errorf("%s allocates %v per note", typ, n)
		}
	}
}

func TestMalletVoicesAreDeterministic(t *testing.T) {
	for _, typ := range malletTones {
		a := renderTone(typ, 64, 0.9, 0.3, 0.2, map[string]float64{"buzz": 0.5})
		b := renderTone(typ, 64, 0.9, 0.3, 0.2, map[string]float64{"buzz": 0.5})
		if !slices.Equal(a, b) {
			t.Errorf("%s renders differ between runs", typ)
		}
	}
}

func TestMalletSetPitchRetunes(t *testing.T) {
	g, _ := NewToneGen("marimba")
	v := g.NewVoice()
	v.NoteOn(60, 1)
	buf := make([][2]float32, 256)
	v.SetPitch(67)
	var x []float32
	for i := 0; i < secs(0.5)/256; i++ {
		clear(buf)
		v.Process(buf)
		for _, f := range buf {
			x = append(x, f[0])
		}
	}
	if c := estimatePitch(x[secs(0.05):], dsp.MidiToFreq(67), 1); math.Abs(c) > 10 {
		t.Errorf("after SetPitch pitch is %v cents off", c)
	}
}
