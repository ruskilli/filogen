// Command filogen-render renders a filogen song (the built-in default, or a
// .filo file given with -song) to a WAV, MP3 or raw PCM file.
// The format is chosen by the -out extension (.wav, .mp3, .pcm/.raw).
//
// -fadein and -fadeout (seconds, 0 = off) fade the start and the end of the
// render with the same curve as the live fade; the fade-out ends exactly on
// the last sample. -tail renders that many extra seconds after the last bar
// with the music stopped, so reverb and delay can ring out; the fade-out
// covers the end of the whole file, tail included.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/export"
	"github.com/ruskilli/filogen/songs"
)

// version is set at release time: -ldflags "-X main.version=1.2.3".
var version = "dev"

type options struct {
	showVersion  bool
	listExamples bool
	example      string // embedded example song name
	bars         int
	bpm          float64
	song         string
	out          string
	fadeIn       float64
	fadeOut      float64
	tail         float64
}

// parseArgs parses the command line (without the program name).
func parseArgs(args []string, errOut io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("filogen-render", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.IntVar(&o.bars, "bars", 8, "number of bars (4 beats each) to render")
	fs.Float64Var(&o.bpm, "bpm", 0, "tempo in beats per minute (0 keeps the song's own tempo)")
	fs.StringVar(&o.song, "song", "", "song file (.filo) to render; the default is the built-in song")
	fs.StringVar(&o.out, "out", "filogen.wav", "output file; extension selects format: .wav, .mp3 (128 kbps), .pcm/.raw (16-bit stereo LE)")
	fs.Float64Var(&o.fadeIn, "fadein", 0, "fade-in length in seconds (0 = off)")
	fs.Float64Var(&o.fadeOut, "fadeout", 0, "fade-out length in seconds, ending at the last sample (0 = off)")
	fs.Float64Var(&o.tail, "tail", 0, "extra seconds rendered after the last bar so reverb and delay can ring out (0 = off)")
	fs.StringVar(&o.example, "example", "", "render a built-in example song by name (see -list-examples) instead of -song")
	fs.BoolVar(&o.listExamples, "list-examples", false, "list the built-in example songs and exit")
	fs.BoolVar(&o.showVersion, "version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if o.example != "" && o.song != "" {
		return o, fmt.Errorf("-example and -song are mutually exclusive")
	}
	if o.fadeIn < 0 || o.fadeOut < 0 || o.tail < 0 {
		return o, fmt.Errorf("-fadein, -fadeout and -tail must not be negative")
	}
	return o, nil
}

func main() {
	o, err := parseArgs(os.Args[1:], os.Stderr)
	if err == flag.ErrHelp {
		return
	}
	if err != nil {
		os.Exit(2)
	}
	if o.showVersion {
		fmt.Println("filogen-render", version)
		return
	}
	if o.listExamples {
		listExamples(os.Stdout)
		return
	}
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "filogen-render:", err)
		os.Exit(1)
	}
}

// listExamples prints "name<TAB>title" for each embedded example.
func listExamples(w io.Writer) {
	for _, ex := range songs.List() {
		fmt.Fprintf(w, "%s\t%s\n", ex.Name, ex.Title)
	}
}

func run(o options) error {
	if o.bars < 1 {
		return fmt.Errorf("-bars must be at least 1")
	}
	if _, err := export.FormatFromPath(o.out); err != nil {
		return err
	}
	e := engine.New()
	if o.song != "" || o.example != "" {
		var data []byte
		var err error
		src := o.song
		if o.example != "" {
			src = "example " + o.example
			data, err = songs.Open(o.example)
		} else {
			data, err = os.ReadFile(o.song)
		}
		if err != nil {
			return err
		}
		song, err := engine.UnmarshalFilo(data)
		if err != nil {
			return fmt.Errorf("%s: %w", src, err)
		}
		if err := e.SetSong(song); err != nil {
			return err
		}
	}
	if o.bpm > 0 {
		e.UpdateParams(func(p *engine.Params) { p.Tempo = o.bpm })
	}
	frames := e.RenderBarsOpts(o.bars, engine.RenderOptions{FadeIn: o.fadeIn, FadeOut: o.fadeOut, Tail: o.tail})
	if err := export.WriteFile(o.out, frames, engine.SampleRate); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d bars, %.0f BPM, %.1f s)\n", o.out, o.bars, e.Params().Tempo, float64(len(frames))/engine.SampleRate)
	return nil
}
