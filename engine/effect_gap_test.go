package engine

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"sync"
	"testing"
)

// gapNoise returns n frames of full-scale stereo white noise from a fixed seed.
func gapNoise(n int, seed uint64) [][2]float32 {
	rng := rand.New(rand.NewPCG(seed, seed^0xabcdef))
	out := make([][2]float32, n)
	for i := range out {
		out[i] = [2]float32{float32(2*rng.Float64() - 1), float32(2*rng.Float64() - 1)}
	}
	return out
}

func gapClone(b [][2]float32) [][2]float32 { return append([][2]float32(nil), b...) }

// gapSignals are the input shapes every effect must cope with.
func gapSignals(n int) map[string][][2]float32 {
	dc := make([][2]float32, n)
	for i := range dc {
		dc[i] = [2]float32{0.7, -0.7}
	}
	return map[string][][2]float32{
		"sine":    sineBlock(220, 0.9, n),
		"silence": make([][2]float32, n),
		"dc":      dc,
		"noise":   gapNoise(n, 1),
	}
}

// gapConfigs yields parameter assignments that stress the range checks: the
// range ends, infinities, NaN, far out-of-range values and random mixes.
func gapConfigs(specs []ParamSpec, seed uint64) []map[string]float64 {
	rng := rand.New(rand.NewPCG(seed, 99))
	pick := func(s ParamSpec) float64 {
		switch rng.IntN(9) {
		case 0:
			return s.Min
		case 1:
			return s.Max
		case 2:
			return s.Default
		case 3:
			return math.Inf(1)
		case 4:
			return math.Inf(-1)
		case 5:
			return math.NaN()
		case 6:
			return s.Max + 1e6
		case 7:
			return s.Min - 1e6
		}
		return s.Min + rng.Float64()*(s.Max-s.Min)
	}
	var out []map[string]float64
	all := func(f func(ParamSpec) float64) map[string]float64 {
		m := make(map[string]float64, len(specs))
		for _, s := range specs {
			m[s.Name] = f(s)
		}
		return m
	}
	out = append(out,
		all(func(s ParamSpec) float64 { return s.Max }),
		all(func(s ParamSpec) float64 { return s.Min }),
		all(func(s ParamSpec) float64 { return math.Inf(1) }),
		all(func(s ParamSpec) float64 { return math.Inf(-1) }),
		all(func(s ParamSpec) float64 { return math.NaN() }),
	)
	for range 12 {
		out = append(out, all(pick))
	}
	return out
}

func gapApply(e Effect, cfg map[string]float64) {
	for name, v := range cfg {
		e.Set(name, v)
	}
}

