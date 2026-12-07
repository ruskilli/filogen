package engine

import (
	"encoding/binary"
	"io"
	"math"
)

// WAVInfo is one text entry of a WAV file's LIST/INFO chunk. ID is the
// four-character RIFF INFO code (INAM title, IART artist, ICMT comment, ISFT
// software, ICRD creation date, ...).
type WAVInfo struct{ ID, Text string }

// WriteWAV writes frames as a 16-bit PCM stereo WAV file.
func WriteWAV(w io.Writer, frames [][2]float32, sampleRate int) error {
	return WriteWAVInfo(w, frames, sampleRate, nil)
}

// WriteWAVInfo writes a WAV file like WriteWAV and, when info has entries
// with a four-character ID and non-empty text, a RIFF LIST/INFO chunk after the
// data chunk. The "fmt " and "data" chunks stay at the fixed 44-byte-header
// offsets, so readers that skip unknown chunks (or stop at "data") are not
// affected.
func WriteWAVInfo(w io.Writer, frames [][2]float32, sampleRate int, info []WAVInfo) error {
	list := infoChunk(info)
	dataLen := uint32(len(frames) * 4)
	hdr := make([]byte, 44)
	copy(hdr[0:], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:], 36+dataLen+uint32(len(list)))
	copy(hdr[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(hdr[16:], 16)
	binary.LittleEndian.PutUint16(hdr[20:], 1) // PCM
	binary.LittleEndian.PutUint16(hdr[22:], 2) // channels
	binary.LittleEndian.PutUint32(hdr[24:], uint32(sampleRate))
	binary.LittleEndian.PutUint32(hdr[28:], uint32(sampleRate*4))
	binary.LittleEndian.PutUint16(hdr[32:], 4)  // block align
	binary.LittleEndian.PutUint16(hdr[34:], 16) // bits
	copy(hdr[36:], "data")
	binary.LittleEndian.PutUint32(hdr[40:], dataLen)
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	buf := make([]byte, 0, 4096*4)
	for i, f := range frames {
		for _, s := range f {
			v := math.Round(clamp(float64(s), -1, 1) * 32767)
			buf = binary.LittleEndian.AppendUint16(buf, uint16(int16(v)))
		}
		if len(buf) >= 4096*4 || i == len(frames)-1 {
			if _, err := w.Write(buf); err != nil {
				return err
			}
			buf = buf[:0]
		}
	}
	if len(list) > 0 {
		_, err := w.Write(list)
		return err
	}
	return nil
}

// infoChunk builds "LIST" <size> "INFO" followed by one NUL-terminated,
// word-aligned sub-chunk per entry (UTF-8 text). It is nil without entries.
// The data chunk before it always has an even length (4 bytes a frame), so
// the LIST chunk starts word-aligned.
func infoChunk(info []WAVInfo) []byte {
	var body []byte
	for _, e := range info {
		if len(e.ID) != 4 || e.Text == "" {
			continue
		}
		text := append([]byte(e.Text), 0)
		body = append(body, e.ID...)
		body = binary.LittleEndian.AppendUint32(body, uint32(len(text)))
		body = append(body, text...)
		if len(text)%2 == 1 {
			body = append(body, 0)
		}
	}
	if len(body) == 0 {
		return nil
	}
	out := append([]byte("LIST"), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[4:], uint32(4+len(body)))
	out = append(out, "INFO"...)
	return append(out, body...)
}
