package tones

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
)

// Organ: Hammond-style additive drawbars with key click, percussion and a
// cheap rotary speaker.
//
// The nine drawbars (0..8, 3 dB per step as on the real instrument) are the
// 16', 5 1/3', 8', 4', 2 2/3', 2', 1 3/5', 1 1/3' and 1' footages. All are
// integer multiples of half the played frequency, so one phase and a
// Chebyshev recurrence give every partial for the cost of two trig calls.
// The rotary (ProcessBus, shared by all voices) is a pair of modulated delays
// plus amplitude modulation, 90 degrees apart between the channels; the
// speed ramps between slow and fast with inertia.
const (
	orgDB16 = iota
	orgDB513
	orgDB8
	orgDB4
	orgDB223
	orgDB2
	orgDB135
	orgDB113
	orgDB1
	orgClick
	orgPerc
	orgPerc3
	orgPercDecay
	orgAttack
	orgRelease
	orgSpeed
	orgDepth
)

// drawbarMult are the drawbar frequency ratios in units of half the note frequency.
var drawbarMult = [9]int{1, 3, 2, 4, 6, 8, 10, 12, 16}

const (
	orgVoiceGain = 0.10
	orgMaxHarm   = 16
	rotDelayLen  = 128
	rotSlowHz    = 0.8
	rotFastHz    = 6.6
)

type organGen struct {
	base
	rotPhase  float64
	rotHz     float64
	delay     [2][rotDelayLen]float32
	wr        int
	cachedKey [9]float64
	amps      [9]float64
	norm      float64
	seed      toneSeed
}

func init() {
	RegisterTone("organ", func(sr float64) ToneGen {
		g := &organGen{rotHz: rotSlowHz}
		bars := []struct {
			name, label string
			def         float64
		}{
			{"db16", "16'", 8}, {"db513", "5 1/3'", 3}, {"db8", "8'", 8}, {"db4", "4'", 6}, {"db223", "2 2/3'", 0},
			{"db2", "2'", 4}, {"db135", "1 3/5'", 0}, {"db113", "1 1/3'", 0}, {"db1", "1'", 2},
		}
		var specs []param.ParamSpec
		for _, b := range bars {
			specs = append(specs, param.ParamSpec{Name: b.name, Label: b.label, Min: 0, Max: 8, Default: b.def})
		}
		specs = append(specs,
			param.ParamSpec{Name: "click", Label: "Key click", Min: 0, Max: 1, Default: 0.3},
			param.ParamSpec{Name: "perc", Label: "Percussion", Min: 0, Max: 1, Default: 0},
			param.ParamSpec{Name: "perc3", Label: "Perc 3rd (0 = 2nd)", Min: 0, Max: 1, Default: 1},
			param.ParamSpec{Name: "percdecay", Label: "Perc decay", Min: 0.05, Max: 1, Default: 0.25, Unit: "s", Log: true},
			param.ParamSpec{Name: "attack", Label: "Attack", Min: 0.001, Max: 1, Default: 0.004, Unit: "s", Log: true},
			param.ParamSpec{Name: "release", Label: "Release", Min: 0.01, Max: 2, Default: 0.07, Unit: "s", Log: true},
			param.ParamSpec{Name: "speed", Label: "Rotary speed (slow-fast)", Min: 0, Max: 1, Default: 0},
			param.ParamSpec{Name: "depth", Label: "Rotary depth", Min: 0, Max: 1, Default: 0.5})
		g.init("organ", specs...)
		return g
	})
}

func (g *organGen) NewVoice() ToneVoice   { return &organVoice{g: g, seed: g.seed.next()} }
func (g *organGen) Voicing() VoicingStyle { return KeyboardVoicing(6) }
func (g *organGen) LayerDefaults() LayerDefaults {
	return LayerDefaults{Cutoff: 7000, Level: 0.5}
}

// drawbars returns the linear drawbar amplitudes and the loudness
// normalisation; it recomputes only when a drawbar moved.
func (g *organGen) drawbars() (*[9]float64, float64) {
	var key [9]float64
	for i := range key {
		key[i] = g.v(orgDB16 + i)
	}
	if key != g.cachedKey || g.norm == 0 {
		var e float64
		for i, l := range key {
			a := 0.0
			if l >= 0.05 {
				a = math.Pow(10, (l-8)*3/20)
			}
			g.amps[i] = a
			e += a * a
		}
		g.norm = 1 / math.Max(1, math.Sqrt(e))
		g.cachedKey = key
	}
	return &g.amps, g.norm
}

