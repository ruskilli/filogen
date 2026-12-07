package textures

import (
	"math"

	"github.com/ruskilli/filogen/engine/dsp"
	"github.com/ruskilli/filogen/engine/fx"
	"github.com/ruskilli/filogen/engine/param"
)

const (
	streamFlow = iota
	streamSize
	streamBabble
	streamBed
	streamDistance
	streamMix
)

const (
	streamVoices  = 28
	streamBursts  = 2  // bubble bursts that can be running at once
	streamControl = 32 // samples between bed filter updates
)

// streamBubble is one rising-pitch sine blip with an exponential decay.
type streamBubble struct {
	active bool
	phase  float64
	freq   float64 // base frequency in Hz
	rise   float64 // fractional pitch rise per second
	t      float64 // age in seconds
	env    float64
	decay  float64
	amp    float64
	panL   float64
	panR   float64
}

// streamBurst is a short run of bubbles spaced a few milliseconds apart.
type streamBurst struct {
	left      int // bubbles still to spawn
	countdown int // samples until the next one
}

// stream is a stereo texture: a babbling brook made of a pool of Minnaert-style
// bubbles (sines whose pitch rises while the level decays) that arrive in
// small random bursts, over a gentle band-passed noise bed whose centre and
// level wander slowly. A low-pass and level drop push it into the distance.
type stream struct {
	base
	sr      float64
	noise   dsp.Noise
	seed    uint64
	bubbles [streamVoices]streamBubble
	bursts  [streamBursts]streamBurst
	bed     [2]dsp.SVF
	far     [2]dsp.SVF
	lfo     [3]gustLFO // 0 common, 1 left, 2 right
	count   int
	gain    [2]float64
	target  [2]float64
	spawned uint64 // bubbles started since the last Reset
}

func init() {
	fx.RegisterEffect("stream", func(sr float64) fx.Effect {
		s := &stream{sr: sr, noise: dsp.NewNoise(0x57e4), seed: 0x57e4}
		s.init("stream", fx.Texture,
			param.ParamSpec{Name: "flow", Label: "Flow", Min: 0, Max: 1, Default: 0.5},
			param.ParamSpec{Name: "size", Label: "Bubble size", Min: 0, Max: 1, Default: 0.4},
			param.ParamSpec{Name: "babble", Label: "Babble", Min: 0, Max: 1, Default: 0.6},
			param.ParamSpec{Name: "bed", Label: "Water bed", Min: 0, Max: 1, Default: 0.4},
			param.ParamSpec{Name: "distance", Label: "Distance", Min: 0, Max: 1, Default: 0.3},
			fx.MixSpec(0.5))
		return s
	})
}

// SetSeed reseeds the noise source.
func (s *stream) SetSeed(seed uint64) { s.seed, s.noise = seed, dsp.NewNoise(seed) }

func (s *stream) Reset() {
	s.noise = dsp.NewNoise(s.seed)
	for c := range s.bed {
		s.bed[c].Reset()
		s.far[c].Reset()
	}
	s.bubbles = [streamVoices]streamBubble{}
	s.bursts = [streamBursts]streamBurst{}
	s.lfo = [3]gustLFO{}
	s.count = 0
	s.gain, s.target = [2]float64{}, [2]float64{}
	s.spawned = 0
}

func (s *stream) trigger(size float64) {
	for i := range s.bubbles {
		b := &s.bubbles[i]
		if b.active {
			continue
		}
		lo := 1500 * math.Pow(400.0/1500, size)
		hi := 4000 * math.Pow(1200.0/4000, size)
		b.freq = lo * math.Pow(hi/lo, s.noise.Next01())
		b.rise = (2 + 4*s.noise.Next01()) * (1 + 0.5*size)
		b.phase, b.t, b.env = 0, 0, 1
		tau := (0.005 + 0.02*s.noise.Next01()) * (1 + size)
		b.decay = math.Exp(-1 / (tau * s.sr))
		b.amp = (0.3 + 0.7*s.noise.Next01()) * (0.6 + 0.4*size)
		p := s.noise.Next01() * math.Pi / 2
		b.panL, b.panR = math.Cos(p), math.Sin(p)
		b.active = true
		s.spawned++
		return
	}
}

// advanceBursts starts new bursts at a Poisson rate and spawns bubbles from
// the running ones.
func (s *stream) advanceBursts(burstProb, size float64) {
	for k := range s.bursts {
		b := &s.bursts[k]
		if b.left > 0 {
			if b.countdown--; b.countdown <= 0 {
				s.trigger(size)
				b.left--
				b.countdown = int((0.003 + 0.022*s.noise.Next01()) * s.sr)
			}
		} else if s.noise.Next01() < burstProb {
			b.left = 3 + int(s.noise.Next01()*9)
			b.countdown = 1
		}
	}
}

func (s *stream) Process(buf [][2]float32) {
	mix := s.v(streamMix)
	if mix <= 0 {
		return
	}
	flow, size := s.v(streamFlow), s.v(streamSize)
	babble, bed, dist := s.v(streamBabble), s.v(streamBed), s.v(streamDistance)

	burstProb := (1 + 10*flow*flow + 4*flow) / s.sr / streamBursts
	bubbleGain := 0.9 * babble
	bedGain := 0.7 * bed
	level := 1.33 * (1 - 0.5*dist)
	cut := 16000 * math.Pow(500.0/16000, dist)
	for c := range s.far {
		s.far[c].SetAt(cut, 0, s.sr)
	}
	twoPiOverSR := 2 * math.Pi / s.sr
	invSR := 1 / s.sr

	for i := range buf {
		if s.count--; s.count <= 0 {
			s.count = streamControl
			common := s.lfo[0].next(&s.noise, s.sr)
			for c := 0; c < 2; c++ {
				g := 0.6*common + 0.4*s.lfo[c+1].next(&s.noise, s.sr)
				s.bed[c].SetAt(1100*math.Exp2(1.2*g), 0.5, s.sr)
				s.target[c] = 0.6 + 0.4*dsp.Clamp(g*1.5, -1, 1)
			}
		}
		s.advanceBursts(burstProb, size)

		var o [2]float64
		for c := 0; c < 2; c++ {
			s.gain[c] += (s.target[c] - s.gain[c]) * 0.002
			_, y, _ := s.bed[c].Process(s.noise.Next())
			o[c] = y * s.gain[c] * bedGain
		}
		var bl, br float64
		for k := range s.bubbles {
			b := &s.bubbles[k]
			if !b.active {
				continue
			}
			v := math.Sin(b.phase) * b.env * b.amp
			bl += v * b.panL
			br += v * b.panR
			b.phase += twoPiOverSR * b.freq * (1 + b.rise*b.t)
			b.t += invSR
			b.env *= b.decay
			if b.env < 1e-3 {
				b.active = false
			}
		}
		o[0] += math.Tanh(bl*bubbleGain) * 0.8
		o[1] += math.Tanh(br*bubbleGain) * 0.8
		for c := 0; c < 2; c++ {
			y, _, _ := s.far[c].Process(o[c])
			buf[i][c] += float32(y * level * mix)
		}
	}
}
