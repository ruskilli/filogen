# filogen

A small lo-fi background-music generator in Go: boom-bap drums, a resonant
bass synth, Pad/Keys chords and a tape/vinyl master chain, driven by a
16-step sequencer with swing.

* `engine/` pure-Go DSP (no cgo). Implements `io.Reader` (float32 LE stereo, 44.1 kHz).
* `cmd/filogen-render` headless renderer to WAV, MP3 or raw PCM (no cgo, no system libraries).
* `cmd/filogen` Fyne GUI with oto audio output.
* `ui/` the Fyne widgets (no OpenGL/ALSA needed to test it).

## Build requirements (GUI only)

Fyne needs a C compiler and OpenGL/X11 headers; oto needs ALSA. On Ubuntu:

    sudo apt install golang gcc libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev libasound2-dev

(Fyne's GLFW backend compiles both X11 and Wayland support, so it needs
`libwayland-dev` as well as the X11 headers; `libasound2-dev` is for oto.)
`go.mod` sets `toolchain go1.27.4`, so any Go 1.21+ install downloads the
right toolchain automatically.

## Run

    go run ./cmd/filogen                      # GUI
    go run ./cmd/filogen-render -bars 8 -bpm 80 -out demo.wav
    go run ./cmd/filogen-render -bars 8 -out demo.mp3   # format from extension
    go run ./cmd/filogen-render -song songs/twelve-eight.filo -bars 4 -out groove.wav   # a .filo song

Export formats (`export/`): `.wav` (16-bit stereo), `.mp3` (128 kbps CBR, no ID3 tags,
encoded by pure-Go [shine-mp3](https://github.com/braheezy/shine-mp3), LGPL-2) and
`.pcm`/`.raw` (headerless 16-bit signed little-endian stereo).

## Test

    CGO_ENABLED=0 go test ./engine/... ./ui/...
