package engine

import (
	"encoding/binary"
	"io"
	"math"
)

// WriteWAV writes frames as a 16-bit PCM stereo WAV file.
func WriteWAV(w io.Writer, frames [][2]float32, sampleRate int) error {
	dataLen := uint32(len(frames) * 4)
	hdr := make([]byte, 44)
	copy(hdr[0:], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:], 36+dataLen)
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
	return nil
}
