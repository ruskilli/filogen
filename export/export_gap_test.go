package export

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMP3SilenceEncodesWithoutError(t *testing.T) {
	silence := make([][2]float32, 44100)
	var buf bytes.Buffer
	if err := Write(&buf, MP3, silence, 44100); err != nil {
		t.Fatal(err)
	}
	if b := buf.Bytes(); len(b) < 4 || b[0] != 0xFF || b[1]&0xE0 != 0xE0 {
		t.Fatalf("silence did not produce MP3 frames: %d bytes", len(b))
	}
}

// TestMP3ShortInputDoesNotPanic covers inputs shorter than one MPEG-1 Layer III
// frame (1152 samples per channel), including a single sample.
func TestMP3ShortInputDoesNotPanic(t *testing.T) {
	for _, n := range []int{1, 2, 10, 575, 576, 1151, 1152, 1153} {
		t.Run("", func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%d frames: panic: %v", n, r)
				}
			}()
			var buf bytes.Buffer
			if err := Write(&buf, MP3, sine(float64(n)/44100, 44100), 44100); err != nil {
				t.Fatalf("%d frames: %v", n, err)
			}
		})
	}
}

func TestWriteFileMissingDirectoryErrorsAndLeavesNothing(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "no", "such", "dir", "out.wav")
	if err := WriteFile(missing, [][2]float32{{0.1, -0.1}}, 44100); err == nil {
		t.Fatal("want error writing into a missing directory")
	}
	if _, err := os.Stat(filepath.Join(root, "no")); !os.IsNotExist(err) {
		t.Errorf("a directory was created: %v", err)
	}
	if ents, _ := os.ReadDir(root); len(ents) != 0 {
		t.Errorf("leftover entries in temp dir: %d", len(ents))
	}
}

// TestWriteFileRenameFailureRemovesTemp makes the final rename fail by using a
// directory as the target, and checks the temporary file is cleaned up.
func TestWriteFileRenameFailureRemovesTemp(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "taken.pcm")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(target, [][2]float32{{0, 0}}, 44100); err == nil {
		t.Fatal("want error when the target is a directory")
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 1 || ents[0].Name() != "taken.pcm" {
		names := make([]string, len(ents))
		for i, e := range ents {
			names[i] = e.Name()
		}
		t.Errorf("leftover entries after failed rename: %v", names)
	}
}

func TestWriteFileMP3Roundtrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.mp3")
	if err := WriteFile(p, sine(0.2, 44100), 44100); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil || len(b) < 4 || b[0] != 0xFF {
		t.Fatalf("read back: %v, %d bytes", err, len(b))
	}
}