func TestEffectSpecsAreWellFormed(t *testing.T) {
	wantKind := map[string]Kind{
		"crush": Processor, "saturation": Processor, "tape": Processor,
		"telephone": Processor, "tone": Processor,
		"rain": Texture, "vinyl": Texture, "wind": Texture, "stream": Texture,
		"chorus": Processor, "flanger": Processor, "phaser": Processor,
		"tremolo": Processor, "delay": Processor, "reverb": Processor,
		"overdrive": Processor, "distortion": Processor, "fuzz": Processor,
		"autowah": Processor, "compressor": Processor, "eq": Processor,
	}
	for _, typ := range EffectTypes() {
		e := newTestEffect(t, typ)
		if want, ok := wantKind[typ]; !ok || e.Kind() != want {
			t.Errorf("%s: kind %v, want %v", typ, e.Kind(), want)
		}
		seen := map[string]bool{}
		hasMix := false
		for _, p := range e.Params() {
			if p.Name == "" || p.Label == "" {
				t.Errorf("%s: unnamed or unlabelled param %+v", typ, p)
			}
			if seen[p.Name] {
				t.Errorf("%s: duplicate param %q", typ, p.Name)
			}
			seen[p.Name] = true
			if !(p.Min < p.Max) {
				t.Errorf("%s.%s: Min %v not below Max %v", typ, p.Name, p.Min, p.Max)
			}
			if !(p.Min <= p.Default && p.Default <= p.Max) {
				t.Errorf("%s.%s: default %v outside [%v, %v]", typ, p.Name, p.Default, p.Min, p.Max)
			}
			if p.Log && !(p.Min > 0) {
				t.Errorf("%s.%s: log scale needs Min > 0", typ, p.Name)
			}
			if p.Name == "mix" {
				hasMix = true
				if p.Min != 0 || p.Max != 1 {
					t.Errorf("%s: mix range [%v, %v], want [0, 1]", typ, p.Min, p.Max)
				}
			}
			mid := (p.Min + p.Max) / 2
			e.Set(p.Name, mid)
			if e.Get(p.Name) != mid {
				t.Errorf("%s.%s: mid-range Set/Get round trip gave %v", typ, p.Name, e.Get(p.Name))
			}
			e.Set(p.Name, math.Inf(1))
			if e.Get(p.Name) != p.Max {
				t.Errorf("%s.%s: +Inf not clamped to Max: %v", typ, p.Name, e.Get(p.Name))
			}
			e.Set(p.Name, math.Inf(-1))
			if e.Get(p.Name) != p.Min {
				t.Errorf("%s.%s: -Inf not clamped to Min: %v", typ, p.Name, e.Get(p.Name))
			}
		}
		if !hasMix {
			t.Errorf("%s: no mix param", typ)
		}
		if e.Get("no-such-param") != 0 {
			t.Errorf("%s: Get of unknown name should be 0", typ)
		}
	}
}

func TestEveryEffectStaysFiniteAndBoundedAtExtremeParams(t *testing.T) {
	const frames = SampleRate / 2
	for _, typ := range EffectTypes() {
		specs := newTestEffect(t, typ).Params()
		for ci, cfg := range gapConfigs(specs, uint64(len(typ))) {
			for name, in := range gapSignals(frames) {
				e := newTestEffect(t, typ)
				gapApply(e, cfg)
				buf := gapClone(in)
				processBlocks(e, buf)
				peak, _, finite := stats(buf)
				// Three +18 dB EQ bands legitimately exceed 4 at all-max.
				limit := 4.0
				if typ == "eq" {
					limit = 20
				}
				if !finite || peak > limit {
					t.Errorf("%s config %d on %s: finite=%v peak=%v", typ, ci, name, finite, peak)
				}
			}
		}
	}
}

func TestProcessorMixZeroIsExactIdentityWhateverTheOtherParams(t *testing.T) {
	for _, typ := range EffectTypes() {
		e := newTestEffect(t, typ)
		if e.Kind() != Processor {
			continue
		}
		for _, p := range e.Params() {
			if p.Name != "mix" {
				e.Set(p.Name, p.Max)
			}
		}
		e.Set("mix", 0)
		src := gapNoise(8192, 5)
		buf := gapClone(src)
		processBlocks(e, buf)
		if !reflect.DeepEqual(src, buf) {
			t.Errorf("%s: mix=0 with other params at max changed the signal", typ)
		}
	}
}

func TestResetRestoresDeterministicOutput(t *testing.T) {
	for _, typ := range EffectTypes() {
		t.Run(typ, func(t *testing.T) {
			e := newTestEffect(t, typ)
			e.Set("mix", 1)
			in := gapNoise(SampleRate/4, 3)
			first := gapClone(in)
			processBlocks(e, first)
			e.Reset()
			second := gapClone(in)
			processBlocks(e, second)
			if !reflect.DeepEqual(first, second) {
				t.Errorf("process, Reset, process gave different output")
			}
		})
	}
}

func TestBypassedSlotIsSkippedExactly(t *testing.T) {
	tone := EffectSpec{Type: "tone", Params: map[string]float64{"cutoff": 1000}}
	with, _, err := BuildChain(ChainSpec{{Type: "crush", Bypass: true}, tone}, 1)
	if err != nil {
		t.Fatal(err)
	}
	without, _, err := BuildChain(ChainSpec{tone}, 1)
	if err != nil {
		t.Fatal(err)
	}
	in := gapNoise(4096, 8)
	a, b := gapClone(in), gapClone(in)
	with.Process(a)
	without.Process(b)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("bypassed slot changed the output of the remaining chain")
	}
}

