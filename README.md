![filogen logo](assets/icons/hicolor/512x512/apps/io.github.ruskilli.filogen.png)

# filogen

A small lo-fi background-music generator in Go: boom-bap drums, a resonant
bass synth, Pad/Keys chords and a tape/vinyl master chain, driven by a
16-step sequencer with swing.

* `engine/` pure-Go core (no cgo): the `Engine` (implements `io.Reader`, float32 LE stereo, 44.1 kHz), song model, `.filo` format, playback, analysis. Its sound building blocks are subpackages:
  * `engine/dsp` oscillators, ADSR, filter, noise, FFT, delay lines
  * `engine/param` parameter specs and atomic parameter storage
  * `engine/fx` the `Effect` interface, registry, chains and chain presets; `engine/fx/processors` (tape, reverb, eq, ...) and `engine/fx/textures` (vinyl, rain, wind, stream) hold the effects
  * `engine/instruments/drums`, `engine/instruments/tones`, `engine/instruments/bass` the drum voices, tone generators and bass synth
* `cmd/filogen-render` headless renderer to WAV, MP3 or raw PCM (no cgo, no system libraries).
* `cmd/filogen` Fyne GUI with oto audio output.
* `ui/` the Fyne screens: step grid, transport, visuals, FX and instrument windows, menus and song files (no OpenGL/ALSA needed to test it).
  * `ui/widgets` the reusable, engine-free building blocks: the rotary `Knob`, the lit `MSButton`, the `BarChip`, slider `Control` rows and the focus-releasing `Button`/`Check`/`Slider`/`Select`/`ChordEntry` wrappers that keep Space toggling play (see its `doc.go`).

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

Export formats (`export/`): `.wav` (16-bit stereo), `.mp3` (128 kbps CBR,
encoded by pure-Go [shine-mp3](https://github.com/braheezy/shine-mp3), LGPL-2) and
`.pcm`/`.raw` (headerless 16-bit signed little-endian stereo).

Song metadata lives in the `.filo` file (File > Song info…, Ctrl+I): title, author,
description, license, tags, and the created/modified times that saving sets. Exports
carry it: MP3 gets an ID3v2.3 tag (title, artist, comment, genre from the tags or
"Lo-fi", year, encoder), WAV a RIFF `LIST/INFO` chunk after the audio; PCM has no
header and gets none. Untick "Include metadata" in the export dialog, or pass
`-no-meta` to `filogen-render`, to leave it out (`-title` and `-author` override
the song's values for one render). The default author for new songs is under
Edit > Default author…

## Download

Prebuilt archives are on the repository's Releases page (named
`filogen_<version>_<os>_<arch>`):

| Platform | Archive | Contents |
| --- | --- | --- |
| Linux amd64 / arm64 | `.tar.gz` | `filogen`, `filogen-render`, `install.sh`, icons, `.desktop` file |
| Windows amd64 | `.zip` | `filogen.exe`, `filogen-render.exe` |
| macOS (Apple Silicon and Intel) | `_darwin_universal.zip` | `filogen.app`, `filogen-render` |
| Any of the six OS/arch pairs | `filogen-render_<version>_<os>_<arch>` | the command-line renderer only |

Every archive also holds `README.md`, `LICENSE`, `THIRD_PARTY.md` and the
example `songs/`. `SHA256SUMS` lists all files (`sha256sum -c SHA256SUMS`).
`filogen -version` and `filogen-render -version` print the version; the GUI shows
it under Help > About filogen. The built-in example songs are under File >
Examples and in `filogen-render -list-examples` / `-example <name>`.

* **Linux.** Extract, then run `./install.sh` (no sudo: it installs to
  `~/.local`, like `scripts/install-desktop.sh`, but without building) or just
  run `./filogen`. The GUI needs these runtime libraries (Ubuntu names):
  `sudo apt install libgl1 libasound2t64 libxkbcommon0 libx11-6 libxcursor1 libxrandr2 libxinerama1 libxi6 libwayland-client0`
  (`libasound2` on releases before Ubuntu 24.04). `filogen-render` needs nothing.
* **macOS.** The app is unsigned, so Gatekeeper blocks the first launch. Either
  right-click `filogen.app` and choose Open (then Open again), or run
  `xattr -dr com.apple.quarantine filogen.app` once.
* **Windows.** The exe is unsigned, so SmartScreen shows "Windows protected your
  PC": click More info, then Run anyway.

## Releases

The tag is the source of truth for the version: `-ldflags -X main.version=...`
sets it in both programs, and the macOS and Windows metadata get the same number.
`FyneApp.toml` `Version` is only the fallback for local `fyne package` runs; bump it
by hand when you like, nothing checks it.

To cut a release:

    git tag v0.1.0 && git push origin v0.1.0

The `Release` workflow (`.github/workflows/release.yml`) builds every target and
creates a **draft** release with generated notes, all archives and
`SHA256SUMS`. Check it and publish it by hand. A tag with a dash
(`v0.1.0-rc1`) is marked as a pre-release. "Run workflow" on the Actions page
is a dry run (`dev-<shortsha>` version): it only uploads workflow artifacts.

How the targets are built (all natively, because Fyne needs cgo):

* linux/amd64 on `ubuntu-latest`, linux/arm64 on `ubuntu-24.04-arm` (GitHub's
  native arm64 runner, so no cross-toolchain or fyne-cross/docker).
* windows/amd64 on `windows-latest` with MSYS2 mingw gcc; `fyne package` embeds
  the icon and manifest and links with `-H=windowsgui` (no console window).
* macOS on `macos-latest` (Apple Silicon): `fyne package -os darwin` builds arm64
  and amd64 and joins them into one universal, unsigned `filogen.app`. The Intel
  runner is retired, and macOS minutes cost 10x, so there is one macOS job.
* `filogen-render` is pure Go and is cross-compiled from one Linux job.

`scripts/package.sh <os> <arch> <version> [bindir]` builds the archives from
built binaries and can be run locally. `CI` (`.github/workflows/ci.yml`) runs gofmt,
vet, tests and build in one Linux job on pushes to main and on PRs; the `-race`
tests are only an opt-in checkbox on "Run workflow".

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
