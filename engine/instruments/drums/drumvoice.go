// Package drums holds the percussion voices that are selectable as tracker
// instrument types: the DrumVoice interface and registry, and the clap,
// cymbals (openhat, crash, splash, ride) and percussion (toms, rim, shaker)
// voices. The legacy kick, snare and hat stay in package engine because they
// are tied to its Params.
package drums

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/param"
)

// DrumVoice is one self-contained percussion synth voice, suitable as a
// tracker instrument type. A voice is monophonic: Trigger retriggers it.
// Set and Get may be called from any goroutine while Process runs on the
// audio goroutine; Process picks parameters up at the start of each block.
// Process adds into buf (it does not overwrite) and must not allocate.
type DrumVoice interface {
	// Trigger starts a hit. velocity is in [0,1]; pitchSemis is the tracker
	// note relative to the reference note (C-4 = 0) and retunes the voice.
	Trigger(velocity float64, pitchSemis float64)
	// Process adds the voice's output into buf.
	Process(buf [][2]float32)
	// Active reports whether the voice still produces audible output.
	Active() bool
	// Reset silences the voice and restores its noise seed.
	Reset()
	Params() []param.ParamSpec
	Set(name string, v float64)
	Get(name string) float64
}

// Choker is implemented by voices that a closed hat (or similar) can cut.
type Choker interface {
	// Choke fades the voice out within a few milliseconds, without a click.
	Choke()
}

var (
	drumVoiceMu    sync.RWMutex
	drumVoiceTypes = map[string]func(sampleRate float64) DrumVoice{}
)

// RegisterDrumVoice makes a drum voice type available to NewDrumVoice.
func RegisterDrumVoice(typ string, ctor func(sampleRate float64) DrumVoice) {
	drumVoiceMu.Lock()
	defer drumVoiceMu.Unlock()
	drumVoiceTypes[typ] = ctor
}

// NewDrumVoice builds a fresh instance of a registered drum voice type.
func NewDrumVoice(typ string) (DrumVoice, error) {
	drumVoiceMu.RLock()
	ctor, ok := drumVoiceTypes[typ]
	drumVoiceMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("engine: unknown drum voice %q", typ)
	}
	return ctor(dsp.SampleRate), nil
}

// IsDrumVoiceType reports whether typ is a registered drum voice type.
func IsDrumVoiceType(typ string) bool {
	drumVoiceMu.RLock()
	defer drumVoiceMu.RUnlock()
	_, ok := drumVoiceTypes[typ]
	return ok
}

