package engine

import (
	"encoding/json"
	"math"
	"reflect"
	"sort"
	"sync"
	"testing"
)

var allEffectTypes = []string{"autowah", "chorus", "compressor", "crush", "delay", "distortion", "eq", "flanger", "fuzz", "overdrive", "phaser", "rain", "reverb", "saturation", "stream", "tape", "telephone", "tone", "tremolo", "vinyl", "wind"}

func sineBlock(freq, amp float64, n int) [][2]float32 {
	b := make([][2]float32, n)
	for i := range b {
		v := float32(amp * math.Sin(2*math.Pi*freq*float64(i)/SampleRate))
		b[i] = [2]float32{v, v}
	}
	return b
}

func newTestEffect(t *testing.T, typ string) Effect {
	t.Helper()
	e, err := NewEffect(typ)
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := e.(Seeder); ok {
		s.SetSeed(42)
	}
	return e
}

// processBlocks runs buf through e in 256-frame blocks.
func processBlocks(e Effect, buf [][2]float32) {
	for i := 0; i < len(buf); i += 256 {
		e.Process(buf[i:min(i+256, len(buf))])
	}
}

func TestRegistryListsBuiltinsSorted(t *testing.T) {
	got := EffectTypes()
	if !sort.StringsAreSorted(got) || !reflect.DeepEqual(got, allEffectTypes) {
		t.Fatalf("EffectTypes = %v, want %v", got, allEffectTypes)
	}
	if _, err := NewEffect("nope"); err == nil {
		t.Fatal("unknown type should error")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate registration should panic")
		}
	}()
	RegisterEffect("tape", func(float64) Effect { return nil })
}

func TestEffectRegistryRoundTrip(t *testing.T) {
	for _, typ := range EffectTypes() {
		e := newTestEffect(t, typ)
		if e.Type() != typ {
			t.Errorf("%s: Type() = %q", typ, e.Type())
		}
		hasMix := false
		for _, p := range e.Params() {
			if p.Name == "mix" {
				hasMix = true
			}
			if p.Min >= p.Max || p.Default < p.Min || p.Default > p.Max || p.Label == "" {
				t.Errorf("%s.%s: bad spec %+v", typ, p.Name, p)
			}
			if p.Log && p.Min <= 0 {
				t.Errorf("%s.%s: log param needs Min > 0", typ, p.Name)
			}
			if e.Get(p.Name) != p.Default {
				t.Errorf("%s.%s: Get = %v, want default %v", typ, p.Name, e.Get(p.Name), p.Default)
			}
			e.Set(p.Name, p.Max*10+1)
			if e.Get(p.Name) != p.Max {
				t.Errorf("%s.%s: not clamped high: %v", typ, p.Name, e.Get(p.Name))
			}
			e.Set(p.Name, math.NaN())
			e.Set(p.Name, p.Min-1e9)
			if e.Get(p.Name) != p.Min {
				t.Errorf("%s.%s: not clamped low / NaN not ignored: %v", typ, p.Name, e.Get(p.Name))
			}
		}
		if !hasMix {
			t.Errorf("%s: no mix param", typ)
		}
		e.Set("bogus", 1) // ignored
	}
}

func TestChainSpecJSONRoundTrip(t *testing.T) {
	in := []byte(`[{"type":"rain","params":{"density":0.4,"mix":0.3}},{"type":"tape","bypass":true}]`)
	var spec ChainSpec
	if err := json.Unmarshal(in, &spec); err != nil {
		t.Fatal(err)
	}
	if len(spec) != 2 || spec[0].Params["density"] != 0.4 || !spec[1].Bypass {
		t.Fatalf("parsed %+v", spec)
	}
	out, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	var back ChainSpec
	if err := json.Unmarshal(out, &back); err != nil || !reflect.DeepEqual(spec, back) {
		t.Fatalf("round trip: %v, %+v vs %+v", err, back, spec)
	}
	e := New()
	if err := e.SetChain(Master, spec); err != nil {
		t.Fatal(err)
	}
	got := e.Chain(Master)
	if got[0].Params["density"] != 0.4 || got[0].Params["mix"] != 0.3 || got[0].Params["intensity"] != 0.5 {
		t.Fatalf("normalized spec missing values: %+v", got[0].Params)
	}
	got[0].Params["density"] = 1 // Chain returns a copy
	if e.Chain(Master)[0].Params["density"] != 0.4 {
		t.Fatal("Chain must return a copy")
	}
	if err := e.SetChain(Master, ChainSpec{{Type: "bogus"}}); err == nil {
		t.Fatal("unknown type should fail")
	}
	if len(e.Chain(Master)) != 2 {
		t.Fatal("failed SetChain must not change the chain")
	}
}

