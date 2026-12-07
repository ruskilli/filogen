package export

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/ruskilli/filogen/engine"
)

func testFrames(n int) [][2]float32 {
	fr := make([][2]float32, n)
	for i := range fr {
		v := float32(i%100)/100 - 0.5
		fr[i] = [2]float32{v, -v}
	}
	return fr
}

func testMeta() *Metadata {
	return &Metadata{
		Title:       "Rainy Day",
		Author:      "Ada",
		Description: "First line.\nSecond line.",
		Tags:        []string{"lofi", "rain"},
		Created:     time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC),
		Software:    "filogen 9.9.9",
	}
}

// id3Frame is one parsed ID3v2.3 frame.
type id3Frame struct {
	ID    string
	Flags [2]byte
	Body  []byte
}

// parseID3 is a strict ID3v2.3 parser: it checks the header, the syncsafe tag
// size and that the frames fill the tag exactly. It returns the frames and
// the offset of the first byte after the tag.
func parseID3(t *testing.T, b []byte) ([]id3Frame, int) {
	t.Helper()
	if len(b) < 10 || string(b[:3]) != "ID3" {
		t.Fatal("no ID3 header")
	}
	if b[3] != 3 || b[4] != 0 || b[5] != 0 {
		t.Fatalf("version/flags %d.%d flags %#x, want 2.3.0 with no flags", b[3], b[4], b[5])
	}
	for i := 6; i < 10; i++ {
		if b[i]&0x80 != 0 {
			t.Fatalf("size byte %d = %#x is not syncsafe", i, b[i])
		}
	}
	size := int(b[6])<<21 | int(b[7])<<14 | int(b[8])<<7 | int(b[9])
	if 10+size > len(b) {
		t.Fatalf("tag size %d beyond file (%d bytes)", size, len(b))
	}
	body := b[10 : 10+size]
	var frames []id3Frame
	for len(body) > 0 {
		if len(body) < 10 {
			t.Fatalf("%d trailing bytes in tag", len(body))
		}
		id := string(body[:4])
		for _, c := range id {
			if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
				t.Fatalf("bad frame id %q", id)
			}
		}
		n := int(binary.BigEndian.Uint32(body[4:8])) // v2.3: plain 32-bit size
		if 10+n > len(body) {
			t.Fatalf("frame %s size %d overruns the tag", id, n)
		}
		frames = append(frames, id3Frame{ID: id, Flags: [2]byte{body[8], body[9]}, Body: body[10 : 10+n]})
		body = body[10+n:]
	}
	return frames, 10 + size
}

// id3String decodes text in the given ID3 encoding, rejecting what v2.3 forbids.
func id3String(t *testing.T, enc byte, b []byte) string {
	t.Helper()
	switch enc {
	case 0:
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		return string(r)
	case 1:
		if len(b) < 2 || len(b)%2 != 0 {
			t.Fatalf("bad UTF-16 text % x", b)
		}
		var le bool
		switch {
		case b[0] == 0xff && b[1] == 0xfe:
			le = true
		case b[0] == 0xfe && b[1] == 0xff:
		default:
			t.Fatalf("UTF-16 text without BOM: % x", b)
		}
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i < len(b); i += 2 {
			if le {
				u = append(u, binary.LittleEndian.Uint16(b[i:]))
			} else {
				u = append(u, binary.BigEndian.Uint16(b[i:]))
			}
		}
		return string(utf16.Decode(u))
	}
	t.Fatalf("encoding %d not in ID3v2.3", enc)
	return ""
}

// textFrames maps frame IDs to their decoded text (COMM: the comment text,
// after checking language and the empty descriptor).
func textFrames(t *testing.T, frames []id3Frame) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, f := range frames {
		if f.Flags != [2]byte{} {
			t.Errorf("%s has flags %v", f.ID, f.Flags)
		}
		if len(f.Body) < 1 {
			t.Fatalf("%s is empty", f.ID)
		}
		enc := f.Body[0]
		if _, dup := out[f.ID]; dup {
			t.Fatalf("duplicate %s", f.ID)
		}
		if f.ID == "COMM" {
			if string(f.Body[1:4]) != "eng" {
				t.Errorf("COMM language %q", f.Body[1:4])
			}
			rest := f.Body[4:]
			term := []byte{0}
			bom := 0
			if enc == 1 {
				term = []byte{0, 0}
				bom = 2 // empty descriptor is just a BOM
			}
			i := bytes.Index(rest, term)
			if enc == 1 { // find the aligned terminator
				for i = bom; i+1 < len(rest) && !(rest[i] == 0 && rest[i+1] == 0); i += 2 {
				}
			}
			if i != bom {
				t.Errorf("COMM descriptor not empty (term at %d)", i)
			}
			out[f.ID] = id3String(t, enc, rest[i+len(term):])
			continue
		}
		out[f.ID] = id3String(t, enc, f.Body[1:])
	}
	return out
}

