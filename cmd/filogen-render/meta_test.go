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

func TestMetaFlags(t *testing.T) {
	o, err := parseArgs([]string{"-title", " My Title ", "-author", "Ada"}, io.Discard)
	if err != nil || o.title != "My Title" || o.author != "Ada" || o.noMeta {
		t.Fatalf("%+v %v", o, err)
	}
	if o, err = parseArgs([]string{"-no-meta"}, io.Discard); err != nil || !o.noMeta {
		t.Fatalf("%+v %v", o, err)
	}
	for _, bad := range [][]string{
		{"-no-meta", "-title", "x"},
		{"-no-meta", "-author", "x"},
		{"-title", strings.Repeat("x", engine.MaxTitleLen+1)},
		{"-author", "a\x07b"},
	} {
		if _, err := parseArgs(bad, io.Discard); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestRunWritesMetadataUnlessDisabled(t *testing.T) {
	dir := t.TempDir()
	render := func(name string, o options) []byte {
		t.Helper()
		o.bars, o.out, o.example = 1, filepath.Join(dir, name), "twelve-eight"
		if err := run(o); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(o.out)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	ex, _ := songs.Open("twelve-eight")
	song, _ := engine.UnmarshalFilo(ex)

	mp3 := render("a.mp3", options{})
	if !bytes.HasPrefix(mp3, []byte("ID3\x03\x00")) || !bytes.Contains(mp3[:400], []byte(song.Title)) ||
		!bytes.Contains(mp3[:400], []byte("filogen "+version)) {
		t.Fatalf("mp3 lacks the tag: %q", mp3[:60])
	}
	wav := render("a.wav", options{})
	if !bytes.Contains(wav, []byte("LIST")) || !bytes.Contains(wav, []byte("INAM")) || !bytes.Contains(wav, []byte(song.Title)) {
		t.Fatal("wav lacks LIST/INFO")
	}
	// Overrides replace the song's values.
	wavOver := render("b.wav", options{title: "Other", author: "Ada"})
	if !bytes.Contains(wavOver, []byte("Other\x00")) || !bytes.Contains(wavOver, []byte("Ada\x00")) || bytes.Contains(wavOver, []byte(song.Title)) {
		t.Fatal("overrides not applied")
	}
	// -no-meta: nothing at all, and the audio is unchanged.
	mp3n := render("n.mp3", options{noMeta: true})
	wavn := render("n.wav", options{noMeta: true})
	pcm := render("n.pcm", options{})
	if bytes.HasPrefix(mp3n, []byte("ID3")) || bytes.Contains(wavn, []byte("LIST")) || len(wavn) != 44+len(pcm) {
		t.Fatal("-no-meta still writes metadata")
	}
	if !bytes.HasSuffix(mp3, mp3n) || !bytes.Equal(wav[44:44+len(pcm)], wavn[44:]) {
		t.Fatal("audio differs between tagged and untagged output")
	}
	// PCM never carries metadata.
	if !bytes.Equal(pcm, render("m.pcm", options{title: "x"})) {
		t.Fatal("PCM changed by metadata")
	}
}
