package engine

const (
	toneCutoff = iota
	toneHigh
	toneMix
)

// tone is a 2-pole low-pass with an optional 2-pole high-pass.
type tone struct {
	base
	sr     float64
	lp, hp [2]SVF
}

func init() {
	RegisterEffect("tone", func(sr float64) Effect {
		t := &tone{sr: sr}
		t.init("tone", Processor,
			ParamSpec{Name: "cutoff", Label: "Low-pass", Min: 200, Max: 20000, Default: 4000, Unit: "Hz", Log: true},
			ParamSpec{Name: "highpass", Label: "High-pass", Min: 20, Max: 2000, Default: 20, Unit: "Hz", Log: true},
			mixSpec(1))
		return t
	})
}

func (t *tone) Reset() {
	for c := range t.lp {
		t.lp[c].Reset()
		t.hp[c].Reset()
	}
}

func (t *tone) Process(buf [][2]float32) {
	mix := t.v(toneMix)
	cut, hi := t.v(toneCutoff), t.v(toneHigh)
	useHP := hi > 25
	for c := range t.lp {
		t.lp[c].SetAt(cut, 0, t.sr)
		t.hp[c].SetAt(hi, 0, t.sr)
	}
	for i := range buf {
		for c := 0; c < 2; c++ {
			x := float64(buf[i][c])
			y, _, _ := t.lp[c].Process(x)
			if useHP {
				_, _, y = t.hp[c].Process(y)
			}
			buf[i][c] = mixInto(x, y, mix)
		}
	}
}
