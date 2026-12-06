package engine

import (
	"bytes"
	"encoding/binary"
	"math"
	"sync"
	"testing"
	"time"
)

func decodeFrames(b []byte) [][2]float32 {
	out := make([][2]float32, len(b)/BytesPerFrame)
	for i := range out {
		out[i][0] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*BytesPerFrame:]))
		out[i][1] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*BytesPerFrame+4:]))
	}
	return out
}

func TestReadStreamMatchesRenderForAnyBufferSize(t *testing.T) {
	const frames = 20000
	ref := New()
	ref.Play()
	want := ref.Render(frames)
	for _, size := range []int{1, 3, 7, 8, 9, 4095} {
		e := New()
		e.Play()
		buf := make([]byte, size)
		var got []byte
		for len(got) < frames*BytesPerFrame {
			n, err := e.Read(buf)
			if err != nil || n != size {
				t.Fatalf("size %d: Read returned %d, %v", size, n, err)
			}
			got = append(got, buf[:n]...)
		}
		gotFrames := decodeFrames(got[:frames*BytesPerFrame])
		for i := range want {
			if gotFrames[i] != want[i] {
				t.Fatalf("size %d: frame %d = %v, want %v", size, i, gotFrames[i], want[i])
			}
		}
	}
}

func TestReadWithEmptyBufferReturnsZero(t *testing.T) {
	e := New()
	e.Play()
	if n, err := e.Read(nil); n != 0 || err != nil {
		t.Fatalf("Read(nil) = %d, %v", n, err)
	}
}

func TestConcurrentReadAndControlDoesNotPanic(t *testing.T) {
	e := New()
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	var stream []byte
	go func() {
		defer wg.Done()
		buf := make([]byte, 4095) // not a multiple of the frame size: reads split frames
		for {
			select {
			case <-done:
				return
			default:
			}
			n, err := e.Read(buf)
			if n != len(buf) || err != nil {
				t.Errorf("Read returned %d, %v", n, err)
				return
			}
			stream = append(stream, buf[:n]...)
		}
	}()

	deadline := time.Now().Add(300 * time.Millisecond)
	for i := 0; time.Now().Before(deadline); i++ {
		switch i % 8 {
		case 0:
			e.Play()
		case 1:
			e.Stop()
		case 2:
			e.UpdateParams(func(p *Params) { p.Tempo = float64(i%200) + 1; p.Swing = float64(i%10) / 10 })
		case 3:
			e.UpdatePattern(func(p *Pattern) {
				p.Kick[i%StepsPerBar] = !p.Kick[i%StepsPerBar]
				p.Transpose = i%25 - 12
			})
		case 4:
			e.SetParams(e.Params())
		case 5:
			e.SetPattern(e.Pattern())
		case 6:
			_, _ = e.CurrentStep(), e.CurrentBar()
			_ = e.IsPlaying()
		case 7:
			if i%64 == 7 {
				_ = e.RenderBars(1)
			}
		}
	}
	close(done)
	wg.Wait()
	// Reads need not align to frames, so check every float32 at its stream offset.
	for off := 0; off+4 <= len(stream); off += 4 {
		if v := math.Float32frombits(binary.LittleEndian.Uint32(stream[off:])); math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			t.Fatalf("non-finite sample %v at stream byte %d", v, off)
		}
	}
}

func TestRenderBarsLengthAndStartFromTopOfLoop(t *testing.T) {
	cases := []struct {
		bpm  float64
		bars int
		want int // expected frames: bars * 16 * 60 / bpm / 4 * 44100
	}{
		{80, 8, 1058400},
		{60, 8, 1411200},
		{110, 4, 4 * 16 * 60 * SampleRate / 110 / 4},
	}
	for _, c := range cases {
		e := New()
		e.UpdateParams(func(p *Params) { p.Tempo = c.bpm })
		got := e.RenderBars(c.bars)
		if len(got) != int(c.want) {
			t.Fatalf("%v BPM %d bars: %d frames, want %d", c.bpm, c.bars, len(got), int(c.want))
		}
	}

	// Output matches a fresh engine played from the top, apart from the fade-out tail.
	e := New()
	got := e.RenderBars(2)
	fresh := New()
	fresh.Play()
	ref := fresh.Render(len(got))
	const cut = SampleRate / 20
	for i := 0; i < len(got)-cut; i++ {
		if got[i] != ref[i] {
			t.Fatalf("frame %d differs from fresh render: %v vs %v", i, got[i], ref[i])
		}
	}
}

func TestRenderBarsDoesNotDisturbLiveEngine(t *testing.T) {
	live := New()
	live.Play()
	ref := New()
	ref.Play()
	live.Render(SampleRate / 2)
	ref.Render(SampleRate / 2)

	step, bar, playing := live.CurrentStep(), live.CurrentBar(), live.IsPlaying()
	params := live.Params()
	pattern := live.Pattern()
	_ = live.RenderBars(2)
	if live.CurrentStep() != step || live.CurrentBar() != bar || live.IsPlaying() != playing {
		t.Fatal("RenderBars changed live playback status")
	}
	if live.Params() != params || live.Pattern() != pattern {
		t.Fatal("RenderBars changed live parameters or pattern")
	}
	got := live.Render(SampleRate)
	want := ref.Render(SampleRate)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("live output changed at frame %d after RenderBars: %v vs %v", i, got[i], want[i])
		}
	}
}

func TestWriteWAVHeaderFieldsAndClipping(t *testing.T) {
	frames := [][2]float32{{0.5, -0.5}, {1.5, -1.5}, {0, 0.25}}
	var b bytes.Buffer
	if err := WriteWAV(&b, frames, SampleRate); err != nil {
		t.Fatal(err)
	}
	d := b.Bytes()
	dataLen := len(frames) * 4
	if len(d) != 44+dataLen {
		t.Fatalf("file size %d, want %d", len(d), 44+dataLen)
	}
	le32 := func(off int) uint32 { return binary.LittleEndian.Uint32(d[off:]) }
	le16 := func(off int) uint16 { return binary.LittleEndian.Uint16(d[off:]) }
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"RIFF tag", string(d[0:4]), "RIFF"},
		{"RIFF size", le32(4), uint32(36 + dataLen)},
		{"WAVE tag", string(d[8:12]), "WAVE"},
		{"fmt tag", string(d[12:16]), "fmt "},
		{"fmt size", le32(16), uint32(16)},
		{"format PCM", le16(20), uint16(1)},
		{"channels", le16(22), uint16(2)},
		{"sample rate", le32(24), uint32(44100)},
		{"byte rate", le32(28), uint32(44100 * 4)},
		{"block align", le16(32), uint16(4)},
		{"bits per sample", le16(34), uint16(16)},
		{"data tag", string(d[36:40]), "data"},
		{"data size", le32(40), uint32(dataLen)},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	samples := []int16{16384, -16384, 32767, -32767, 0, 8192}
	for i, want := range samples {
		if got := int16(le16(44 + 2*i)); got != want {
			t.Errorf("sample %d = %d, want %d", i, got, want)
		}
	}
}
