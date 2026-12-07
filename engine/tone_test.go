package engine

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/ruskilli/filogen/theory"
)

// malletTones are the mallet tone types (tested in package tones).
var malletTones = []string{"glockenspiel", "kalimba", "marimba", "vibes", "xylophone"}

var wantTones = []string{"epiano", "guitar", "harpsichord", "keys", "organ", "pad", "piano", "ukulele"}

func TestToneRegistry(t *testing.T) {
	got := ToneTypes()
	want := slices.Concat(wantTones, malletTones)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("ToneTypes = %v, want %v", got, want)
	}
	if _, err := NewToneGen("nope"); err == nil {
		t.Fatal("unknown tone type did not fail")
	}
	mustPanic := func(name string, f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s did not panic", name)
			}
		}()
		f()
	}
	ctor := func(float64) ToneGen { g, _ := NewToneGen("pad"); return g }
	mustPanic("duplicate", func() { RegisterTone("pad", ctor) })
	mustPanic("empty", func() { RegisterTone("", ctor) })
	// package tones keeps its own list of the engine's built-in type names
	for _, typ := range []string{TypeKick, TypeSnare, TypeHat, TypeBass, TypeChords} {
		mustPanic("built-in "+typ, func() { RegisterTone(typ, ctor) })
	}
	mustPanic("nil ctor", func() { RegisterTone("x", nil) })
	for _, typ := range wantTones {
		g, _ := NewToneGen(typ)
		for _, sp := range g.Params() {
			if slices.Contains([]string{"cutoff", "level", "strumdir", "voices"}, sp.Name) {
				t.Errorf("%s uses reserved param %s", typ, sp.Name)
			}
			g.Set(sp.Name, sp.Default+1e9)
			if g.Get(sp.Name) != sp.Max {
				t.Errorf("%s.%s not clamped", typ, sp.Name)
			}
		}
		if InstrumentParamSpecs(typ) == nil || !slices.Contains(InstrumentTypes(), typ) {
			t.Errorf("%s missing from specs/types", typ)
		}
	}
	names := map[string]bool{}
	for _, sp := range InstrumentParamSpecs("epiano") {
		names[sp.Name] = true
	}
	for _, n := range []string{"cutoff", "level", "strumdir", "voices", "wurli", "decay"} {
		if !names[n] {
			t.Errorf("epiano specs lack %q", n)
		}
	}
}

// renderTone plays one note on a fresh voice and returns the left channel.
func renderTone(typ string, midi, vel float64, hold, tail float64, params map[string]float64) []float32 {
	g, _ := NewToneGen(typ)
	for k, v := range params {
		g.Set(k, v)
	}
	v := g.NewVoice()
	v.Reset()
	v.NoteOn(midi, vel)
	n := secs(hold + tail)
	out := make([]float32, 0, n)
	buf := make([][2]float32, 256)
	for len(out) < n {
		clear(buf)
		if len(out) >= secs(hold) && len(out) < secs(hold)+256 {
			v.NoteOff()
		}
		v.Process(buf)
		for _, f := range buf {
			out = append(out, f[0])
		}
	}
	return out
}

func rmsOf(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(max(1, len(x))))
}

func TestToneVoicesSoundBoundedAndRelease(t *testing.T) {
	for _, typ := range wantTones {
		t.Run(typ, func(t *testing.T) {
			g, _ := NewToneGen(typ)
			for _, midi := range []float64{28, 48, 60, 84, 108} {
				v := g.NewVoice()
				v.Reset()
				v.NoteOn(midi, 1)
				if !v.Active() {
					t.Fatalf("midi %v: not active after NoteOn", midi)
				}
				buf := make([][2]float32, 256)
				var peak float64
				for i := 0; i < secs(1)/256; i++ {
					clear(buf)
					v.Process(buf)
					for _, f := range buf {
						for _, x := range f {
							if x != x || math.IsInf(float64(x), 0) {
								t.Fatalf("midi %v: non-finite output", midi)
							}
							peak = math.Max(peak, math.Abs(float64(x)))
						}
					}
				}
				if peak < 0.02 || peak > 1 {
					t.Fatalf("midi %v: peak %v out of (0.02, 1]", midi, peak)
				}
				v.NoteOff()
				done := false
				for i := 0; i < secs(10)/256; i++ {
					clear(buf)
					v.Process(buf)
					if !v.Active() {
						done = true
						break
					}
				}
				if !done {
					t.Fatalf("midi %v: still active 10 s after NoteOff", midi)
				}
			}
		})
	}
}

