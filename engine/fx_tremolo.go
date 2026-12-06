package engine

import "math"

const (
	treRate = iota
	treDepth
	treShape
	treStereo
	treMix
)

// tremSquareK sets how sharp the square edges are (tanh slope).
const tremSquareK = 8.0

var tremSquareNorm = 1 / math.Tanh(tremSquareK)

// tremolo modulates amplitude with an LFO that blends from a sine to a
// soft-edged square (shape). Gain runs from 1 down to 1-depth. Stereo offsets
// the right LFO by up to half a cycle: at 1 the channels alternate (auto-pan).
type tremolo struct {
	base
	sr    float64
	phase float64
}

func init() {
	RegisterEffect("tremolo", func(sr float64) Effect {
		t := &tremolo{sr: sr}
		t.init("tremolo", Processor,
			ParamSpec{Name: "rate", Label: "Rate", Min: 0.5, Max: 15, Default: 4, Unit: "Hz", Log: true},
			ParamSpec{Name: "depth", Label: "Depth", Min: 0, Max: 1, Default: 0.5},
			ParamSpec{Name: "shape", Label: "Shape (sine to square)", Min: 0, Max: 1, Default: 0},
			ParamSpec{Name: "stereo", Label: "Stereo (auto-pan)", Min: 0, Max: 1, Default: 0},
			mixSpec(1))
		return t
	})
}

func (t *tremolo) Reset() { t.phase = 0 }

func (t *tremolo) Process(buf [][2]float32) {
	mix := t.v(treMix)
	inc := t.v(treRate) / t.sr
	depth := t.v(treDepth)
	shape := t.v(treShape)
	rightLead := 0.5 * t.v(treStereo)

	for i := range buf {
		t.phase += inc
		t.phase -= math.Floor(t.phase)
		for ch := 0; ch < 2; ch++ {
			ph := t.phase
			if ch == 1 {
				ph += rightLead
			}
			s := lfoSin(ph)
			l := s + shape*(math.Tanh(tremSquareK*s)*tremSquareNorm-s)
			gain := 1 - depth*0.5*(1-l)
			x := float64(buf[i][ch])
			buf[i][ch] = mixInto(x, x*gain, mix)
		}
	}
}