func TestTexturesAudibleAtDefaultMix(t *testing.T) {
	for _, typ := range EffectTypes() {
		e := newTestEffect(t, typ)
		if e.Kind() != Texture {
			continue
		}
		buf := make([][2]float32, 2*SampleRate)
		processBlocks(e, buf)
		_, rms, finite := stats(buf)
		if !finite || rms < 1e-3 {
			t.Errorf("%s at default mix %v: rms %v finite %v", typ, e.Get("mix"), rms, finite)
		}
	}
}

// gapRMS returns the RMS over both channels of frames.
func gapRMS(frames [][2]float32) float64 {
	var s float64
	for _, f := range frames {
		s += float64(f[0])*float64(f[0]) + float64(f[1])*float64(f[1])
	}
	return math.Sqrt(s / float64(2*len(frames)))
}

// TestTexturesStayStableOverSixtySeconds renders 60 s of each texture at its
// defaults and at its loudest settings. It checks the peak, the DC offset and
// that the level does not drift between the start and the end.
func TestTexturesStayStableOverSixtySeconds(t *testing.T) {
	const seconds = 60
	n := seconds * SampleRate
	for _, typ := range EffectTypes() {
		probe := newTestEffect(t, typ)
		if probe.Kind() != Texture {
			continue
		}
		for _, loud := range []bool{false, true} {
			e := newTestEffect(t, typ)
			if loud {
				for _, p := range e.Params() {
					e.Set(p.Name, p.Max)
				}
			}
			buf := make([][2]float32, n)
			processBlocks(e, buf)
			peak, _, finite := stats(buf)
			if !finite || peak > 4 {
				t.Errorf("%s loud=%v: finite=%v peak=%v over %ds", typ, loud, finite, peak, seconds)
			}
			var sum float64
			for _, f := range buf {
				sum += float64(f[0]) + float64(f[1])
			}
			if mean := sum / float64(2*n); math.Abs(mean) > 0.01 {
				t.Errorf("%s loud=%v: DC offset %v", typ, loud, mean)
			}
			first := gapRMS(buf[:5*SampleRate])
			last := gapRMS(buf[n-5*SampleRate:])
			if first < 1e-4 || last/first < 0.5 || last/first > 2 {
				t.Errorf("%s loud=%v: level drifted, first 5 s rms %v, last 5 s rms %v", typ, loud, first, last)
			}
		}
	}
}

// gapLevel returns the RMS of a sine at freq after the effect settles.
func gapLevel(t *testing.T, typ string, freq float64, set map[string]float64) float64 {
	t.Helper()
	e := newTestEffect(t, typ)
	for k, v := range set {
		e.Set(k, v)
	}
	buf := sineBlock(freq, 0.3, SampleRate/2)
	processBlocks(e, buf)
	_, rms, _ := stats(buf[SampleRate/4:])
	return rms
}

func TestTelephoneAttenuatesOutOfBandByTwelveDB(t *testing.T) {
	const twelveDB = 0.2512 // 10^(-12/20)
	for _, drive := range []float64{0, 0.3} {
		set := map[string]float64{"drive": drive}
		mid := gapLevel(t, "telephone", 1000, set)
		for _, f := range []float64{100, 8000} {
			if got := gapLevel(t, "telephone", f, set) / mid; got > twelveDB {
				t.Errorf("drive %v: %v Hz is %.1f dB re 1 kHz, want <= -12 dB", drive, f, 20*math.Log10(got))
			}
		}
	}
}