func TestEffectsAreFiniteAndBounded(t *testing.T) {
	for _, typ := range EffectTypes() {
		for _, extreme := range []bool{false, true} {
			e := newTestEffect(t, typ)
			if extreme {
				for _, p := range e.Params() {
					e.Set(p.Name, p.Max)
				}
			}
			buf := sineBlock(220, 0.9, SampleRate)
			processBlocks(e, buf)
			peak, _, finite := stats(buf)
			limit := 4.0
			if typ == "eq" {
				limit = 20 // +18 dB on three bands is a legitimate boost
			}
			if !finite || peak > limit {
				t.Errorf("%s extreme=%v: finite=%v peak=%v", typ, extreme, finite, peak)
			}
		}
	}
}

func TestProcessorMixZeroIsIdentityAndTexturesAddNothing(t *testing.T) {
	for _, typ := range EffectTypes() {
		e := newTestEffect(t, typ)
		e.Set("mix", 0)
		src := sineBlock(330, 0.5, 4096)
		buf := append([][2]float32(nil), src...)
		processBlocks(e, buf)
		if !reflect.DeepEqual(src, buf) {
			t.Errorf("%s: mix=0 changed the signal (%s)", typ, e.Kind())
		}
	}
}

func TestBypassIsIdentity(t *testing.T) {
	spec := make(ChainSpec, 0)
	for _, typ := range EffectTypes() {
		spec = append(spec, EffectSpec{Type: typ, Bypass: true})
	}
	c, _, err := BuildChain(spec, 1)
	if err != nil {
		t.Fatal(err)
	}
	src := sineBlock(330, 0.5, 2048)
	buf := append([][2]float32(nil), src...)
	c.Process(buf)
	if !reflect.DeepEqual(src, buf) {
		t.Fatal("bypassed chain changed the signal")
	}
	c.SetBypass(0, false)
	c.Process(buf)
	if reflect.DeepEqual(src, buf) {
		t.Fatal("un-bypassed slot should process")
	}
}

func TestTexturesAreDeterministicAndAudible(t *testing.T) {
	for _, typ := range EffectTypes() {
		if e := newTestEffect(t, typ); e.Kind() != Texture {
			continue
		}
		render := func(seed uint64) [][2]float32 {
			e, _ := NewEffect(typ)
			e.(Seeder).SetSeed(seed)
			e.Set("mix", 1)
			buf := make([][2]float32, 2*SampleRate)
			processBlocks(e, buf)
			return buf
		}
		a, b, c := render(7), render(7), render(8)
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: same seed gave different output", typ)
		}
		if reflect.DeepEqual(a, c) {
			t.Errorf("%s: different seeds gave identical output", typ)
		}
		_, rms, finite := stats(a)
		if !finite || rms < 1e-3 {
			t.Errorf("%s: texture silent or non-finite (rms %v)", typ, rms)
		}
	}
}

func TestRainAndWindAreStereoDecorrelated(t *testing.T) {
	for _, typ := range []string{"rain", "wind"} {
		e := newTestEffect(t, typ)
		e.Set("mix", 1)
		buf := make([][2]float32, SampleRate)
		processBlocks(e, buf)
		var ll, rr, lr float64
		for _, f := range buf {
			ll += float64(f[0]) * float64(f[0])
			rr += float64(f[1]) * float64(f[1])
			lr += float64(f[0]) * float64(f[1])
		}
		if corr := lr / math.Sqrt(ll*rr); math.Abs(corr) > 0.5 {
			t.Errorf("%s: channels too correlated (%v)", typ, corr)
		}
	}
}

func TestTelephoneNarrowsBand(t *testing.T) {
	level := func(freq float64) float64 {
		e := newTestEffect(t, "telephone")
		e.Set("drive", 0)
		buf := sineBlock(freq, 0.3, SampleRate/2)
		processBlocks(e, buf)
		_, rms, _ := stats(buf[SampleRate/4:])
		return rms
	}
	mid := level(1000)
	for _, f := range []float64{100, 8000} {
		if l := level(f); l > mid*0.35 {
			t.Errorf("%v Hz level %v not well below 1 kHz level %v", f, l, mid)
		}
	}
}

