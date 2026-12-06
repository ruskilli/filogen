// Command filogen-icon draws the filogen application icon and writes it as
// PNGs at the standard hicolor sizes. It is the raster twin of
// assets/icon.svg: the shapes and numbers below mirror the SVG (512 px design
// grid). Each output pixel is the average of 4x4 sub-samples, so edges are
// antialiased without any dependency beyond the standard library.
//
// Usage (from the repository root):
//
//	go run ./cmd/filogen-icon
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// AppID names the PNG files, as the freedesktop icon spec wants.
const AppID = "io.github.ruskilli.filogen"

// Sizes are the hicolor directory sizes that are written.
var Sizes = []int{512, 256, 128, 64, 48, 32, 16}

const design = 512.0 // the SVG viewBox

var (
	cBg    = color.NRGBA{0x26, 0x22, 0x2b, 0xff}
	cBody  = color.NRGBA{0xef, 0xe3, 0xc8, 0xff}
	cLabel = color.NRGBA{0xd9, 0x82, 0x4f, 0xff}
	cReel  = color.NRGBA{0x4f, 0x9a, 0x94, 0xff}
)

// shape is a filled region with a signed distance (negative inside).
type shape struct {
	col  color.NRGBA
	dist func(x, y float64) float64
}

func roundRect(x, y, w, h, r float64) func(float64, float64) float64 {
	cx, cy := x+w/2, y+h/2
	hx, hy := w/2-r, h/2-r
	return func(px, py float64) float64 {
		qx := math.Abs(px-cx) - hx
		qy := math.Abs(py-cy) - hy
		return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
	}
}

func circle(cx, cy, r float64) func(float64, float64) float64 {
	return func(px, py float64) float64 { return math.Hypot(px-cx, py-cy) - r }
}

// shapes lists the layers back to front. Keep identical to assets/icon.svg.
func shapes() []shape {
	return []shape{
		{cBg, roundRect(0, 0, 512, 512, 112)},
		{cBody, roundRect(64, 120, 384, 272, 32)},
		{cLabel, roundRect(100, 148, 312, 84, 14)},
		{cBg, roundRect(128, 260, 256, 100, 50)},
		{cReel, circle(188, 310, 34)},
		{cReel, circle(324, 310, 34)},
		{cBody, circle(188, 310, 12)},
		{cBody, circle(324, 310, 12)},
	}
}

const ss = 4 // sub-samples per axis

// Render draws the icon at size x size pixels.
func Render(size int) *image.NRGBA {
	layers := shapes()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := design / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64 // colour sums over covered samples
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) * scale
					y := (float64(py) + (float64(sy)+0.5)/ss) * scale
					// Every layer is opaque, so the last layer covering the
					// sample wins; uncovered samples (outside the rounded
					// square) stay transparent.
					var top *color.NRGBA
					for i := range layers {
						if layers[i].dist(x, y) < 0 {
							top = &layers[i].col
						}
					}
					if top == nil {
						continue
					}
					r += float64(top.R)
					g += float64(top.G)
					b += float64(top.B)
					a++
				}
			}
			if a == 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(r / a)),
				G: uint8(math.Round(g / a)),
				B: uint8(math.Round(b / a)),
				A: uint8(math.Round(a / (ss * ss) * 255)),
			})
		}
	}
	return img
}

func main() {
	out := flag.String("out", "assets/icons/hicolor", "output directory (hicolor theme root)")
	flag.Parse()
	for _, s := range Sizes {
		dir := filepath.Join(*out, fmt.Sprintf("%dx%d", s, s), "apps")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fatal(err)
		}
		path := filepath.Join(dir, AppID+".png")
		f, err := os.Create(path)
		if err != nil {
			fatal(err)
		}
		if err := png.Encode(f, Render(s)); err != nil {
			f.Close()
			fatal(err)
		}
		if err := f.Close(); err != nil {
			fatal(err)
		}
		fmt.Println(path)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "filogen-icon:", err)
	os.Exit(1)
}