func TestCrushAtFullResolutionIsIdentity(t *testing.T) {
	e := newTestEffect(t, "crush")
	e.Set("bits", 16)
	e.Set("downsample", 1)
	e.Set("mix", 1)
	src := gapNoise(4096, 11)
	buf := gapClone(src)
	processBlocks(e, buf)
	for i := range src {
		for c := range 2 {
			if d := math.Abs(float64(buf[i][c]) - float64(src[i][c])); d > 1e-4 {
				t.Fatalf("frame %d ch %d: %v became %v", i, c, src[i][c], buf[i][c])
			}
		}
	}
}

func TestSaturationWithZeroDriveIsIdentity(t *testing.T) {
	e := newTestEffect(t, "saturation")
	e.Set("drive", 0)
	e.Set("mix", 1)
	src := gapNoise(4096, 12)
	buf := gapClone(src)
	processBlocks(e, buf)
	for i := range src {
		for c := range 2 {
			if d := math.Abs(float64(buf[i][c]) - float64(src[i][c])); d > 1e-4 {
				t.Fatalf("frame %d ch %d: %v became %v", i, c, src[i][c], buf[i][c])
			}
		}
	}
}

func TestTelephoneMonoCollapsesChannels(t *testing.T) {
	left := sineBlock(700, 0.5, 4096)
	in := make([][2]float32, len(left))
	for i := range left {
		in[i] = [2]float32{left[i][0], 0}
	}
	run := func(mono float64) [][2]float32 {
		e := newTestEffect(t, "telephone")
		e.Set("mono", mono)
		buf := gapClone(in)
		processBlocks(e, buf)
		return buf
	}
	for _, f := range run(1) {
		if f[0] != f[1] {
			t.Fatalf("mono telephone left %v != right %v", f[0], f[1])
		}
	}
	if reflect.DeepEqual(run(0)[2000:2010], run(1)[2000:2010]) {
		t.Fatal("stereo telephone should keep channels apart")
	}
}

// The tape effect with wow, flutter, saturation, tone and hiss all off and
// mix 1 is a pure 128-sample delay (its documented latency).
func TestTapeWithColourOffIsPureDelayOfBaseLatency(t *testing.T) {
	e := newTestEffect(t, "tape")
	for name, v := range map[string]float64{"wow": 0, "flutter": 0, "saturation": 0, "tone": 1, "hiss": 0, "mix": 1} {
		e.Set(name, v)
	}
	in := gapNoise(4096, 21)
	buf := gapClone(in)
	processBlocks(e, buf)
	const latency = int(delayBase)
	for i := latency; i < len(in); i++ {
		for c := range 2 {
			if d := math.Abs(float64(buf[i][c]) - float64(in[i-latency][c])); d > 1e-6 {
				t.Fatalf("frame %d ch %d: got %v, want input from %d samples earlier %v", i, c, buf[i][c], latency, in[i-latency][c])
			}
		}
	}
}

func TestRegisterEffectRejectsEmptyNameAndNilConstructor(t *testing.T) {
	for name, fn := range map[string]func(){
		"empty name": func() { RegisterEffect("", func(float64) Effect { return nil }) },
		"nil ctor":   func() { RegisterEffect("gap-nil-ctor", nil) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: expected panic", name)
				}
			}()
			fn()
		}()
	}
}

func TestEffectProcessDoesNotAllocate(t *testing.T) {
	for _, typ := range EffectTypes() {
		e := newTestEffect(t, typ)
		e.Set("mix", 1)
		buf := sineBlock(440, 0.5, 256)
		if allocs := testing.AllocsPerRun(20, func() { e.Process(buf) }); allocs != 0 {
			t.Errorf("%s: Process allocates %v times per block", typ, allocs)
		}
	}
}

func TestRandomEffectsInOneChainGetDistinctSeeds(t *testing.T) {
	spec := ChainSpec{{Type: "rain", Params: map[string]float64{"mix": 1}}, {Type: "rain", Params: map[string]float64{"mix": 1}}}
	c, _, err := BuildChain(spec, 1)
	if err != nil {
		t.Fatal(err)
	}
	a := make([][2]float32, SampleRate/4)
	b := make([][2]float32, SampleRate/4)
	c.Effect(0).Process(a)
	c.Effect(1).Process(b)
	if reflect.DeepEqual(a, b) {
		t.Fatal("two rain slots produced identical noise")
	}
	again, _, _ := BuildChain(spec, 1)
	x := make([][2]float32, len(a))
	again.Effect(0).Process(x)
	if !reflect.DeepEqual(a, x) {
		t.Fatal("same chain seed must reproduce the same noise")
	}
}

