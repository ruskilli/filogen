package drums

import (
	"math"
	"testing"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
)

const dvBlock = 256

// renderVoice triggers v and renders secs seconds, returning the mono left channel.
func renderVoice(v DrumVoice, vel, semis, secs float64) []float32 {
	n := int(secs * dsp.SampleRate)
	out := make([][2]float32, n)
	v.Trigger(vel, semis)
	for pos := 0; pos < n; pos += dvBlock {
		v.Process(out[pos:min(pos+dvBlock, n)])
	}
	l := make([]float32, n)
	for i := range out {
		l[i] = out[i][0]
	}
	return l
}

func peak32(x []float32) float64 {
	var p float64
	for _, s := range x {
		p = math.Max(p, math.Abs(float64(s)))
	}
	return p
}

func newTestVoice(t *testing.T, typ string) DrumVoice {
	t.Helper()
	v, err := NewDrumVoice(typ)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func maxDecay(v DrumVoice) float64 {
	d := 0.0
	for _, p := range v.Params() {
		if p.Name == "decay" {
			d = p.Max
		}
	}
	return d
}

func TestDrumVoiceRegistry(t *testing.T) {
	want := []string{"clap", "crash", "openhat", "ride", "rim", "shaker", "splash", "tomhigh", "tomlow", "tommid"}
	got := DrumVoiceTypes()
	have := map[string]bool{}
	for _, g := range got {
		have[g] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("missing voice type %q", w)
		}
	}
	if _, err := NewDrumVoice("nope"); err == nil {
		t.Error("unknown type should error")
	}
}

func TestDrumVoicesBasics(t *testing.T) {
	for _, typ := range DrumVoiceTypes() {
		t.Run(typ, func(t *testing.T) {
			v := newTestVoice(t, typ)
			if v.Active() {
				t.Error("active before trigger")
			}
			names := map[string]bool{}
			for _, p := range v.Params() {
				if !(p.Min < p.Max) || p.Default < p.Min || p.Default > p.Max || p.Name == "" || names[p.Name] {
					t.Errorf("bad param spec %+v", p)
				}
				if p.Log && p.Min <= 0 {
					t.Errorf("log param %s needs Min > 0", p.Name)
				}
				names[p.Name] = true
				if v.Get(p.Name) != p.Default {
					t.Errorf("%s default %v != Get %v", p.Name, p.Default, v.Get(p.Name))
				}
				v.Set(p.Name, p.Max+1000)
				if v.Get(p.Name) != p.Max {
					t.Errorf("%s not clamped", p.Name)
				}
				v.Set(p.Name, p.Default)
			}
			if !names["level"] || !names["decay"] {
				t.Error("missing level/decay param")
			}
			v.Set("level", 1)

			x := renderVoice(v, 1, 0, 0.5)
			p := peak32(x)
			if p < 0.05 {
				t.Errorf("too quiet: peak %v", p)
			}
			if p > 1 {
				t.Errorf("peak %v > 1", p)
			}
			for _, s := range x {
				if s != s || math.IsInf(float64(s), 0) {
					t.Fatal("non-finite output")
				}
			}
		})
	}
}

func TestDrumVoicesDecayToSilence(t *testing.T) {
	for _, typ := range DrumVoiceTypes() {
		t.Run(typ, func(t *testing.T) {
			v := newTestVoice(t, typ)
			limit := 1.0
			if d := maxDecay(v); d > 0 {
				v.Set("decay", d)
				limit = d
			}
			limit = limit*1.3 + 0.3
			x := renderVoice(v, 1, 0, limit+0.5)
			if v.Active() {
				t.Fatalf("still active after %.2fs", limit+0.5)
			}
			tail := x[int(limit*dsp.SampleRate):]
			if p := peak32(tail); p > 0.01 {
				t.Errorf("tail not silent: %v", p)
			}
		})
	}
}

func TestDrumVoicesResetAndDeterminism(t *testing.T) {
	for _, typ := range DrumVoiceTypes() {
		t.Run(typ, func(t *testing.T) {
			a, b := newTestVoice(t, typ), newTestVoice(t, typ)
			xa := renderVoice(a, 0.8, 2, 0.4)
			xb := renderVoice(b, 0.8, 2, 0.4)
			for i := range xa {
				if xa[i] != xb[i] {
					t.Fatalf("instances differ at %d", i)
				}
			}
			a.Reset()
			if a.Active() {
				t.Error("active after Reset")
			}
			buf := make([][2]float32, 512)
			a.Process(buf)
			if peak32([]float32{buf[100][0], buf[511][0]}) != 0 {
				t.Error("Reset voice produced sound")
			}
			xr := renderVoice(a, 0.8, 2, 0.4)
			for i := range xa {
				if xa[i] != xr[i] {
					t.Fatalf("not reproducible after Reset at %d", i)
				}
			}
			if sd, ok := b.(fx.Seeder); ok {
				sd.SetSeed(12345)
				b.Reset()
				xs := renderVoice(b, 0.8, 2, 0.4)
				same := true
				for i := range xa {
					if xa[i] != xs[i] {
						same = false
						break
					}
				}
				if same && typ != "openhat" { // the open hat is purely oscillator based
					t.Error("seed has no effect")
				}
			}
		})
	}
}

