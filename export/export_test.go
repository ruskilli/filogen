package export

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/ruskilli/filogen/engine"
)

func TestFormatFromPath(t *testing.T) {
	cases := []struct {
		path    string
		want    Format
		wantErr bool
	}{
		{"a.wav", WAV, false},
		{"dir/A.WAV", WAV, false},
		{"song.mp3", MP3, false},
		{"song.Mp3", MP3, false},
		{"x.pcm", PCM, false},
		{"x.RAW", PCM, false},
		{"x.flac", 0, true},
		{"noext", 0, true},
	}
	for _, c := range cases {
		got, err := FormatFromPath(c.path)
		if (err != nil) != c.wantErr || (!c.wantErr && got != c.want) {
			t.Errorf("FormatFromPath(%q) = %v, %v", c.path, got, err)
		}
	}
}

func TestPCMBytes(t *testing.T) {
	frames := [][2]float32{
		{0, 1},
		{-1, 2},
		{float32(math.NaN()), -5},
		{0.5, -0.5},
	}
	var buf bytes.Buffer
	if err := Write(&buf, PCM, frames, 44100); err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0x00, 0x00, 0xFF, 0x7F, // 0, 32767
		0x01, 0x80, 0xFF, 0x7F, // -32767, clamped 32767
		0x00, 0x00, 0x01, 0x80, // NaN -> 0, clamped -32767
		0x00, 0x40, 0x00, 0xC0, // 0.5 -> 16384, -0.5 -> -16384
	}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("got % x\nwant % x", buf.Bytes(), want)
	}
}

func sine(seconds float64, rate int) [][2]float32 {
	n := int(seconds * float64(rate))
	out := make([][2]float32, n)
	for i := range out {
		v := float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
		out[i] = [2]float32{v, v}
	}
	return out
}

func TestMP3Header(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, MP3, sine(1, 44100), 44100); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	if len(b) < 4 {
		t.Fatalf("output too short: %d", len(b))
	}
	if b[0] != 0xFF || b[1]&0xE0 != 0xE0 {
		t.Fatalf("no frame sync: % x", b[:4])
	}
	if v := (b[1] >> 3) & 3; v != 3 {
		t.Errorf("version bits %d, want 3 (MPEG-1)", v)
	}
	if l := (b[1] >> 1) & 3; l != 1 {
		t.Errorf("layer bits %d, want 1 (Layer III)", l)
	}
	if br := b[2] >> 4; br != 9 {
		t.Errorf("bitrate index %d, want 9 (128 kbps)", br)
	}
	if sr := (b[2] >> 2) & 3; sr != 0 {
		t.Errorf("sample rate index %d, want 0 (44.1 kHz)", sr)
	}
	if ch := b[3] >> 6; ch == 3 {
		t.Errorf("channel mode is mono, want stereo")
	}
	if n := len(b); n < 12800 || n > 19200 {
		t.Errorf("size %d outside 16000 +/- 20%%", n)
	}
}

func TestWAVMatchesEngine(t *testing.T) {
	frames := sine(0.1, engine.SampleRate)
	var got, want bytes.Buffer
	if err := Write(&got, WAV, frames, engine.SampleRate); err != nil {
		t.Fatal(err)
	}
	if err := engine.WriteWAV(&want, frames, engine.SampleRate); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Error("WAV output differs from engine.WriteWAV")
	}
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.pcm")
	if err := WriteFile(p, [][2]float32{{0, 0}}, 44100); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(p); err != nil || len(b) != 4 {
		t.Fatalf("read: %v, %d bytes", err, len(b))
	}
	if err := WriteFile(filepath.Join(dir, "a.ogg"), nil, 44100); err == nil {
		t.Error("want error for .ogg")
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Errorf("leftover files: %d", len(ents))
	}
}

func TestMP3ChunksAreAlwaysFullLength(t *testing.T) {
	const per = 8
	for _, n := range []int{0, 1, 7, 8, 9, 16, 20} {
		data := make([]int16, n)
		for i := range data {
			data[i] = int16(i + 1)
		}
		var got []int16
		calls := 0
		mp3Chunks(data, per, func(c []int16) {
			calls++
			if len(c) != per {
				t.Errorf("n=%d: chunk length %d, want %d", n, len(c), per)
			}
			got = append(got, c...)
		})
		if want := (n + per - 1) / per; calls != want {
			t.Errorf("n=%d: %d chunks, want %d", n, calls, want)
		}
		for i, v := range got {
			want := int16(0)
			if i < n {
				want = int16(i + 1)
			}
			if v != want {
				t.Fatalf("n=%d: got[%d]=%d, want %d", n, i, v, want)
			}
		}
	}
}

// TestMP3EncodesSecondHalfOfFrames guards against the shine-mp3 Write bug that
// dropped the second half of every 1152-sample frame: silencing exactly that
// half must change the output.
func TestMP3EncodesSecondHalfOfFrames(t *testing.T) {
	full := sine(1, 44100)
	gated := make([][2]float32, len(full))
	for i, f := range full {
		if i%1152 < 576 {
			gated[i] = f
		}
	}
	var a, b bytes.Buffer
	if err := Write(&a, MP3, full, 44100); err != nil {
		t.Fatal(err)
	}
	if err := Write(&b, MP3, gated, 44100); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("MP3 output ignores the second half of each frame")
	}
}
