package engine

// Noise is a fast xorshift white-noise generator. The zero value is not
// usable; construct with NewNoise.
type Noise struct {
	state uint64
}

// NewNoise returns a generator seeded with seed (zero is replaced).
func NewNoise(seed uint64) Noise {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return Noise{state: seed}
}

func (n *Noise) next64() uint64 {
	x := n.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	n.state = x
	return x
}

// Next returns white noise in [-1, 1).
func (n *Noise) Next() float64 {
	return float64(int64(n.next64())>>11) / (1 << 52)
}

// Next01 returns a uniform value in [0, 1).
func (n *Noise) Next01() float64 {
	return float64(n.next64()>>11) / (1 << 53)
}
