// Command filogen-render renders a filogen song (the built-in default, or a
// .filo file given with -song) to a WAV, MP3 or raw PCM file.
// The format is chosen by the -out extension (.wav, .mp3, .pcm/.raw).
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/export"
)

func main() {
	bars := flag.Int("bars", 8, "number of bars (4 beats each) to render")
	bpm := flag.Float64("bpm", 0, "tempo in beats per minute (0 keeps the song's own tempo)")
	song := flag.String("song", "", "song file (.filo) to render; the default is the built-in song")
	out := flag.String("out", "filogen.wav", "output file; extension selects format: .wav, .mp3 (128 kbps), .pcm/.raw (16-bit stereo LE)")
	flag.Parse()
	if err := run(*bars, *bpm, *song, *out); err != nil {
		fmt.Fprintln(os.Stderr, "filogen-render:", err)
		os.Exit(1)
	}
}

func run(bars int, bpm float64, songPath, path string) error {
	if bars < 1 {
		return fmt.Errorf("-bars must be at least 1")
	}
	if _, err := export.FormatFromPath(path); err != nil {
		return err
	}
	e := engine.New()
	if songPath != "" {
		data, err := os.ReadFile(songPath)
		if err != nil {
			return err
		}
		song, err := engine.UnmarshalFilo(data)
		if err != nil {
			return fmt.Errorf("%s: %w", songPath, err)
		}
		if err := e.SetSong(song); err != nil {
			return err
		}
	}
	if bpm > 0 {
		e.UpdateParams(func(p *engine.Params) { p.Tempo = bpm })
	}
	frames := e.RenderBars(bars)
	if err := export.WriteFile(path, frames, engine.SampleRate); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d bars, %.0f BPM, %.1f s)\n", path, bars, e.Params().Tempo, float64(len(frames))/engine.SampleRate)
	return nil
}
