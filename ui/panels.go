package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/theory"
)

func bassPanel(e *engine.Engine) fyne.CanvasObject {
	p := e.Params().Bass
	wf := newSelect([]string{"Sine", "Saw", "Square", "Triangle"}, func(n string) {
		if w, ok := engine.ParseWaveform(n); ok {
			e.UpdateParams(func(p *engine.Params) { p.Bass.Waveform = w })
		}
	})
	wf.Selected = p.Waveform.String()
	return container.NewVBox(wf, column(
		newControl("Cutoff", logMap(60, 4000), p.Cutoff, "%.0f Hz", func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Bass.Cutoff = v })
		}),
		newControl("Resonance", linearMap(0, 1), p.Resonance, "%.2f", func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Bass.Resonance = v })
		}),
		newControl("Env amt", linearMap(0, 1), p.EnvAmount, "%.2f", func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Bass.EnvAmount = v })
		}),
		newControl("Decay", linearMap(0.05, 1.5), p.Decay, "%.2f s", func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Bass.Decay = v })
		}),
		newControl("Level", linearMap(0, 1), p.Level, "%.2f", func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Bass.Level = v })
		}),
	))
}

func chordsPanel(e *engine.Engine) fyne.CanvasObject {
	c := e.Params().Chords
	cutoff := newControl("Cutoff", logMap(200, 10000), c.Cutoff, "%.0f Hz", func(v float64) {
		e.UpdateParams(func(p *engine.Params) { p.Chords.Cutoff = v })
	})
	attack := newControl("Attack", logMap(0.002, 2), c.Attack, "%.3f s", func(v float64) {
		e.UpdateParams(func(p *engine.Params) { p.Chords.Attack = v })
	})
	release := newControl("Release", logMap(0.05, 3), c.Release, "%.2f s", func(v float64) {
		e.UpdateParams(func(p *engine.Params) { p.Chords.Release = v })
	})
	level := newControl("Level", linearMap(0, 1), c.Level, "%.2f", func(v float64) {
		e.UpdateParams(func(p *engine.Params) { p.Chords.Level = v })
	})
	mode := newSelect([]string{"Pad", "Keys"}, nil)
	mode.OnChanged = func(n string) {
		m := engine.ChordPad
		if n == "Keys" {
			m = engine.ChordKeys
		}
		if e.Params().Chords.Mode == m {
			return
		}
		d := engine.ChordDefaults(m)
		e.UpdateParams(func(p *engine.Params) { p.Chords = d })
		cutoff.set(d.Cutoff)
		attack.set(d.Attack)
		release.set(d.Release)
		level.set(d.Level)
	}
	mode.Selected = c.Mode.String()
	return container.NewVBox(mode, column(cutoff, attack, release, level))
}

func drumsPanel(e *engine.Engine) fyne.CanvasObject {
	d := e.Params().Drums
	return column(
		newControl("Kick", linearMap(0, 1), d.KickLevel, "%.2f", func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Drums.KickLevel = v })
		}),
		newControl("Snare", linearMap(0, 1), d.SnareLevel, "%.2f", func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Drums.SnareLevel = v })
		}),
		newControl("Hat", linearMap(0, 1), d.HatLevel, "%.2f", func(v float64) {
			e.UpdateParams(func(p *engine.Params) { p.Drums.HatLevel = v })
		}),
	)
}

// progressionPanel has one free-text chord entry per bar (with presets in a
// drop-down) plus a key transpose. Symbols are parsed here, on the UI
// goroutine; invalid ones show the parse error and are not applied.
func progressionPanel(e *engine.Engine, togglePlay func()) fyne.CanvasObject {
	pat := e.Pattern()
	status := widget.NewLabel("")
	bars := make([]fyne.CanvasObject, 0, engine.BarsPerLoop)
	for bar := 0; bar < engine.BarsPerLoop; bar++ {
		bar := bar
		s := newChordEntry(engine.ChordPresets(), togglePlay)
		s.OnChanged = func(text string) {
			c, err := theory.ParseChord(text)
			if err != nil {
				status.SetText(fmt.Sprintf("Bar %d: %v", bar+1, err))
				return
			}
			status.SetText("")
			e.UpdatePattern(func(p *engine.Pattern) { p.Progression[bar] = c })
		}
		s.Validator = func(text string) error {
			_, err := theory.ParseChord(text)
			return err
		}
		s.SetText(pat.Progression[bar].String())
		bars = append(bars, container.NewVBox(
			widget.NewLabelWithStyle(fmt.Sprintf("Bar %d", bar+1), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), newChordBar(s).obj))
	}
	tr := newControl("Transpose", linearMap(-6, 6), float64(pat.Transpose), "%+.0f", func(v float64) {
		e.UpdatePattern(func(p *engine.Pattern) { p.Transpose = int(v + 0.5*sign(v)) })
	})
	title := widget.NewLabelWithStyle("Progression", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	row := container.NewBorder(nil, nil, nil, container.NewGridWrap(fyne.NewSize(260, 36), tr.obj),
		container.NewGridWithColumns(engine.BarsPerLoop, bars...))
	return container.NewVBox(widget.NewSeparator(), title, row, status)
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}
