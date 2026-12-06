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

## Install as a desktop app

    scripts/install-desktop.sh      # builds ~/.local/bin/filogen, installs icons + launcher
    scripts/uninstall-desktop.sh    # removes them again

No sudo: everything goes under `~/.local`. Log out and in (or restart the
dock) if the icon does not show up at once. The icon (a cassette) is drawn by
`go run ./cmd/filogen-icon` from the design in `assets/icon.svg`.

* **Taskbar grouping.** On X11 GLFW sets `WM_CLASS` to the window title
  (`filogen`), which the launcher's `StartupWMClass=filogen` matches. On Wayland
  the `app_id` is the Fyne app ID `io.github.ruskilli.filogen`, which matches the
  launcher's file name. Both only link the window to the launcher when the
  launcher is installed; under `go run` the process is a temporary binary, but
  the window class is the same, so grouping still works once installed.
  The window title must stay `filogen`.
* **Tray.** A tray icon offers Play/Stop, Show filogen and Quit. On GNOME it needs
  the AppIndicator/StatusNotifier extension
  (`sudo apt install gnome-shell-extension-appindicator`, or on Ubuntu enable
  "Ubuntu AppIndicators" in the Extensions app, then log out and in).
  If no tray host is running, filogen just skips the tray icon.
  Closing the window quits the app; it does not hide to the tray, because on
  desktops without a tray the hidden window could not be brought back.
* `fyne package -os linux` also works (see `FyneApp.toml`).

## Test

    CGO_ENABLED=0 go test ./engine/... ./ui/...
