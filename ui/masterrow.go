package ui

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ruskilli/filogen/engine"
)

// masterRow is the row below the step grid: name | (no M/S) | master volume
// knob | (no pan) | chain on/off + FX, then the horizontal master meter (with
// the clip LED) across the step columns and the limiter GR readout. It is the
// home of the master meter; the top of the window only keeps the clip banner. Its left part is built from the
// same cell widths as a channel strip so the columns line up.
type masterRow struct {
	obj   fyne.CanvasObject
	vol   *knob
	meter *levelMeter
	fx    *fxCtl
	gr    *canvas.Text // limiter gain reduction readout
}

var masterVolSpec = knobSpec{
	Min: 0, Max: 1, Default: engine.DefaultParams().Master,
	Format: func(v float64) string { return fmt.Sprintf("%.0f%%", v*100) },
}

func newMasterRow(e *engine.Engine) (r *masterRow, stop func()) {
	r = &masterRow{}
	label := widget.NewLabelWithStyle("Master", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	r.vol = newKnob(masterVolSpec, e.Params().Master, func(v float64) {
		e.UpdateParams(func(p *engine.Params) { p.Master = v })
	})
	r.fx = fxControl(e, fxTarget{master: true, name: "Master"})
	gap := func(w float32) fyne.CanvasObject { return container.NewGridWrap(fyne.NewSize(w, 22)) }
	left := container.NewHBox(
		container.NewGridWrap(fyne.NewSize(nameColWidth, 32), label),
		gap(22), gap(22), r.vol, gap(knobSize), gap(instButtonW), r.fx.obj)
	r.meter = newLevelMeter(true)
	r.meter.obj.SetMinSize(fyne.NewSize(120, 22))
	r.gr = monoText("GR   0.0 dB", 13, colTextDim)
	r.obj = container.NewBorder(nil, nil, left, container.NewCenter(r.gr), r.meter.obj)

	r.poll(e, time.Now())
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(visualsInterval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				fyne.Do(func() {
					select {
					case <-done:
					default:
						r.poll(e, time.Now())
					}
				})
			}
		}
	}()
	var closed bool
	return r, func() {
		if !closed {
			closed = true
			close(done)
		}
	}
}

// poll repaints the meter, and keeps the master knob in step with the engine.
func (r *masterRow) poll(e *engine.Engine, now time.Time) {
	snap := e.MetersAt(now)
	r.meter.set(snap.MasterPre, snap.Clipped, now)
	r.vol.SetValue(e.Params().Master)
	gr := snap.GainReductionDB
	r.gr.Text = fmt.Sprintf("GR %5.1f dB", gr)
	switch {
	case gr <= -6:
		r.gr.Color = colOver
	case gr <= -0.5:
		r.gr.Color = colYellow
	default:
		r.gr.Color = colTextDim
	}
	r.gr.Refresh()
}

// bannerStrip is the clip banner alone (hidden until the master clips); the
// master meter and GR readout live in the master row.
func (v *visuals) bannerStrip() fyne.CanvasObject {
	banner := container.NewGridWrap(fyne.NewSize(360, 30), v.banner)
	v.banner.relayout = banner.Refresh
	return container.NewHBox(banner)
}
