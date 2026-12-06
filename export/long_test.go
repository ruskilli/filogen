package export

import (
	"bytes"
	"testing"

	"github.com/ruskilli/filogen/engine"
)

// TestExport64BarsAtSlowestTempo exports the longest case the UI offers:
// 64 bars at 45 BPM, about 5.7 minutes.
func TestExport64BarsAtSlowestTempo(t *testing.T) {
	if testing.Short() {
		t.Skip("long render")
	}
	e := engine.New()
	e.UpdateParams(func(p *engine.Params) { p.Tempo = engine.TempoMin })
	frames := e.RenderBarsOpts(64, engine.RenderOptions{})
	if want := int(64 * 16 * 60 / 45.0 / 4 * engine.SampleRate); len(frames) != want {
		t.Fatalf("%d frames, want %d", len(frames), want)
	}
	for _, f := range []Format{WAV, MP3} {
		var buf bytes.Buffer
		if err := Write(&buf, f, frames, engine.SampleRate); err != nil {
			t.Fatalf("format %v: %v", f, err)
		}
		if buf.Len() < 1<<20 {
			t.Fatalf("format %v: only %d bytes", f, buf.Len())
		}
	}
}