// ProcessBus is the rotary speaker.
func (g *organGen) ProcessBus(buf [][2]float32) {
	depth := g.v(orgDepth)
	if depth < 1e-3 {
		for i := range buf {
			g.delay[0][g.wr] = buf[i][0]
			g.delay[1][g.wr] = buf[i][1]
			g.wr = (g.wr + 1) % rotDelayLen
		}
		return
	}
	target := rotSlowHz + g.v(orgSpeed)*(rotFastHz-rotSlowHz)
	const inertia = 1.0 / (1.2 * dsp.SampleRate)
	const dMax = 18.0 // samples of Doppler delay swing at depth 1
	for i := range buf {
		g.rotHz += (target - g.rotHz) * inertia * 3
		g.rotPhase = dsp.Wrap(g.rotPhase + g.rotHz/dsp.SampleRate)
		g.delay[0][g.wr] = buf[i][0]
		g.delay[1][g.wr] = buf[i][1]
		for c := 0; c < 2; c++ {
			s, co := math.Sincos(2*math.Pi*g.rotPhase + float64(c)*math.Pi/2)
			d := dMax*depth*(0.5+0.5*s) + 1
			fi := math.Floor(d)
			fr := float32(d - fi)
			p0 := (g.wr - int(fi) + 2*rotDelayLen) % rotDelayLen
			p1 := (p0 - 1 + rotDelayLen) % rotDelayLen
			x := g.delay[c][p0]*(1-fr) + g.delay[c][p1]*fr
			amp := 1 - 0.3*depth*(0.5+0.5*co)
			buf[i][c] = x * float32(amp)
		}
		g.wr = (g.wr + 1) % rotDelayLen
	}
}

type organVoice struct {
	g        *organGen
	seed     uint64
	noise    dsp.Noise
	freq, ph float64
	env      dsp.ADSR
	cache    adsrCache
	percEnv  float64
	clickEnv float64
	clickLP  float64
	clickAmp float64
	percAmp  float64
	percMul  int
	percCo   float64
}

func (v *organVoice) NoteOn(midi, _ float64) {
	g := v.g
	v.freq = dsp.MidiToFreq(midi)
	v.noise = dsp.NewNoise(v.seed)
	v.seed = v.seed*6364136223846793005 + 1442695040888963407
	v.env.SetCoefs(v.cache.get(g.v(orgAttack), 0.1, 1, g.v(orgRelease)))
	v.env.NoteOn()
	v.clickAmp = g.v(orgClick)
	v.clickEnv = 1
	v.percAmp = g.v(orgPerc)
	v.percMul = 4
	if g.v(orgPerc3) >= 0.5 {
		v.percMul = 6
	}
	v.percCo = dsp.DecayCoef(g.v(orgPercDecay))
	v.percEnv = 1
}

func (v *organVoice) NoteOff() {
	if v.env.Active() {
		v.env.NoteOff()
	}
}
func (v *organVoice) SetPitch(midi float64) { v.freq = dsp.MidiToFreq(midi) }
func (v *organVoice) Active() bool          { return v.env.Active() }
func (v *organVoice) Reset()                { *v = organVoice{g: v.g, seed: v.seed, cache: v.cache} }

var orgClickCoef = dsp.DecayCoef(0.006)

func (v *organVoice) Process(buf [][2]float32) {
	g := v.g
	amps, norm := g.drawbars()
	v.env.SetCoefs(v.cache.get(g.v(orgAttack), 0.1, 1, g.v(orgRelease)))
	half := v.freq / 2 // phase step unit: partial k of the table is k*half
	for i := range buf {
		amp := v.env.Next()
		if !v.env.Active() {
			return
		}
		th := 2 * math.Pi * v.ph
		s1, c1 := math.Sincos(th)
		// sinK[k] = sin(k*th) by recurrence
		var sinK [orgMaxHarm + 1]float64
		sinK[1] = s1
		sinK[0] = 0
		for k := 2; k <= orgMaxHarm; k++ {
			sinK[k] = 2*c1*sinK[k-1] - sinK[k-2]
		}
		var s float64
		for d, a := range amps {
			m := drawbarMult[d]
			if a == 0 || float64(m)*half > 0.45*dsp.SampleRate {
				continue
			}
			s += a * sinK[m]
		}
		if v.percAmp > 0 && float64(v.percMul)*half <= 0.45*dsp.SampleRate {
			s += v.percAmp * 1.2 * v.percEnv * sinK[v.percMul]
			v.percEnv *= v.percCo
		}
		s *= norm
		if v.clickEnv > 1e-3 {
			x := v.noise.Next()
			v.clickLP += 0.7 * (x - v.clickLP)
			s += (x - v.clickLP) * v.clickEnv * v.clickAmp * 0.5
			v.clickEnv *= orgClickCoef
		}
		v.ph = dsp.Wrap(v.ph + half/dsp.SampleRate)
		o := float32(s * amp * orgVoiceGain)
		buf[i][0] += o
		buf[i][1] += o
	}
}
