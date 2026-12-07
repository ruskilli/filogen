package export

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/ruskilli/filogen/engine"
)

// DefaultGenre is the MP3 genre written when the song has no tags.
const DefaultGenre = "Lo-fi"

// Metadata is the song information embedded in WAV (RIFF LIST/INFO) and MP3
// (ID3v2.3) files. Empty fields are left out; PCM has no header and ignores it.
type Metadata struct {
	Title       string
	Author      string
	Description string
	Tags        []string
	// Created is the song's creation time; it gives the year (MP3) or date
	// (WAV). Zero leaves the date out.
	Created time.Time
	// Software is the encoder, e.g. "filogen 0.1.3".
	Software string
}

// MetadataFromSong collects the metadata of s; software names the program
// ("filogen <version>").
func MetadataFromSong(s *engine.Song, software string) *Metadata {
	return &Metadata{Title: s.Title, Author: s.Author, Description: s.Description,
		Tags: s.Tags, Created: s.Created, Software: software}
}

// wavInfo lists the INFO entries of m: INAM title, IART author, ICMT
// description, ICRD creation date, ISFT software. Empty ones are dropped by
// engine.WriteWAVInfo.
func (m *Metadata) wavInfo() []engine.WAVInfo {
	if m == nil {
		return nil
	}
	info := []engine.WAVInfo{{ID: "INAM", Text: m.Title}, {ID: "IART", Text: m.Author}, {ID: "ICMT", Text: m.Description}}
	if !m.Created.IsZero() {
		info = append(info, engine.WAVInfo{ID: "ICRD", Text: m.Created.UTC().Format("2006-01-02")})
	}
	return append(info, engine.WAVInfo{ID: "ISFT", Text: m.Software})
}

// id3v23 builds an ID3v2.3 tag: the 10-byte header (syncsafe size), then the
// frames TIT2 (title), TPE1 (artist), COMM (comment), TCON (genre: the tags,
// else "Lo-fi"), TYER (year of Created) and TSSE (software). Text is
// ISO-8859-1 when it fits and UTF-16 with a byte order mark otherwise, the
// only two encodings v2.3 has. It returns nil for a nil m.
func (m *Metadata) id3v23() []byte {
	if m == nil {
		return nil
	}
	var frames []byte
	add := func(id string, body []byte) {
		frames = append(frames, id...)
		frames = binary.BigEndian.AppendUint32(frames, uint32(len(body))) // v2.3: plain, not syncsafe
		frames = append(frames, 0, 0)                                     // flags
		frames = append(frames, body...)
	}
	text := func(id, s string) {
		if s != "" {
			enc := id3Encoding(s)
			add(id, append([]byte{enc}, id3Bytes(enc, s)...))
		}
	}
	text("TIT2", m.Title)
	text("TPE1", m.Author)
	if m.Description != "" {
		// COMM: encoding, language, short description (empty) + terminator, text.
		enc := id3Encoding(m.Description)
		b := []byte{enc, 'e', 'n', 'g'}
		b = append(b, id3Bytes(enc, "")...)
		b = append(b, id3Terminator(enc)...)
		b = append(b, id3Bytes(enc, m.Description)...)
		add("COMM", b)
	}
	genre := DefaultGenre
	if len(m.Tags) > 0 {
		genre = strings.Join(m.Tags, ", ")
		if strings.HasPrefix(genre, "(") {
			genre = "(" + genre // "((" is a literal "(" in a v2.3 genre
		}
	}
	text("TCON", genre)
	if !m.Created.IsZero() {
		text("TYER", fmt.Sprintf("%04d", m.Created.UTC().Year()))
	}
	text("TSSE", m.Software)
	if len(frames) == 0 {
		return nil
	}
	hdr := []byte{'I', 'D', '3', 3, 0, 0}
	hdr = append(hdr, syncsafe(len(frames))...)
	return append(hdr, frames...)
}

func syncsafe(n int) []byte {
	return []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
}

// id3Encoding is the ID3 text encoding byte for s: 0 (ISO-8859-1) when every
// character fits, else 1 (UTF-16 with BOM).
func id3Encoding(s string) byte {
	for _, r := range s {
		if r > 0xff {
			return 1
		}
	}
	return 0
}

// id3Bytes encodes s in encoding enc, without terminator. UTF-16 text is
// little endian after a byte order mark (also for the empty string).
func id3Bytes(enc byte, s string) []byte {
	if enc == 0 {
		b := make([]byte, 0, len(s))
		for _, r := range s {
			b = append(b, byte(r))
		}
		return b
	}
	b := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

func id3Terminator(enc byte) []byte {
	if enc == 1 {
		return []byte{0, 0}
	}
	return []byte{0}
}
