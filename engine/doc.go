// Package engine is the pure-Go core of filogen, a small lo-fi
// background-music generator.
//
// It contains the Engine, a tracker song model (Song, TrackPattern, Cell and
// the .filo file format) with a row sequencer, playback with the legacy
// kick/snare/hat, the chord layer, mute/solo, fades, the metronome, metering
// and the grid view. It has no cgo or third-party dependencies, so it builds
// and tests with CGO_ENABLED=0. The Engine type implements io.Reader
// producing interleaved little-endian float32 stereo frames at SampleRate,
// which is what oto's FormatFloat32LE expects.
//
// # Layout
//
// The sound building blocks live in subpackages. They never import engine;
// engine imports them and re-exports their public names in api.go, so
// programs only need this package.
//
//	engine/dsp                 oscillators, ADSR, SVF filter, noise, FFT, delay lines, math helpers
//	engine/param               ParamSpec and the atomic parameter storage
//	engine/fx                  Effect, registry, chains and chain presets
//	engine/fx/processors       effects that transform the signal (tape, reverb, eq, ...)
//	engine/fx/textures         effects that generate sound (vinyl, rain, wind, stream)
//	engine/instruments/drums   drum voices (clap, cymbals, toms, rim, shaker)
//	engine/instruments/tones   tone generators (pad, keys, piano, guitar, mallets, ...)
//	engine/instruments/bass    the bass synth and its glide
//
// Effects, tones and drum voices register themselves in init functions;
// register.go links every such package, so the registries are never empty.
package engine
