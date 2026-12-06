package engine

import (
	"fmt"
	"math"
)

// Waveform selects an oscillator shape.
type Waveform int

// Available oscillator shapes.
const (
	Sine Waveform = iota
	Saw
	Square
	Triangle
)

// Waveforms lists every waveform in display order.
func Waveforms() []Waveform { return []Waveform{Sine, Saw, Square, Triangle} }

// String returns the waveform name.
func (w Waveform) String() string {
	switch w {
	case Sine:
		return "Sine"
	case Saw:
		return "Saw"
	case Square:
		return "Square"
	case Triangle:
		return "Triangle"
	}
	return fmt.Sprintf("Waveform(%d)", int(w))
}

// ParseWaveform maps a name from String back to a Waveform.
func ParseWaveform(name string) (Waveform, bool) {
	for _, w := range Waveforms() {
		if w.String() == name {
			return w, true
		}
	}
	return Sine, false
}

// polyBLEP is the polynomial band-limited step correction for a
// discontinuity at phase 0, with phase t in [0,1) and increment dt.
func polyBLEP(t, dt float64) float64 {
	if t < dt {
		t /= dt
		return t + t - t*t - 1
	}
	if t > 1-dt {
		t = (t - 1) / dt
		return t*t + t + t + 1
	}
	return 0
}

// oscSample evaluates waveform w at phase (in [0,1)) with phase increment dt.
func oscSample(w Waveform, phase, dt float64) float64 {
	switch w {
	case Saw:
		return 2*phase - 1 - polyBLEP(phase, dt)
	case Square:
		v := -1.0
		if phase < 0.5 {
			v = 1
		}
		p2 := phase + 0.5
		if p2 >= 1 {
			p2--
		}
		return v + polyBLEP(phase, dt) - polyBLEP(p2, dt)
	case Triangle:
		return 4*math.Abs(phase-0.5) - 1
	default:
		return math.Sin(2 * math.Pi * phase)
	}
}

// Oscillator is a free-running oscillator with phase accumulator.
// The zero value is ready to use.
type Oscillator struct {
	phase float64
}

// Next returns the next sample of waveform w at freq Hz.
func (o *Oscillator) Next(w Waveform, freq float64) float64 {
	dt := clamp(freq/SampleRate, 0, 0.49)
	s := oscSample(w, o.phase, dt)
	o.phase += dt
	if o.phase >= 1 {
		o.phase--
	}
	return s
}