func TestToneVoicesDoNotAllocate(t *testing.T) {
	for _, typ := range wantTones {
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

func TestToneVoicesAreDeterministic(t *testing.T) {
	for _, typ := range wantTones {
		a := renderTone(typ, 60, 0.9, 0.3, 0.2, nil)
		b := renderTone(typ, 60, 0.9, 0.3, 0.2, nil)
		if !slices.Equal(a, b) {
			t.Errorf("%s renders differ between runs", typ)
		}
	}
}

// goertzel returns the windowed power of x at f Hz.
func goertzel(x []float32, f float64) float64 {
	var re, im float64
	w := 2 * math.Pi * f / SampleRate
	for i, v := range x {
		h := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(len(x)-1))
		s, c := math.Sincos(w * float64(i))
		re += float64(v) * h * c
		im += float64(v) * h * s
	}
	return re*re + im*im
}

// estimatePitch finds, within +-60 cents of f0, the frequency whose first
// harmonics carry the most power, and returns its offset from f0 in cents.
func estimatePitch(x []float32, f0 float64, harmonics int) float64 {
	best, bestC := -1.0, 0.0
	for c := -60.0; c <= 60; c++ {
		f := f0 * math.Exp2(c/1200)
		var p float64
		for k := 1; k <= harmonics; k++ {
			p += goertzel(x, f*float64(k))
		}
		if p > best {
			best, bestC = p, c
		}
	}
	return bestC
}

func TestToneVoicesFollowMidiPitch(t *testing.T) {
	harm := map[string]int{"piano": 2, "pad": 2}
	tol := map[string]float64{"pad": 15}
	for _, typ := range wantTones {
		for _, midi := range []float64{48, 60, 72} {
			x := renderTone(typ, midi, 0.9, 0.9, 0.1, nil)
			win := x[secs(0.2):secs(0.7)]
			h := harm[typ]
			if h == 0 {
				h = 3
			}
			c := estimatePitch(win, midiToFreq(midi), h)
			lim := 10.0
			if v, ok := tol[typ]; ok {
				lim = v
			}
			if math.Abs(c) > lim {
				t.Errorf("%s midi %v: pitch off by %v cents", typ, midi, c)
			}
		}
	}
}

func TestToneSetPitchBendsTheNote(t *testing.T) {
	for _, typ := range []string{"pad", "keys", "epiano", "organ", "harpsichord", "piano"} {
		g, _ := NewToneGen(typ)
		v := g.NewVoice()
		v.NoteOn(60, 1)
		buf := make([][2]float32, 256)
		for i := 0; i < secs(0.3)/256; i++ {
			clear(buf)
			v.Process(buf)
		}
		v.SetPitch(67)
		var x []float32
		for i := 0; i < secs(0.8)/256; i++ {
			clear(buf)
			v.Process(buf)
			for _, f := range buf {
				x = append(x, f[0])
			}
		}
		win := x[secs(0.2):]
		up := estimatePitch(win, midiToFreq(67), 2)
		if math.Abs(up) > 25 {
			t.Errorf("%s: after SetPitch(67) pitch is %v cents off", typ, up)
		}
	}
}

func brightnessOf(x []float32) float64 {
	var d, s float64
	for i := 1; i < len(x); i++ {
		dd := float64(x[i] - x[i-1])
		d += dd * dd
		s += float64(x[i]) * float64(x[i])
	}
	return math.Sqrt(d / math.Max(s, 1e-12))
}

func TestToneVelocityShapesLevelOrBrightness(t *testing.T) {
	for _, typ := range []string{"epiano", "harpsichord", "piano"} {
		soft := renderTone(typ, 60, 0.25, 0.6, 0.1, nil)[:secs(0.5)]
		hard := renderTone(typ, 60, 1, 0.6, 0.1, nil)[:secs(0.5)]
		level := rmsOf(hard) / rmsOf(soft)
		bright := brightnessOf(hard) / brightnessOf(soft)
		if level < 1.05 && bright < 1.05 {
			t.Errorf("%s: velocity changes neither level (x%.2f) nor brightness (x%.2f)", typ, level, bright)
		}
	}
}

func TestEpianoWurliParamChangesTimbre(t *testing.T) {
	a := renderTone("epiano", 60, 0.8, 0.5, 0.1, map[string]float64{"wurli": 0})
	b := renderTone("epiano", 60, 0.8, 0.5, 0.1, map[string]float64{"wurli": 1})
	if math.Abs(brightnessOf(a)-brightnessOf(b)) < 0.01 {
		t.Fatal("wurli does not change the timbre")
	}
}

func TestOrganDrawbarsAndRotary(t *testing.T) {
	zero := map[string]float64{"db16": 0, "db513": 0, "db8": 0, "db4": 0, "db223": 0, "db2": 0, "db135": 0, "db113": 0, "db1": 0, "click": 0}
	only := func(k string) map[string]float64 {
		m := maps(zero)
		m[k] = 8
		return m
	}
	f0 := midiToFreq(60)
	for k, mult := range map[string]float64{"db8": 1, "db4": 2, "db2": 4, "db16": 0.5, "db223": 3} {
		x := renderTone("organ", 60, 1, 0.7, 0.1, only(k))[secs(0.2):secs(0.6)]
		on := goertzel(x, f0*mult)
		off := goertzel(x, f0*mult*1.5)
		if on < 100*off {
			t.Errorf("%s: no clear line at %vx (on %g off %g)", k, mult, on, off)
		}
	}
	g, _ := NewToneGen("organ")
	bus := g.(ToneBus)
	g.Set("depth", 1)
	g.Set("speed", 1)
	buf := make([][2]float32, 40000)
	for i := range buf {
		buf[i] = [2]float32{0.5, 0.5}
	}
	bus.ProcessBus(buf)
	var lo, hi float32 = 9, -9
	for _, f := range buf[20000:] {
		lo, hi = min(lo, f[0]), max(hi, f[0])
	}
	if hi-lo < 0.05 {
		t.Fatal("rotary does not modulate the level")
	}
}

func maps(m map[string]float64) map[string]float64 {
	o := make(map[string]float64, len(m)+1)
	for k, v := range m {
		o[k] = v
	}
	return o
}

// ---- chord layer ----

// fourVoice is the pad with a four-voice keyboard style.
type fourVoice struct{ ToneGen }

func (fourVoice) Voicing() VoicingStyle { return KeyboardVoicing(4) }

func TestChordLayerReducesBigChordsDeterministically(t *testing.T) {
	pad, _ := NewToneGen("pad")
	l := newChordLayer(fourVoice{pad})
	dm9 := theory.MustParseChord("Dm9") // D F A C E
	v := l.voicing(dm9, nil)
	if v.Count != 4 {
		t.Fatalf("Dm9 on 4 voices has %d notes", v.Count)
	}
	pcs := []int{}
	for _, n := range v.All() {
		pcs = append(pcs, n%12)
	}
	slices.Sort(pcs)
	// The fifth (A) is dropped first: D F C E remain.
	if !slices.Equal(pcs, []int{0, 2, 4, 5}) {
		t.Fatalf("reduced pitch classes = %v, want C D E F", pcs)
	}
	if again := l.voicing(dm9, nil); again != v {
		t.Fatal("reduction is not deterministic")
	}
	// 5-note chord, 3 voices: fifth then root go.
	l.setParams(map[string]float64{"voices": 3})
	if l.voicing(dm9, nil).Count != 3 {
		t.Fatal("voices param does not limit the voicing")
	}
	// Slash chords: the bass counts as one voice.
	l.setParams(map[string]float64{"voices": 4})
	if got := l.voicing(theory.MustParseChord("Cmaj9/E"), nil); got.Count != 4 || !got.HasBass {
		t.Fatalf("Cmaj9/E on 4 voices: %+v", got)
	}
	if got := theory.ReduceChord(dm9, 1); got.Count != 1 || got.Intervals[0] != 0 {
		t.Fatalf("ReduceChord to 1 = %+v", got)
	}
}

func activeDelays(l *chordLayer) map[int]int {
	out := map[int]int{}
	for i := range l.slots {
		if l.slots[i].active {
			out[int(l.slots[i].base)] = l.slots[i].delay
		}
	}
	return out
}

func TestChordLayerStrumDelaysAndDirection(t *testing.T) {
	pad, _ := NewToneGen("pad")
	l := newChordLayer(pad)
	voicing := theory.VoiceChord(theory.MustParseChord("Dm9"), nil)
	notes := voicing.All()
	ms := 20
	perStep := ms * SampleRate / 1000

	trig := func() map[int]int {
		l.releaseAll()
		l.trigger(&voicing, 0, ms, 1)
		return activeDelays(l)
	}
	l.strumDir = 0
	d := trig()
	for i, n := range notes {
		if d[n] != i*perStep {
			t.Fatalf("down-strum: note %d delay %d, want %d", n, d[n], i*perStep)
		}
	}
	l.strumDir = 1
	d = trig()
	for i, n := range notes {
		if d[n] != (len(notes)-1-i)*perStep {
			t.Fatalf("up-strum: note %d delay %d", n, d[n])
		}
	}
	l.strumDir = 0.5
	first, second := trig(), trig()
	if first[notes[0]] != 0 && first[notes[len(notes)-1]] != 0 {
		t.Fatal("alternate strum has no immediate note")
	}
	if (first[notes[0]] == 0) == (second[notes[0]] == 0) {
		t.Fatal("alternate strum did not flip direction")
	}
	l.strumDir = 0
	if d := trig(); d[notes[0]] != 0 {
		t.Fatal("strum 0 with Sxx: lowest note should start first")
	}
}

func TestChordLayerSingleNotePlaysOneVoice(t *testing.T) {
	for _, typ := range wantTones {
		g, _ := NewToneGen(typ)
		l := newChordLayer(g)
		var v theory.Voicing
		v.Notes[0], v.Count = 64, 1
		l.trigger(&v, 0, 30, 1)
		n := 0
		var peak float64
		for i := 0; i < secs(0.3); i++ {
			a, _ := l.next()
			peak = math.Max(peak, math.Abs(a))
		}
		for i := range l.slots {
			if l.slots[i].active {
				n++
			}
		}
		if n != 1 || peak == 0 {
			t.Errorf("%s: single note uses %d voices, peak %v", typ, n, peak)
		}
	}
}

// levelOfChord renders the Dm9 chord on a layer, level and peak of the sustain.
func levelOfChord(typ string) (rms, peak float64) {
	g, _ := NewToneGen(typ)
	l := newChordLayer(g)
	v := theory.VoiceChord(theory.MustParseChord("Dm9"), nil)
	l.trigger(&v, 0, 0, 1)
	n := secs(1.5)
	var sq float64
	for i := 0; i < n; i++ {
		a, _ := l.next()
		if i >= secs(0.3) {
			sq += a * a
			peak = math.Max(peak, math.Abs(a))
		}
	}
	return math.Sqrt(sq / float64(n-secs(0.3))), peak
}

func TestToneChordLevelsAreComparable(t *testing.T) {
	ref, _ := levelOfChord("keys")
	for _, typ := range wantTones {
		rms, peak := levelOfChord(typ)
		t.Logf("%-12s chord rms %.4f (%.1f dB re keys) peak %.3f", typ, rms, 20*math.Log10(rms/ref), peak)
		if rms < ref*0.25 || rms > ref*2.5 || peak > 0.9 {
			t.Errorf("%s: chord level rms %.4f peak %.3f far from keys rms %.4f", typ, rms, peak, ref)
		}
	}
}

// ---- song integration ----

func TestFiloAliasChordsLoadsAsPadOrKeys(t *testing.T) {
	load := func(params string) *Song {
		src := strings.Replace(string(handSong()), `"params": {"mode": 0}`, `"params": `+params, 1)
		s, err := UnmarshalFilo([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for params, want := range map[string]string{`{"mode": 0}`: "pad", `{"mode": 1}`: "keys", `{}`: "keys"} {
		in := load(params).Instrument(0x0A)
		if in.Type != want {
			t.Errorf("chords %s -> %q, want %q", params, in.Type, want)
		}
		if _, ok := in.Params["mode"]; ok {
			t.Errorf("mode param kept")
		}
	}
	s := load(`{"mode": 0, "attack": 0.7}`)
	if s.Instrument(0x0A).Params["attack"] != 0.7 {
		t.Fatal("attack lost")
	}
	out, err := MarshalFilo(s)
	if err != nil || !strings.Contains(string(out), `"type": "pad"`) || strings.Contains(string(out), `"chords"`) {
		t.Fatalf("written file keeps the alias: %v\n%s", err, out)
	}
	if _, err := UnmarshalFilo([]byte(strings.Replace(string(handSong()), `"mode": 0`, `"bogus": 0`, 1))); err == nil {
		t.Fatal("unknown param accepted")
	}
}

func TestToneInstrumentsPlayInSongs(t *testing.T) {
	for _, typ := range wantTones {
		s := DefaultSong()
		in := s.Instrument(InstChords)
		in.Type, in.Params = typ, nil
		in.Params = normalizeInstrumentParams(typ, nil)
		e := New()
		if err := e.SetSong(s); err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		e.Play()
		out := e.Render(3 * SampleRate)
		peak, rms, finite := stats(out)
		if !finite || peak > 1 || rms < 0.005 {
			t.Errorf("%s: default song peak %v rms %v finite %v", typ, peak, rms, finite)
		}
	}
}

func TestLegacyChordParamsKeepToneType(t *testing.T) {
	s := DefaultSong()
	in := s.Instrument(InstChords)
	in.Type = "epiano"
	in.Params = normalizeInstrumentParams("epiano", map[string]float64{"wurli": 0.8})
	e := New()
	_ = e.SetSong(s)
	e.UpdateParams(func(p *Params) { p.Master = 0.5 })
	got := e.Song().Instrument(InstChords)
	if got.Type != "epiano" || got.Params["wurli"] != 0.8 {
		t.Fatalf("legacy SetParams clobbered the tone: %+v", got)
	}
	e.UpdateParams(func(p *Params) { p.Chords = ChordDefaults(ChordPad) })
	if got := e.Song().Instrument(InstChords); got.Type != "epiano" {
		t.Fatalf("legacy mode switch changed an epiano to %q", got.Type)
	}
}

func TestChordsChainTargetCoversEveryToneType(t *testing.T) {
	for _, typ := range wantTones {
		s := DefaultSong()
		in := s.Instrument(InstChords)
		in.Type = typ
		in.Params = normalizeInstrumentParams(typ, nil)
		render := func(spec ChainSpec) []float32 {
			e := New()
			if err := e.SetSong(s); err != nil {
				t.Fatal(err)
			}
			if ids, err := e.keys(Chords); err != nil || !slices.Equal(ids, []int{InstChords}) {
				t.Fatalf("%s: Chords target keys = %v, %v", typ, ids, err)
			}
			if err := e.SetChain(Chords, spec); err != nil {
				t.Fatal(err)
			}
			e.Play()
			out := e.Render(SampleRate)
			l := make([]float32, len(out))
			for i, f := range out {
				l[i] = f[0]
			}
			return l
		}
		dry := render(nil)
		wet := render(ChainSpec{{Type: "tone", Params: map[string]float64{"cutoff": 300, "mix": 1}}})
		if slices.Equal(dry, wet) {
			t.Errorf("%s: SetChain(Chords, ...) had no effect", typ)
		}
	}
}