func TestToneLowPassAttenuatesHighs(t *testing.T) {
	e := newTestEffect(t, "tone")
	e.Set("cutoff", 1000)
	buf := sineBlock(8000, 0.5, 8192)
	processBlocks(e, buf)
	if _, rms, _ := stats(buf[4096:]); rms > 0.02 {
		t.Fatalf("8 kHz through 1 kHz low-pass: rms %v", rms)
	}
}

func TestChainSwapWhileRenderingIsRaceFree(t *testing.T) {
	e := New()
	e.Play()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			target := ChainTargets()[i%4]
			var spec ChainSpec
			for j := 0; j <= i%3; j++ {
				spec = append(spec, EffectSpec{Type: EffectTypes()[(i+j)%len(allEffectTypes)]})
			}
			if err := e.SetChain(target, spec); err != nil {
				t.Error(err)
				return
			}
			_ = e.UpdateEffectParam(target, 0, "mix", float64(i%10)/10)
			_ = e.SetEffectBypass(target, 0, i%2 == 0)
			e.SetChain(target, e.Chain(target))
		}
	}()
	for i := 0; i < 150; i++ {
		out := e.Render(512)
		if _, _, finite := stats(out); !finite {
			t.Fatal("non-finite output while swapping chains")
		}
	}
	close(stop)
	wg.Wait()
}

func TestParamUpdateKeepsChainAndState(t *testing.T) {
	e := New()
	if err := e.SetChain(Master, ChainSpec{{Type: "tape"}, {Type: "vinyl"}}); err != nil {
		t.Fatal(err)
	}
	e.Play()
	e.Render(4096)
	before := e.chains[Master].Load()
	tp := before.Effect(0).(*tape)
	phase := tp.wowPh
	if err := e.UpdateEffectParam(Master, 0, "wow", 0.9); err != nil {
		t.Fatal(err)
	}
	spec := e.Chain(Master)
	spec[1].Params["crackle"] = 0.8
	if err := e.SetChain(Master, spec); err != nil {
		t.Fatal(err)
	}
	if e.chains[Master].Load() != before {
		t.Fatal("param-only updates must not rebuild the chain")
	}
	if tp.wowPh != phase || tp.Get("wow") != 0.9 || before.Effect(1).Get("crackle") != 0.8 {
		t.Fatal("state reset or params not applied")
	}
	if e.UpdateEffectParam(Master, 5, "wow", 1) == nil || e.UpdateEffectParam(Master, 0, "bogus", 1) == nil {
		t.Fatal("bad slot/name should error")
	}
	e.Render(512)
	if tp.wowPh == phase {
		t.Fatal("effect should keep running")
	}
	if err := e.SetChain(Master, ChainSpec{{Type: "vinyl"}, {Type: "tape"}}); err != nil {
		t.Fatal(err)
	}
	if e.chains[Master].Load() == before {
		t.Fatal("structure change should rebuild")
	}
}

func TestInstrumentChainAppliesOnlyToItsInstrument(t *testing.T) {
	render := func(target ChainTarget, spec ChainSpec) [][2]float32 {
		e := New()
		_ = e.SetChain(Master, nil)
		_ = e.SetChain(target, spec)
		e.Play()
		return e.Render(SampleRate)
	}
	mute := ChainSpec{{Type: "saturation", Params: map[string]float64{"drive": 1}}}
	base := render(Drums, nil)
	if reflect.DeepEqual(base, render(Drums, mute)) {
		t.Fatal("drums chain had no effect")
	}
	// an empty pattern makes drum chains moot: the chain only sees its own instrument
	e := New()
	_ = e.SetChain(Master, nil)
	_ = e.SetChain(Bass, ChainSpec{{Type: "vinyl", Params: map[string]float64{"hiss": 1, "mix": 1}}})
	e.SetPattern(Pattern{})
	e.Play()
	if peak, _, _ := stats(e.Render(SampleRate)); peak < 1e-3 {
		t.Fatal("texture on an instrument chain should sound even with no notes")
	}
}

func TestDefaultMasterChainMatchesOriginalLoudness(t *testing.T) {
	e := New()
	out := e.RenderBars(4)
	peak, rms, finite := stats(out)
	if !finite {
		t.Fatal("non-finite")
	}
	pdb, rdb := 20*math.Log10(peak), 20*math.Log10(rms)
	// pre-refactor default song: peak -0.2 dB, RMS about -14.3 dB
	if math.Abs(pdb+0.2) > 1.0 || math.Abs(rdb+14.3) > 1.0 {
		t.Fatalf("default song peak %.2f dB, rms %.2f dB", pdb, rdb)
	}
}