func writeMP3Bytes(t *testing.T, fr [][2]float32, m *Metadata) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteMeta(&buf, MP3, fr, engine.SampleRate, m); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMP3ID3v23TagParses(t *testing.T) {
	fr := testFrames(engine.SampleRate / 4)
	plain := writeMP3Bytes(t, fr, nil)
	if bytes.HasPrefix(plain, []byte("ID3")) {
		t.Fatal("tag written without metadata")
	}
	tagged := writeMP3Bytes(t, fr, testMeta())
	frames, end := parseID3(t, tagged)
	// Audio after the tag is exactly the untagged encoding, starting at a frame sync.
	if !bytes.Equal(tagged[end:], plain) {
		t.Fatal("audio differs after the tag")
	}
	if tagged[end] != 0xff || tagged[end+1]&0xe0 != 0xe0 {
		t.Fatalf("no MPEG frame sync after tag: % x", tagged[end:end+4])
	}
	got := textFrames(t, frames)
	want := map[string]string{
		"TIT2": "Rainy Day", "TPE1": "Ada", "COMM": "First line.\nSecond line.",
		"TCON": "lofi, rain", "TYER": "2026", "TSSE": "filogen 9.9.9",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("frames %v", got)
	}
}

func TestID3SyncsafeSizeAndEncodings(t *testing.T) {
	// A long description makes the tag size need more than 7 bits, so plain
	// and syncsafe encodings differ; the title needs UTF-16.
	desc := strings.Repeat("0123456789", 60)
	m := &Metadata{Title: "Snow ☃ Café", Author: "Zoë", Description: desc}
	tag := m.id3v23()
	frames, end := parseID3(t, tag)
	if end != len(tag) {
		t.Fatalf("tag ends at %d, have %d bytes", end, len(tag))
	}
	size := len(tag) - 10
	if size < 600 {
		t.Fatalf("tag only %d bytes", size)
	}
	if got := [4]byte(tag[6:10]); got != [4]byte{byte(size >> 21 & 0x7f), byte(size >> 14 & 0x7f), byte(size >> 7 & 0x7f), byte(size & 0x7f)} {
		t.Fatalf("size bytes % x for %d", got, size)
	}
	got := textFrames(t, frames)
	if got["TIT2"] != "Snow ☃ Café" || got["TPE1"] != "Zoë" || got["COMM"] != desc {
		t.Fatalf("decoded %q %q", got["TIT2"], got["TPE1"])
	}
	for _, f := range frames {
		switch f.ID {
		case "TIT2":
			if f.Body[0] != 1 {
				t.Error("title needs UTF-16")
			}
		case "TPE1":
			if f.Body[0] != 0 || !bytes.Equal(f.Body[1:], []byte("Zo\xeb")) {
				t.Errorf("author not ISO-8859-1: % x", f.Body)
			}
		}
	}
	if got["TCON"] != DefaultGenre {
		t.Fatalf("default genre %q", got["TCON"])
	}
	if _, ok := got["TYER"]; ok {
		t.Fatal("TYER without a creation date")
	}
	// A genre starting with "(" is escaped, so it is not read as a numeric reference.
	g := textFrames(t, mustFrames(t, (&Metadata{Tags: []string{"(live)"}}).id3v23()))
	if g["TCON"] != "((live)" {
		t.Fatalf("escaped genre %q", g["TCON"])
	}
}

func mustFrames(t *testing.T, tag []byte) []id3Frame {
	t.Helper()
	f, _ := parseID3(t, tag)
	return f
}

// riffChunk is one parsed RIFF chunk.
type riffChunk struct {
	ID   string
	Data []byte
}

func parseRIFF(t *testing.T, b []byte) []riffChunk {
	t.Helper()
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		t.Fatal("not RIFF/WAVE")
	}
	if got := int(binary.LittleEndian.Uint32(b[4:])); got != len(b)-8 {
		t.Fatalf("RIFF size %d, want %d", got, len(b)-8)
	}
	var out []riffChunk
	for p := 12; p < len(b); {
		if p+8 > len(b) {
			t.Fatal("truncated chunk header")
		}
		n := int(binary.LittleEndian.Uint32(b[p+4:]))
		if p+8+n > len(b) {
			t.Fatalf("chunk %q overruns file", b[p:p+4])
		}
		out = append(out, riffChunk{string(b[p : p+4]), b[p+8 : p+8+n]})
		p += 8 + n + n%2
	}
	return out
}