func TestBuildChainNormalizesSpec(t *testing.T) {
	spec := ChainSpec{
		{Type: "rain", Params: map[string]float64{"density": 0.4, "nope": 9}},
		{Type: "crush", Bypass: true},
	}
	c, norm, err := BuildChain(spec, 1)
	if err != nil {
		t.Fatal(err)
	}
	if c.Len() != 2 {
		t.Fatalf("Len = %d", c.Len())
	}
	rain := norm[0].Params
	if len(rain) != 4 || rain["density"] != 0.4 || rain["intensity"] != 0.5 || rain["mix"] != 0.5 {
		t.Fatalf("rain normalized to %v", rain)
	}
	if _, ok := rain["nope"]; ok {
		t.Fatal("unknown param leaked into normalized spec")
	}
	if !norm[1].Bypass || norm[1].Params["bits"] != 10 || norm[1].Params["downsample"] != 3 || norm[1].Params["mix"] != 1 {
		t.Fatalf("crush normalized to %+v", norm[1])
	}
	_, again, err := BuildChain(norm, 1)
	if err != nil || !reflect.DeepEqual(norm, again) {
		t.Fatalf("normalized spec is not a fixed point: %v", err)
	}
	if _, _, err := BuildChain(ChainSpec{{Type: "nope"}}, 1); err == nil {
		t.Fatal("unknown type should fail")
	}
}

func TestChainSpecJSONRoundTripKeepsDefaultMasterChain(t *testing.T) {
	data, err := json.Marshal(DefaultMasterChain())
	if err != nil {
		t.Fatal(err)
	}
	var back ChainSpec
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	_, want, _ := BuildChain(DefaultMasterChain(), 1)
	_, got, err := BuildChain(back, 1)
	if err != nil || !reflect.DeepEqual(want, got) {
		t.Fatalf("JSON round trip changed the chain: %v", err)
	}
	var partial ChainSpec
	if err := json.Unmarshal([]byte(`[{"type":"telephone"}]`), &partial); err != nil {
		t.Fatal(err)
	}
	_, norm, _ := BuildChain(partial, 1)
	defaults := newTestEffect(t, "telephone")
	for _, p := range defaults.Params() {
		if norm[0].Params[p.Name] != p.Default {
			t.Errorf("omitted %s = %v, want default %v", p.Name, norm[0].Params[p.Name], p.Default)
		}
	}
}

func TestSetChainSameStructureUsesDefaultsForOmittedParams(t *testing.T) {
	e := New()
	if err := e.SetChain(Master, ChainSpec{{Type: "tape", Params: map[string]float64{"wow": 0.9}}}); err != nil {
		t.Fatal(err)
	}
	if err := e.SetChain(Master, ChainSpec{{Type: "tape"}}); err != nil {
		t.Fatal(err)
	}
	if got := e.Chain(Master)[0].Params["wow"]; got != 0.3 {
		t.Fatalf("tape wow after a spec that omits it = %v, want the default 0.3 (a fresh build gives the default)", got)
	}
}