func TestDrumVoicesNoAlloc(t *testing.T) {
	for _, typ := range DrumVoiceTypes() {
		t.Run(typ, func(t *testing.T) {
			v := newTestVoice(t, typ)
			v.Trigger(1, 0)
			buf := make([][2]float32, 512)
			if n := testing.AllocsPerRun(20, func() { v.Process(buf) }); n != 0 {
				t.Errorf("Process allocates: %v", n)
			}
		})
	}
}

// zeroCrossRate estimates the dominant frequency of a pure-ish tone.
func zeroCrossFreq(x []float32) float64 {
	var c int
	for i := 1; i < len(x); i++ {
		if (x[i-1] < 0) != (x[i] < 0) {
			c++
		}
	}
	return float64(c) / 2 * dsp.SampleRate / float64(len(x))
}

func TestTomPitchRisesWithNote(t *testing.T) {
	for _, typ := range []string{"tomlow", "tommid", "tomhigh"} {
		v := newTestVoice(t, typ)
		v.Set("bend", 0)
		v.Set("noise", 0)
		v.Set("decay", 1.5)
		lo := zeroCrossFreq(renderVoice(v, 1, 0, 0.3)[1000:12000])
		v.Reset()
		hi := zeroCrossFreq(renderVoice(v, 1, 12, 0.3)[1000:12000])
		if math.Abs(hi/lo-2) > 0.15 {
			t.Errorf("%s: octave up gave ratio %.2f (lo %.0f hi %.0f)", typ, hi/lo, lo, hi)
		}
		if want := v.Get("pitch"); math.Abs(lo-want)/want > 0.1 {
			t.Errorf("%s: pitch %.0f Hz, want ~%.0f", typ, lo, want)
		}
	}
	lo, mid, hi := newTestVoice(t, "tomlow"), newTestVoice(t, "tommid"), newTestVoice(t, "tomhigh")
	if !(lo.Get("pitch") < mid.Get("pitch") && mid.Get("pitch") < hi.Get("pitch")) {
		t.Error("tom defaults not ordered")
	}
}

func TestOpenHatChokeIsClickFree(t *testing.T) {
	v := newTestVoice(t, "openhat")
	v.Set("level", 1)
	maxStep := func(x []float32) float64 {
		var m float64
		for i := 1; i < len(x); i++ {
			m = math.Max(m, math.Abs(float64(x[i]-x[i-1])))
		}
		return m
	}
	pre := make([][2]float32, 4410)
	v.Trigger(1, 0)
	for pos := 0; pos < len(pre); pos += dvBlock {
		v.Process(pre[pos:min(pos+dvBlock, len(pre))])
	}
	var pre1 []float32
	for _, f := range pre[2000:] {
		pre1 = append(pre1, f[0])
	}
	if !v.Active() {
		t.Fatal("hat should still ring")
	}
	v.(Choker).Choke()
	post := make([][2]float32, 441) // 10 ms
	v.Process(post)
	if v.Active() {
		t.Error("still active 10 ms after Choke")
	}
	var post1 []float32
	post1 = append(post1, pre[len(pre)-1][0])
	for _, f := range post {
		post1 = append(post1, f[0])
	}
	if peak32(post1[len(post1)-100:]) != 0 {
		t.Error("not silent after choke")
	}
	if ms, base := maxStep(post1), maxStep(pre1); ms > base*1.05+1e-4 {
		t.Errorf("choke step %.4f exceeds normal signal step %.4f", ms, base)
	}
	if ms := maxStep(post1[len(post1)-100:]); ms > 0.1 {
		t.Errorf("tail step %v > 0.1", ms)
	}
	// A choke on an idle voice is harmless and a retrigger cancels it.
	v.(Choker).Choke()
	if x := renderVoice(v, 1, 0, 0.1); peak32(x) < 0.05 {
		t.Error("retrigger after choke is silent")
	}
}
