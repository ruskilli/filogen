package engine

import "math"

const (
	satDrive = iota
	satMix
)

type saturation struct{ base }

func init() {
	RegisterEffect("saturation", func(float64) Effect {
		s := &saturation{}
		s.init("saturation", Processor,
			ParamSpec{Name: "drive", Label: "Drive", Min: 0, Max: 1, Default: 0.3},
			mixSpec(1))
		return s
	})
}

func (s *saturation) Reset() {}

func (s *saturation) Process(buf [][2]float32) {
	mix := s.v(satMix)
	drive := 0.01 + 4*s.v(satDrive)
	norm := 1 / math.Tanh(drive)
	for i := range buf {
		for c := 0; c < 2; c++ {
			x := float64(buf[i][c])
			buf[i][c] = mixInto(x, math.Tanh(x*drive)*norm, mix)
		}
	}
}
