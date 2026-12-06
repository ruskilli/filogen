package engine

import (
	"math"
	"strings"
	"sync"
	"testing"
)

// muteSong has a bass note on ch0, a keys note on ch1 and a bass note on ch2, all dry.
func muteSong() *Song {
	s := testSong(3, 16)
	put(s, 0, 0, noteOn(48, tBass, 0, 0))
	put(s, 0, 1, noteOn(60, tKeys, 0, 0))
	put(s, 0, 2, noteOn(55, tBass, 0, 0))
	return s
}

func muteEngine(t *testing.T) *Engine {
	t.Helper()
	e := New()
	if err := e.SetSong(muteSong()); err != nil {
		t.Fatal(err)
	}
	return e
}

func rmsOut(out [][2]float32, from, to int) float64 {
	var s float64
	for i := from; i < to; i++ {
		s += float64(out[i][0]) * float64(out[i][0])
	}
	return math.Sqrt(s / float64(to-from))
}

func equalAfter(t *testing.T, got, want [][2]float32, from int) {
	t.Helper()
	for i := from; i < len(got); i++ {
		if math.Abs(float64(got[i][0]-want[i][0])) > 1e-4 {
			t.Fatalf("sample %d differs: %v vs %v", i, got[i][0], want[i][0])
		}
	}
}

func TestMuteSilencesAllChannels(t *testing.T) {
	ref := muteEngine(t)
	ref.Play()
	if rmsOut(ref.Render(20000), 4000, 20000) < 1e-3 {
		t.Fatal("reference is silent")
	}
	e := muteEngine(t)
	for ch := 0; ch < 3; ch++ {
		e.SetChannelMute(ch, true)
	}
	e.Play()
	if r := rmsOut(e.Render(20000), 4000, 20000); r > 1e-6 {
		t.Fatalf("all muted should be silent, rms %v", r)
	}
}

func TestMuteLeavesOtherChannelsUnchanged(t *testing.T) {
	s := muteSong()
	put(s, 0, 1, EmptyCell())
	ref := New()
	_ = ref.SetSong(s)
	ref.Play()
	want := ref.Render(12000)

	e := muteEngine(t)
	e.SetChannelMute(1, true)
	e.Play()
	equalAfter(t, e.Render(12000), want, 3000)
}

func TestSoloSemantics(t *testing.T) {
	e := muteEngine(t)
	e.SetChannelSolo(1, true)
	for ch, want := range []bool{false, true, false} {
		if e.ChannelAudible(ch) != want {
			t.Fatalf("solo 1: ch%d audible=%v", ch, !want)
		}
	}
	e.SetChannelSolo(2, true)
	if !e.ChannelAudible(1) || !e.ChannelAudible(2) || e.ChannelAudible(0) {
		t.Fatal("two solos should sound together")
	}
	e.SetChannelMute(1, true)
	if e.ChannelAudible(1) {
		t.Fatal("mute must win over solo")
	}
	if e.ChannelAudible(0) {
		t.Fatal("a muted soloed channel still counts as a solo")
	}
	e.ClearSolo()
	if !e.ChannelAudible(0) || e.ChannelAudible(1) || e.ChannelSolo(2) {
		t.Fatal("ClearSolo keeps mutes only")
	}
}

func TestSoloIsolatesChannelInAudio(t *testing.T) {
	s := muteSong()
	put(s, 0, 0, EmptyCell())
	put(s, 0, 2, EmptyCell())
	ref := New()
	_ = ref.SetSong(s)
	ref.Play()
	want := ref.Render(12000)

	e := muteEngine(t)
	e.SetChannelSolo(1, true)
	e.Play()
	equalAfter(t, e.Render(12000), want, 3000)
}

func TestMuteRampHasNoClick(t *testing.T) {
	e := muteEngine(t)
	e.Play()
	e.Render(6000)
	for ch := 0; ch < 3; ch++ {
		e.SetChannelMute(ch, true)
	}
	out := e.Render(4000)
	var maxStep, peak float64
	for i := 1; i < len(out); i++ {
		maxStep = math.Max(maxStep, math.Abs(float64(out[i][0]-out[i-1][0])))
		peak = math.Max(peak, math.Abs(float64(out[i][0])))
	}
	if maxStep > peak*0.12 {
		t.Fatalf("click: max step %v vs peak %v", maxStep, peak)
	}
	if r := rmsOut(out, 1000, 4000); r > 1e-6 {
		t.Fatalf("not silent after the ramp: %v", r)
	}
}

