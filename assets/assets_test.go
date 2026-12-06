package assets

import (
	"bytes"
	"image/png"
	"testing"

	"fyne.io/fyne/v2"
)

func TestIconsDecodeAtExpectedSize(t *testing.T) {
	for _, c := range []struct {
		name string
		res  fyne.Resource
		size int
	}{
		{"Icon", Icon, 256},
		{"TrayIcon", TrayIcon, 64},
	} {
		img, err := png.Decode(bytes.NewReader(c.res.Content()))
		if err != nil {
			t.Fatalf("%s: not a PNG: %v", c.name, err)
		}
		if b := img.Bounds(); b.Dx() != c.size || b.Dy() != c.size {
			t.Errorf("%s: got %dx%d, want %dx%d", c.name, b.Dx(), b.Dy(), c.size, c.size)
		}
	}
}