// DrumVoiceTypes lists the registered drum voice types, sorted.
func DrumVoiceTypes() []string {
	drumVoiceMu.RLock()
	defer drumVoiceMu.RUnlock()
	out := make([]string, 0, len(drumVoiceTypes))
	for k := range drumVoiceTypes {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// dvBase implements the parameter plumbing, noise source and pitch handling
// shared by the drum voices. Embed it and call init in the constructor.
type dvBase struct {
	sr     float64
	specs  []param.ParamSpec
	idx    map[string]int
	vals   []atomic.Uint64
	noise  dsp.Noise
	seed   uint64
	active bool
	vel    float64
	ratio  float64 // pitch ratio from the tracker note
}

func (b *dvBase) init(typ string, sr float64, specs ...param.ParamSpec) {
	b.sr = sr
	b.specs = specs
	b.idx = make(map[string]int, len(specs))
	b.vals = make([]atomic.Uint64, len(specs))
	for i, s := range specs {
		b.idx[s.Name] = i
		b.vals[i].Store(math.Float64bits(s.Default))
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(typ))
	b.SetSeed(h.Sum64())
	b.ratio = 1
}

// SetSeed reseeds the voice's noise source (implements Seeder).
func (b *dvBase) SetSeed(seed uint64) {
	b.seed = seed
	b.noise = dsp.NewNoise(seed)
}

// Params returns a copy of the parameter specs.
func (b *dvBase) Params() []param.ParamSpec { return append([]param.ParamSpec(nil), b.specs...) }

// Set stores a parameter value, clamped to its range. Unknown names are ignored.
func (b *dvBase) Set(name string, v float64) {
	if i, ok := b.idx[name]; ok {
		s := b.specs[i]
		b.vals[i].Store(math.Float64bits(dsp.Clamp(v, s.Min, s.Max)))
	}
}

// Get returns a parameter value, or 0 for an unknown name.
func (b *dvBase) Get(name string) float64 {
	if i, ok := b.idx[name]; ok {
		return b.v(i)
	}
	return 0
}

func (b *dvBase) v(i int) float64 { return math.Float64frombits(b.vals[i].Load()) }

// Active reports whether the voice is still sounding.
func (b *dvBase) Active() bool { return b.active }

// begin records velocity and pitch for a new hit.
func (b *dvBase) begin(velocity, semis float64) {
	b.vel = dsp.Clamp(velocity, 0, 1)
	b.ratio = math.Exp2(dsp.Clamp(semis, -48, 48) / 12)
	b.active = true
}

// resetBase silences the voice and restores the noise seed.
func (b *dvBase) resetBase() {
	b.active = false
	b.noise = dsp.NewNoise(b.seed)
}

// pspec builds a ParamSpec with the common fields.
func pspec(name, label string, lo, hi, def float64, unit string, log bool) param.ParamSpec {
	return param.ParamSpec{Name: name, Label: label, Min: lo, Max: hi, Default: def, Unit: unit, Log: log}
}

func levelSpec() param.ParamSpec { return pspec("level", "Level", 0, 1, 0.8, "", false) }

// dvEnv is an optional linear attack followed by an exponential decay whose
// time is the time to fall by 60 dB.
type dvEnv struct {
	lvl, coef, inc float64
	rising         bool
}

func dvCoef(t60, sr float64) float64 {
	return math.Exp(-6.9078 / (math.Max(t60, 1e-4) * sr))
}

func (e *dvEnv) start(attack, t60, sr float64) {
	e.coef = dvCoef(t60, sr)
	if attack < 2e-4 {
		e.lvl, e.rising = 1, false
		return
	}
	e.lvl, e.rising, e.inc = 0, true, 1/(attack*sr)
}

// setDecay changes the decay time of a running envelope.
func (e *dvEnv) setDecay(t60, sr float64) { e.coef = dvCoef(t60, sr) }

func (e *dvEnv) next() float64 {
	if e.rising {
		e.lvl += e.inc
		if e.lvl >= 1 {
			e.lvl, e.rising = 1, false
		}
		return e.lvl
	}
	v := e.lvl
	e.lvl *= e.coef
	return v
}

func (e *dvEnv) alive() bool { return e.rising || e.lvl > 1e-3 }

func (e *dvEnv) kill() { e.lvl, e.rising = 0, false }

// softLimit passes values below 0.7 untouched and compresses the rest so the
// result never reaches 1.
func softLimit(x float64) float64 {
	a := math.Abs(x)
	if a < 0.7 {
		return x
	}
	y := 0.7 + 0.3*math.Tanh((a-0.7)/0.3)
	if x < 0 {
		return -y
	}
	return y
}

// metalSource is the 808 hi-hat oscillator bank: six detuned square waves.
type metalSource struct {
	phase [6]float64
	inc   [6]float64
}

var metalFreqs = [6]float64{205.3, 304.4, 369.6, 522.7, 540, 800}

// setFreq tunes the bank; scale multiplies the 808 base frequencies.
func (m *metalSource) setFreq(scale, sr float64) {
	for i, f := range metalFreqs {
		m.inc[i] = math.Min(f*scale/sr, 0.45)
	}
}

func (m *metalSource) reset() { m.phase = [6]float64{} }

// next returns the soft-saturated sum, roughly within [-1, 1].
func (m *metalSource) next() float64 {
	var sum float64
	for i := range m.phase {
		p := m.phase[i] + m.inc[i]
		if p >= 1 {
			p--
		}
		m.phase[i] = p
		s := 1.0
		if p >= 0.5 {
			s = -1
		}
		s += dsp.PolyBLEP(p, m.inc[i])
		q := p + 0.5
		if q >= 1 {
			q--
		}
		s -= dsp.PolyBLEP(q, m.inc[i])
		sum += s
	}
	return math.Tanh(sum * 0.3)
}

// addMono adds a mono sample to both channels of frame f.
func addMono(f *[2]float32, s float64) {
	f[0] += float32(s)
	f[1] += float32(s)
}
