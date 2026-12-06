// Package engine is the pure-Go DSP core of filogen, a small lo-fi
// background-music generator.
//
// It contains oscillators, envelopes, filters, a drum machine, a bass synth,
// a chord instrument, a tracker song model (Song, TrackPattern, Cell and the
// .filo file format) with a row sequencer, and per-instrument and master
// effect chains. It has
// no cgo or third-party dependencies, so it builds and tests with CGO_ENABLED=0.
// The Engine type implements io.Reader producing interleaved little-endian
// float32 stereo frames at SampleRate, which is what oto's FormatFloat32LE
// expects.
package engine