func parseINFO(t *testing.T, data []byte) map[string]string {
	t.Helper()
	if string(data[:4]) != "INFO" {
		t.Fatalf("LIST type %q", data[:4])
	}
	out := map[string]string{}
	for p := 4; p < len(data); {
		id := string(data[p : p+4])
		n := int(binary.LittleEndian.Uint32(data[p+4:]))
		txt := data[p+8 : p+8+n]
		if txt[len(txt)-1] != 0 {
			t.Errorf("%s is not NUL-terminated", id)
		}
		out[id] = string(txt[:len(txt)-1])
		p += 8 + n + n%2
	}
	return out
}

func TestWAVInfoChunk(t *testing.T) {
	for _, n := range []int{1000, 1001} { // odd and even text lengths exercise padding
		fr := testFrames(n)
		var plain, tagged bytes.Buffer
		if err := Write(&plain, WAV, fr, engine.SampleRate); err != nil {
			t.Fatal(err)
		}
		m := testMeta()
		m.Author = strings.Repeat("a", n%2+3) // 3 or 4 characters
		if err := WriteMeta(&tagged, WAV, fr, engine.SampleRate, m); err != nil {
			t.Fatal(err)
		}
		chunks := parseRIFF(t, tagged.Bytes())
		if len(chunks) != 3 || chunks[0].ID != "fmt " || chunks[1].ID != "data" || chunks[2].ID != "LIST" {
			t.Fatalf("chunks %v", chunks)
		}
		// A reader that ignores LIST sees the same audio at the same offsets.
		pc := parseRIFF(t, plain.Bytes())
		if !bytes.Equal(chunks[0].Data, pc[0].Data) || !bytes.Equal(chunks[1].Data, pc[1].Data) {
			t.Fatal("fmt/data differ from the untagged file")
		}
		if !bytes.Equal(tagged.Bytes()[8:44], plain.Bytes()[8:44]) {
			t.Fatal("header layout changed")
		}
		if got := binary.LittleEndian.Uint32(tagged.Bytes()[40:]); int(got) != n*4 {
			t.Fatalf("data size %d", got)
		}
		info := parseINFO(t, chunks[2].Data)
		want := map[string]string{"INAM": "Rainy Day", "IART": m.Author, "ICMT": "First line.\nSecond line.",
			"ICRD": "2026-01-02", "ISFT": "filogen 9.9.9"}
		for k, v := range want {
			if info[k] != v {
				t.Errorf("%s = %q, want %q", k, info[k], v)
			}
		}
		if len(info) != len(want) {
			t.Errorf("INFO %v", info)
		}
	}
}

func TestMetadataOmittedAndIgnoredByPCM(t *testing.T) {
	fr := testFrames(500)
	for _, f := range []Format{WAV, MP3, PCM} {
		var a, b bytes.Buffer
		if err := Write(&a, f, fr, engine.SampleRate); err != nil {
			t.Fatal(err)
		}
		if err := WriteMeta(&b, f, fr, engine.SampleRate, nil); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.Bytes(), b.Bytes()) {
			t.Errorf("%v: nil metadata changes the output", f)
		}
		if bytes.Contains(a.Bytes(), []byte("ID3")) || bytes.Contains(a.Bytes(), []byte("LIST")) {
			t.Errorf("%v: tag written without metadata", f)
		}
	}
	var pcm, pcmMeta bytes.Buffer
	Write(&pcm, PCM, fr, engine.SampleRate)
	WriteMeta(&pcmMeta, PCM, fr, engine.SampleRate, testMeta())
	if !bytes.Equal(pcm.Bytes(), pcmMeta.Bytes()) {
		t.Error("PCM has no header, metadata must not change it")
	}
}

func TestEmptyMetadataStillValid(t *testing.T) {
	// Only software and the default genre: a minimal but valid tag, and no
	// INFO entries for empty fields.
	m := &Metadata{Software: "filogen dev"}
	got := textFrames(t, mustFrames(t, m.id3v23()))
	if len(got) != 2 || got["TSSE"] != "filogen dev" || got["TCON"] != DefaultGenre {
		t.Fatalf("%v", got)
	}
	var buf bytes.Buffer
	if err := WriteMeta(&buf, WAV, testFrames(10), engine.SampleRate, &Metadata{}); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("LIST")) {
		t.Fatal("LIST chunk without any entry")
	}
}

func TestMetadataFromSong(t *testing.T) {
	s := engine.DefaultSong()
	s.Author, s.Tags = "A", []string{"x"}
	m := MetadataFromSong(s, "filogen 1")
	if m.Title != s.Title || m.Author != "A" || m.Description != s.Description || m.Software != "filogen 1" || len(m.Tags) != 1 {
		t.Fatalf("%+v", m)
	}
}
