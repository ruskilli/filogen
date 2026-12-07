// Package export writes rendered stereo audio to WAV, MP3 or raw PCM.
//
// MP3 is encoded in pure Go by github.com/braheezy/shine-mp3 (LGPL-2) as
// 128 kbps constant bitrate. With metadata (WriteMeta) an ID3v2.3 tag is
// written before the frames and a WAV gets a RIFF LIST/INFO chunk after the
// data (see Metadata). PCM is raw interleaved 16-bit signed little-endian
// stereo with no header, hence no metadata.
package export

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/braheezy/shine-mp3/pkg/mp3"

	"github.com/ruskilli/filogen/engine"
)

// Format is an output file format.
type Format int

const (
	// WAV is a 16-bit PCM stereo RIFF/WAVE file.
	WAV Format = iota
	// MP3 is 128 kbps CBR MPEG-1 Layer III, stereo, with an optional ID3v2.3 tag.
	MP3
	// PCM is raw interleaved 16-bit signed little-endian stereo.
	PCM
)

// String returns the lowercase format name.
func (f Format) String() string {
	switch f {
	case WAV:
		return "wav"
	case MP3:
		return "mp3"
	case PCM:
		return "pcm"
	}
	return fmt.Sprintf("Format(%d)", int(f))
}

// FormatFromPath selects a Format from the file extension (.wav, .mp3,
// .pcm or .raw, case-insensitive).
func FormatFromPath(path string) (Format, error) {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".wav":
		return WAV, nil
	case ".mp3":
		return MP3, nil
	case ".pcm", ".raw":
		return PCM, nil
	case "":
		return 0, fmt.Errorf("export: %q has no extension; use .wav, .mp3, .pcm or .raw", path)
	default:
		return 0, fmt.Errorf("export: unsupported extension %q; use .wav, .mp3, .pcm or .raw", ext)
	}
}

// Write encodes frames in format f to w, without metadata.
func Write(w io.Writer, f Format, frames [][2]float32, sampleRate int) error {
	return WriteMeta(w, f, frames, sampleRate, nil)
}

// WriteMeta encodes frames in format f to w. A non-nil meta is embedded as a
// RIFF LIST/INFO chunk (WAV) or an ID3v2.3 tag (MP3); PCM has no header and
// ignores it.
func WriteMeta(w io.Writer, f Format, frames [][2]float32, sampleRate int, meta *Metadata) error {
	switch f {
	case WAV:
		return engine.WriteWAVInfo(w, frames, sampleRate, meta.wavInfo())
	case MP3:
		return writeMP3(w, frames, sampleRate, meta)
	case PCM:
		return writePCM(w, frames)
	}
	return fmt.Errorf("export: unknown format %d", int(f))
}

// WriteFile writes frames to path in the format implied by its extension.
// The data goes to a temporary file in the same directory that is renamed
// into place on success.
func WriteFile(path string, frames [][2]float32, sampleRate int) error {
	return WriteFileMeta(path, frames, sampleRate, nil)
}

// WriteFileMeta is WriteFile with metadata (see WriteMeta).
func WriteFileMeta(path string, frames [][2]float32, sampleRate int, meta *Metadata) (err error) {
	f, err := FormatFromPath(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".filogen-*"+filepath.Ext(path))
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	bw := bufio.NewWriter(tmp)
	if err = WriteMeta(bw, f, frames, sampleRate, meta); err != nil {
		return err
	}
	if err = bw.Flush(); err != nil {
		return err
	}
	if err = tmp.Chmod(0o644); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// toInt16 converts a float sample in [-1, 1] to int16 with rounding and
// clamping to +-32767. NaN becomes 0.
func toInt16(v float32) int16 {
	x := float64(v)
	if math.IsNaN(x) {
		return 0
	}
	x = math.Round(x * 32767)
	if x > 32767 {
		return 32767
	}
	if x < -32767 {
		return -32767
	}
	return int16(x)
}

func interleave(frames [][2]float32) []int16 {
	out := make([]int16, 0, len(frames)*2)
	for _, fr := range frames {
		out = append(out, toInt16(fr[0]), toInt16(fr[1]))
	}
	return out
}

// writeMP3 encodes frames as 128 kbps CBR MPEG-1 Layer III stereo.
//
// It deliberately does not use mp3.Encoder.Write: for stereo that method
// advances by samplesPerPass*channels but slices only samplesPerPass
// interleaved values, so the encoder (which reads samplesPerPass frames at
// stride 2 and substitutes zeros past the end of the slice) hears only the
// first half of every MPEG frame and silence for the second half, a 50%
// gating that sounds like a blown speaker.
func writeMP3(w io.Writer, frames [][2]float32, sampleRate int, meta *Metadata) error {
	switch sampleRate {
	case 32000, 44100, 48000:
	default:
		return fmt.Errorf("export: mp3 needs a 32000, 44100 or 48000 Hz sample rate, got %d", sampleRate)
	}
	if tag := meta.id3v23(); tag != nil {
		if _, err := w.Write(tag); err != nil {
			return err
		}
	}
	const channels = 2
	enc := mp3.NewEncoder(sampleRate, channels)
	if enc.Mpeg.GranulesPerFrame != 2 {
		return fmt.Errorf("export: unexpected MPEG granules per frame %d", enc.Mpeg.GranulesPerFrame)
	}
	perChunk := int(enc.Mpeg.GranulesPerFrame) * mp3.GRANULE_SIZE * channels
	var werr error
	emit := func(chunk []int16) {
		if werr != nil {
			return
		}
		out, n := enc.EncodeBufferInterleaved(chunk)
		_, werr = w.Write(out[:n])
	}
	mp3Chunks(interleave(frames), perChunk, emit)
	// The analysis filterbank and MDCT delay the signal by about one frame;
	// one extra silent frame pushes the tail of the audio out.
	emit(make([]int16, perChunk))
	return werr
}

// mp3Chunks calls fn with consecutive chunks of data, each exactly perChunk
// samples long; the last one is padded with zeros. The slice passed to fn is
// reused between calls.
func mp3Chunks(data []int16, perChunk int, fn func([]int16)) {
	buf := make([]int16, perChunk)
	for i := 0; i < len(data); i += perChunk {
		n := copy(buf, data[i:])
		clear(buf[n:])
		fn(buf)
	}
}

func writePCM(w io.Writer, frames [][2]float32) error {
	buf := make([]byte, 0, 4096*4)
	for _, fr := range frames {
		for _, s := range fr {
			v := uint16(toInt16(s))
			buf = append(buf, byte(v), byte(v>>8))
		}
		if len(buf) >= 4096*4-4 {
			if _, err := w.Write(buf); err != nil {
				return err
			}
			buf = buf[:0]
		}
	}
	if len(buf) > 0 {
		_, err := w.Write(buf)
		return err
	}
	return nil
}
