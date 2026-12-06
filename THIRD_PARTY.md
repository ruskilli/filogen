# Third-party software

filogen is MIT licensed (see `LICENSE`). It depends on the following libraries, which keep their own licenses.

| Library | Used for | License |
| --- | --- | --- |
| [fyne.io/fyne/v2](https://github.com/fyne-io/fyne) | GUI | BSD-3-Clause |
| [github.com/ebitengine/oto/v3](https://github.com/ebitengine/oto) | Audio output | Apache-2.0 |
| [github.com/braheezy/shine-mp3](https://github.com/braheezy/shine-mp3) | MP3 export (`export/`) | LGPL-2.0 |

Transitive dependencies are listed in `go.sum`; run `go list -m all` to see them.

## Note on shine-mp3 (LGPL)

The MP3 encoder is LGPL-licensed. filogen only calls it from the `export` package. Anyone distributing filogen binaries must include the LGPL text and make the library's source available. Because filogen's own source is public, users can rebuild it against a modified encoder, which the LGPL requires.