func TestEngineChainEditErrorsChangeNothing(t *testing.T) {
	e := New()
	before := e.Chain(Master)
	checks := map[string]error{
		"no chain on Drums":    e.UpdateEffectParam(Drums, 0, "mix", 1),
		"negative slot":        e.UpdateEffectParam(Master, -1, "mix", 1),
		"slot past end":        e.UpdateEffectParam(Master, 99, "mix", 1),
		"invalid target":       e.UpdateEffectParam(ChainTarget(9), 0, "mix", 1),
		"name from other type": e.UpdateEffectParam(Master, 1, "wow", 1),
		"bypass no chain":      e.SetEffectBypass(Drums, 0, true),
		"bypass past end":      e.SetEffectBypass(Master, 99, true),
		"bypass invalid":       e.SetEffectBypass(ChainTarget(-1), 0, true),
		"set invalid target":   e.SetChain(ChainTarget(9), nil),
	}
	for name, err := range checks {
		if err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if e.Chain(ChainTarget(9)) != nil {
		t.Error("Chain of an invalid target should be nil")
	}
	if !reflect.DeepEqual(before, e.Chain(Master)) {
		t.Fatal("failed edits changed the master chain")
	}
}

func TestUpdateEffectParamClampsAndBypassIsLive(t *testing.T) {
	e := New()
	if err := e.SetChain(Master, LofiClassicChain()); err != nil {
		t.Fatal(err)
	}
	if err := e.UpdateEffectParam(Master, 0, "wow", math.Inf(1)); err != nil {
		t.Fatal(err)
	}
	if got := e.Chain(Master)[0].Params["wow"]; got != 1 {
		t.Fatalf("wow = %v, want clamp to 1", got)
	}
	if err := e.SetEffectBypass(Master, 2, true); err != nil {
		t.Fatal(err)
	}
	if !e.Chain(Master)[2].Bypass || !(*e.chainTab.Load())[0].slots[2].bypass.Load() {
		t.Fatal("bypass not applied to the live chain and the spec")
	}
}

func TestEmptyChainAndAllBypassedChainAreIdentity(t *testing.T) {
	c, _, err := BuildChain(nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	src := gapNoise(1024, 31)
	buf := gapClone(src)
	c.Process(buf)
	if !reflect.DeepEqual(src, buf) {
		t.Fatal("empty chain changed the signal")
	}

	render := func(setup func(*Engine)) [][2]float32 {
		e := New()
		setup(e)
		e.Play()
		return e.Render(SampleRate / 2)
	}
	empty := render(func(e *Engine) { _ = e.SetChain(Master, nil) })
	bypassed := render(func(e *Engine) {
		spec := DefaultMasterChain()
		for i := range spec {
			spec[i].Bypass = true
		}
		_ = e.SetChain(Master, spec)
	})
	if !reflect.DeepEqual(empty, bypassed) {
		t.Fatal("an empty master chain and an all-bypassed one should render identically")
	}
}

func TestChordsChainOnlyAffectsChords(t *testing.T) {
	render := func(chords ChainSpec, level float64) [][2]float32 {
		e := New()
		if err := e.SetChain(Chords, chords); err != nil {
			t.Fatal(err)
		}
		p := e.Params()
		p.Chords.Level = level
		e.SetParams(p)
		e.Play()
		return e.Render(SampleRate)
	}
	tel := ChainSpec{{Type: "telephone"}}
	if !reflect.DeepEqual(render(nil, 0), render(tel, 0)) {
		t.Fatal("a chords chain changed the output while chords are muted")
	}
	if reflect.DeepEqual(render(nil, 0.5), render(tel, 0.5)) {
		t.Fatal("a telephone chords chain should change the audible chords")
	}
	vinyl := ChainSpec{{Type: "vinyl", Params: map[string]float64{"hiss": 1}}}
	if reflect.DeepEqual(render(nil, 0), render(vinyl, 0)) {
		t.Fatal("a texture on the chords chain should sound even with chords muted")
	}
}

func TestRenderBarsExcludesMetronomeAndIsDeterministicWithTextures(t *testing.T) {
	e := New()
	p := e.Params()
	p.Metronome.Level = 1
	e.SetParams(p)
	off := e.RenderBars(2)

	p.Metronome.On, p.Metronome.CountIn = true, true
	e.SetParams(p)
	on := e.RenderBars(2)
	if !reflect.DeepEqual(off, on) {
		t.Fatal("metronome leaked into RenderBars")
	}
	if want := 2 * StepsPerBar * 60 * SampleRate / 80 / 4; len(off) != want {
		t.Fatalf("RenderBars length %d, want %d", len(off), want)
	}

	rain := EffectSpec{Type: "rain", Params: map[string]float64{"mix": 1}}
	wind := EffectSpec{Type: "wind", Params: map[string]float64{"mix": 1}}
	if err := e.SetChain(Master, append(DefaultMasterChain(), rain, wind)); err != nil {
		t.Fatal(err)
	}
	if err := e.SetChain(Drums, ChainSpec{{Type: "vinyl", Params: map[string]float64{"hiss": 1}}}); err != nil {
		t.Fatal(err)
	}
	a := e.RenderBars(2)
	if !reflect.DeepEqual(a, e.RenderBars(2)) {
		t.Fatal("two RenderBars calls differ with textures in the chains")
	}
	e.Play()
	e.Render(20000)
	e.Stop()
	if !reflect.DeepEqual(a, e.RenderBars(2)) {
		t.Fatal("live rendering changed RenderBars output")
	}
}

func TestChainEditsAndRenderBarsAreRaceFreeWhileReading(t *testing.T) {
	e := New()
	e.Play()
	const rounds = 150
	var wg sync.WaitGroup
	run := func(f func(i int)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range rounds {
				f(i)
			}
		}()
	}
	run(func(i int) {
		spec := ChainSpec{{Type: "tape"}, {Type: "rain"}}
		if i%2 == 1 {
			spec = ChainSpec{{Type: "rain"}, {Type: "crush"}, {Type: "wind"}}
		}
		if err := e.SetChain(Master, spec); err != nil {
			t.Error(err)
		}
	})
	run(func(i int) {
		if i%2 == 0 {
			_ = e.SetChain(Drums, ChainSpec{{Type: "vinyl"}})
		} else {
			_ = e.SetChain(Drums, nil)
		}
	})
	run(func(i int) {
		_ = e.UpdateEffectParam(Master, 0, "wow", float64(i%10)/10)
		_ = e.UpdateEffectParam(Master, 0, "mix", float64(i%7)/7)
		_ = e.UpdateEffectParam(Drums, 0, "hiss", float64(i%5)/5)
	})
	run(func(i int) {
		_ = e.SetEffectBypass(Master, 0, i%2 == 0)
		_ = e.SetEffectBypass(Drums, 0, i%3 == 0)
	})
	run(func(i int) {
		s := e.Chain(Master)
		if len(s) > 0 {
			s[0].Params["mix"] = -1
			s = append(s, EffectSpec{Type: "tone"})
		}
	})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 5 {
			out := e.RenderBars(1)
			if _, _, finite := stats(out); !finite {
				t.Error("RenderBars produced non-finite output during edits")
			}
		}
	}()

	buf := make([]byte, 4096*BytesPerFrame)
	for range 100 {
		if _, err := e.Read(buf); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < len(buf); i += 4 {
			v := math.Float32frombits(uint32(buf[i]) | uint32(buf[i+1])<<8 | uint32(buf[i+2])<<16 | uint32(buf[i+3])<<24)
			if v != v || math.Abs(float64(v)) > 1 {
				t.Fatalf("live output sample %v out of range", v)
			}
		}
	}
	wg.Wait()
}

func TestLimiterCapsPeaksZeroesNonFiniteAndRecovers(t *testing.T) {
	lim := newLimiter()
	for range 100 {
		l, r := lim.process(5, -5)
		if math.Abs(l) > limiterCeil+1e-9 || math.Abs(r) > limiterCeil+1e-9 {
			t.Fatalf("peak not limited: %v %v", l, r)
		}
	}
	l, r := lim.process(math.NaN(), math.Inf(1))
	if l != 0 || math.Abs(r) > limiterCeil {
		t.Fatalf("non-finite input gave %v %v", l, r)
	}
	var l2 float64
	for range SampleRate {
		l2, _ = lim.process(0.5, 0.5)
	}
	if math.Abs(l2-0.5) > 1e-3 {
		t.Fatalf("gain did not recover after the peak: %v", l2)
	}
}
