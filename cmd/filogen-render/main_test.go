package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ruskilli/filogen/engine"
	"github.com/ruskilli/filogen/songs"
)

func TestParseArgs(t *testing.T) {
	o, err := parseArgs([]string{"-bars", "4", "-fadein", "2", "-fadeout", "6.5", "-tail", "3", "-out", "x.mp3"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.bars != 4 || o.fadeIn != 2 || o.fadeOut != 6.5 || o.tail != 3 || o.out != "x.mp3" {
		t.Fatalf("%+v", o)
	}
	d, err := parseArgs(nil, io.Discard)
	if err != nil || d.fadeIn != 0 || d.fadeOut != 0 || d.tail != 0 {
		t.Fatalf("defaults %+v %v", d, err)
	}
	if _, err := parseArgs([]string{"-tail", "-1"}, io.Discard); err == nil {
		t.Fatal("negative tail accepted")
	}
	if _, err := parseArgs([]string{"-fadeout", "abc"}, io.Discard); err == nil {
		t.Fatal("bad number accepted")
	}
}

func TestRunWritesFadedFiles(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "p.pcm")
	faded := filepath.Join(dir, "f.pcm")
	if err := run(options{bars: 1, out: plain}); err != nil {
		t.Fatal(err)
	}
	if err := run(options{bars: 1, out: faded, fadeIn: 0.2, fadeOut: 0.5, tail: 1}); err != nil {
		t.Fatal(err)
	}
	pb, _ := os.ReadFile(plain)
	fb, _ := os.ReadFile(faded)
	if want := len(pb) + engine.SampleRate*4; len(fb) != want {
		t.Fatalf("faded length %d, want %d (plain %d + 1 s tail)", len(fb), want, len(pb))
	}
	for _, i := range []int{0, 1, 2, 3, len(fb) - 4, len(fb) - 3, len(fb) - 2, len(fb) - 1} {
		if fb[i] != 0 {
			t.Fatalf("edge byte %d = %d", i, fb[i])
		}
	}
}

func TestExampleFlags(t *testing.T) {
	var buf bytes.Buffer
	listExamples(&buf)
	for _, ex := range songs.List() {
		if !strings.Contains(buf.String(), ex.Name+"\t"+ex.Title+"\n") {
			t.Errorf("-list-examples misses %s: %q", ex.Name, buf.String())
		}
	}
	o, err := parseArgs([]string{"-example", "twelve-eight", "-list-examples"}, io.Discard)
	if err != nil || o.example != "twelve-eight" || !o.listExamples {
		t.Fatalf("%+v %v", o, err)
	}
	if _, err := parseArgs([]string{"-example", "x", "-song", "y"}, io.Discard); err == nil {
		t.Fatal("-example with -song accepted")
	}
	out := filepath.Join(t.TempDir(), "ex.pcm")
	if err := run(options{bars: 1, out: out, example: "twelve-eight"}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
		t.Fatalf("no output: %v", err)
	}
	if err := run(options{bars: 1, out: out, example: "nope"}); err == nil {
		t.Fatal("unknown example accepted")
	}
}