func TestUnmuteMidNoteResumes(t *testing.T) {
	s := muteSong()
	put(s, 0, 1, EmptyCell())
	put(s, 0, 2, EmptyCell())
	e := New()
	_ = e.SetSong(s)
	e.SetChannelMute(0, true)
	e.Play()
	if r := rmsOut(e.Render(8000), 3000, 8000); r > 1e-6 {
		t.Fatalf("muted note audible: %v", r)
	}
	e.SetChannelMute(0, false)
	if r := rmsOut(e.Render(8000), 2000, 8000); r < 1e-3 {
		t.Fatalf("note did not resume after unmute: %v", r)
	}
}

func TestInstrumentHelpersFanOut(t *testing.T) {
	e := muteEngine(t)
	e.SetInstrumentMute(tBass, true)
	if !e.ChannelMute(0) || !e.ChannelMute(2) || e.ChannelMute(1) {
		t.Fatal("bass instrument should mute channels 0 and 2 only")
	}
	if !e.InstrumentMute(tBass) || e.InstrumentMute(tKeys) {
		t.Fatal("InstrumentMute wrong")
	}
	e.SetInstrumentSolo(tKeys, true)
	if !e.ChannelSolo(1) || !e.InstrumentSolo(tKeys) {
		t.Fatal("solo fan-out")
	}
	e.SetInstrumentMute(tBass, false)
	if e.ChannelMute(0) {
		t.Fatal("unmute")
	}
}

func TestMuteStateFollowsChannelInsertRemove(t *testing.T) {
	e := New()
	e.SetChannelMute(7, true) // grows past today's channel count
	e.SetChannelSolo(2, true)
	e.RemoveChannelMute(1)
	if !e.ChannelMute(6) || e.ChannelMute(7) || !e.ChannelSolo(1) {
		t.Fatal("remove should shift flags down")
	}
	e.InsertChannelMute(1)
	if !e.ChannelMute(7) || !e.ChannelSolo(2) || e.ChannelSolo(1) {
		t.Fatal("insert should shift flags up")
	}
}

func TestRenderIncludesMute(t *testing.T) {
	e := muteEngine(t)
	for ch := 0; ch < 3; ch++ {
		e.SetChannelMute(ch, true)
	}
	out := e.RenderBars(1)
	if r := rmsOut(out, 4000, len(out)/2); r > 1e-6 {
		t.Fatalf("export should honour mute, rms %v", r)
	}
}

func TestMuteRaceFree(t *testing.T) {
	e := muteEngine(t)
	e.Play()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			e.SetChannelMute(i%3, i%2 == 0)
			e.SetChannelSolo((i+1)%3, i%5 == 0)
			e.SetInstrumentMute(tBass, i%2 == 1)
			_ = e.ChannelAudible(i % 3)
			if i%50 == 0 {
				e.ClearSolo()
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			e.Render(2000)
		}
	}()
	wg.Wait()
}

func TestChannelVolumeAndPanRoundTripAndEngine(t *testing.T) {
	e := muteEngine(t)
	e.SetChannelVolume(1, 0.5)
	e.SetChannelPan(2, -0.25)
	if e.ChannelVolume(1) != 0.5 || e.ChannelPan(2) != -0.25 || e.ChannelVolume(0) != 1 {
		t.Fatal("getters")
	}
	e.SetChannelVolume(0, 99)
	if e.ChannelVolume(0) != VolumeMax {
		t.Fatal("volume not clamped")
	}
	e.SetChannelVolume(0, 1)
	data, err := MarshalFilo(e.Song())
	if err != nil {
		t.Fatal(err)
	}
	s, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	if s.Channels[1].Gain() != 0.5 || s.Channels[2].Pan != -0.25 || s.Channels[0].Gain() != 1 {
		t.Fatalf("round trip lost values: %+v", s.Channels)
	}
	if strings.Count(string(data), `"volume"`) != 1 {
		t.Fatal("unity volume should be omitted, 0.5 kept")
	}
}

func TestChannelVolumeScalesBus(t *testing.T) {
	s := muteSong()
	put(s, 0, 1, EmptyCell())
	put(s, 0, 2, EmptyCell())
	e := New()
	_ = e.SetSong(s)
	e.Play()
	full := rmsOut(e.Render(10000), 5000, 10000)
	e.SetChannelVolume(0, 0.5)
	e.Render(1000)
	half := rmsOut(e.Render(5000), 0, 5000)
	if r := half / full; r < 0.4 || r > 0.6 {
		t.Fatalf("half volume gave ratio %v", r)
	}
}
