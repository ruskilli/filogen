package engine

import (
	"bytes"
	"math"
	"os"
	"slices"
	"testing"
)

// dvSong is a dry song with one channel per entry of types; each channel
// plays its instrument (IDs 10, 11, ...) once on row 0.
func dvSong(types ...string) *Song {
	s := &Song{BPM: 80, RowsPerBeat: 4, BeatsPerBar: 4, SwingGrid: Swing16,
		Channels: make([]ChannelSettings, len(types)),
		Patterns: []*TrackPattern{NewTrackPattern(0, 16, len(types))},
		Order:    []int{0}}
	for i, typ := range types {
		s.Instruments = append(s.Instruments, NewInstrument(10+i, typ, typ))
		put(s, 0, i, NoteCell(60, uint8(10+i)))
	}
	return s
}

func finiteStats(t *testing.T, out [][2]float32) (peak float64) {
	t.Helper()
	for _, f := range out {
		for _, x := range f {
			if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
				t.Fatal("non-finite output")
			}
			peak = math.Max(peak, math.Abs(float64(x)))
		}
	}
	return peak
}

func TestDrumVoiceInstrumentTypesAndSpecs(t *testing.T) {
	types := InstrumentTypes()
	for _, typ := range DrumVoiceTypes() {
		if !slices.Contains(types, typ) {
			t.Errorf("InstrumentTypes lacks %q", typ)
		}
		specs := InstrumentParamSpecs(typ)
		names := map[string]InstParamSpec{}
		for _, sp := range specs {
			names[sp.Name] = sp
		}
		for _, want := range []string{"level", "choke"} {
			if _, ok := names[want]; !ok {
				t.Errorf("%s lacks param %q", typ, want)
			}
		}
		wantChoke := 0.0
		if typ == "openhat" {
			wantChoke = 1
		}
		if got := names["choke"]; got.Def != wantChoke || got.Min != 0 || got.Max != MaxChokeGroup {
			t.Errorf("%s choke spec = %+v", typ, got)
		}
	}
	if sp := InstrumentParamSpecs(TypeHat); len(sp) != 2 || sp[1].Name != "choke" || sp[1].Def != 1 {
		t.Errorf("hat specs = %+v", sp)
	}
}

func TestEachDrumVoiceTypeRendersAudibleAndFinite(t *testing.T) {
	for _, typ := range DrumVoiceTypes() {
		t.Run(typ, func(t *testing.T) {
			s := dvSong(typ)
			if err := s.Validate(); err != nil {
				t.Fatal(err)
			}
			out := render(t, s, SampleRate)
			if p := finiteStats(t, out); p < 0.01 {
				t.Fatalf("peak %v: silent", p)
			}
			// a pitched, quiet note must also sound
			s.Patterns[0].Cells[0][0] = Cell{Note: 72, Instr: 10, Vol: 20, Fx: 0}
			if p := finiteStats(t, render(t, s, SampleRate)); p < 1e-4 {
				t.Fatalf("pitched note silent: %v", p)
			}
		})
	}
}

func TestAllDrumVoicesTogetherInOneSong(t *testing.T) {
	s := dvSong(DrumVoiceTypes()...)
	out := render(t, s, SampleRate*2)
	if p := finiteStats(t, out); p < 0.05 {
		t.Fatalf("peak %v", p)
	}
}

func TestDrumVoiceVelocityAndNote(t *testing.T) {
	loud, quiet := dvSong("clap"), dvSong("clap")
	loud.Patterns[0].Cells[0][0].Vol = 64
	quiet.Patterns[0].Cells[0][0].Vol = 16
	pl := finiteStats(t, render(t, loud, SampleRate/2))
	pq := finiteStats(t, render(t, quiet, SampleRate/2))
	if !(pq > 0 && pq < pl*0.6) {
		t.Fatalf("volume column should scale velocity: loud %v quiet %v", pl, pq)
	}
	// pitch is relative to C-4: C-4 matches a direct voice at 0 semitones
	ref := newTestVoice(t, "tomlow")
	want := renderVoice(ref, 1, 0, 0.25)
	s := dvSong("tomlow")
	got := render(t, s, SampleRate/2)
	var dot, nw, ng float64
	for i := range want {
		dot += float64(want[i]) * float64(got[i][0])
		nw += float64(want[i]) * float64(want[i])
		ng += float64(got[i][0]) * float64(got[i][0])
	}
	// the song path adds a sub-millisecond start offset, so allow a loose match
	if c := dot / math.Sqrt(nw*ng); c < 0.9 {
		t.Fatalf("C-4 should play at 0 semitones; correlation %.2f", c)
	}
}

// tailEnergy sums squares of the left channel in [from, to).
func tailEnergy(out [][2]float32, from, to int) float64 {
	var e float64
	for _, f := range out[from:to] {
		e += float64(f[0]) * float64(f[0])
	}
	return e
}

func chokeSong(openChoke, hatChoke float64) *Song {
	s := dvSong("openhat", TypeHat)
	s.Instruments[0].Params["decay"] = 1.2
	s.Instruments[0].Params["choke"] = openChoke
	s.Instruments[1].Params["level"] = 0 // only the choke is of interest
	s.Instruments[1].Params["choke"] = hatChoke
	s.Patterns[0].Cells[0][1] = EmptyCell()
	put(s, 2, 1, NoteCell(60, 11))
	return s
}

func TestClosedHatChokesOpenHatThroughSong(t *testing.T) {
	row := int(rowSamples(80))
	from, to := 2*row+SampleRate/20, 2*row+SampleRate/4
	n := 4 * row
	ringing := tailEnergy(render(t, chokeSong(1, 0), n), from, to) // hat in no group
	if ringing < 1e-3 {
		t.Fatalf("open hat should ring without a choke: %v", ringing)
	}
	for name, s := range map[string]*Song{
		"group 1":     chokeSong(1, 1),
		"group 3":     chokeSong(3, 3),
		"default hat": chokeSong(1, 1),
	} {
		out := render(t, s, n)
		finiteStats(t, out)
		if got := tailEnergy(out, from, to); got > ringing*0.001 {
			t.Errorf("%s: choked tail energy %v, unchoked %v", name, got, ringing)
		}
		// the hit before the choke is untouched
		if tailEnergy(out, 0, 2*row) < 1e-3 {
			t.Errorf("%s: open hat should sound before the choke", name)
		}
	}
	// different groups, or the open hat opted out, do not choke
	for name, s := range map[string]*Song{"other group": chokeSong(2, 1), "opted out": chokeSong(0, 1)} {
		if got := tailEnergy(render(t, s, n), from, to); got < ringing*0.5 {
			t.Errorf("%s: open hat was choked (%v vs %v)", name, got, ringing)
		}
	}
}

func TestDrumVoiceParamsApply(t *testing.T) {
	peakWith := func(typ string, params map[string]float64) float64 {
		s := dvSong(typ)
		for k, v := range params {
			s.Instruments[0].Params[k] = v
		}
		return finiteStats(t, render(t, s, SampleRate/2))
	}
	if p := peakWith("clap", map[string]float64{"level": 0}); p != 0 {
		t.Errorf("level 0 should be silent, peak %v", p)
	}
	lo, hi := peakWith("clap", map[string]float64{"level": 0.2}), peakWith("clap", map[string]float64{"level": 0.8})
	if !(lo > 0 && hi > lo*2) {
		t.Errorf("level did not scale: %v vs %v", lo, hi)
	}
	// a decay param changes the tail
	tail := func(decay float64) float64 {
		s := dvSong("openhat")
		s.Instruments[0].Params["decay"] = decay
		out := render(t, s, SampleRate)
		return tailEnergy(out, SampleRate/2, SampleRate)
	}
	if short, long := tail(0.1), tail(1.2); !(long > short*10) {
		t.Errorf("decay did not lengthen the tail: %v vs %v", short, long)
	}
	// parameters set while playing are picked up from the song
	e := New()
	s := dvSong("clap")
	s.Instruments[0].Params["level"] = 0
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.Play()
	if p := finiteStats(t, e.Render(SampleRate/4)); p != 0 {
		t.Fatalf("expected silence first, got %v", p)
	}
	if err := e.UpdateSong(func(s *Song) { s.Instruments[0].Params["level"] = 0.8 }); err != nil {
		t.Fatal(err)
	}
	if p := finiteStats(t, e.Render(3*SampleRate)); p < 0.01 {
		t.Fatalf("live level change not applied: %v", p)
	}
}

func TestDrumVoiceRetriggerAndPan(t *testing.T) {
	s := dvSong("crash")
	put(s, 4, 0, NoteCell(60, 10)) // retrigger while the crash rings
	out := render(t, s, SampleRate*2)
	if p := finiteStats(t, out); p < 0.01 {
		t.Fatal("silent")
	}
	row := int(rowSamples(80))
	if tailEnergy(out, 4*row, 4*row+400) < 1e-4 {
		t.Fatal("retrigger should restart the hit")
	}
	// hard-left pan silences the right channel
	s = dvSong("clap")
	s.Channels[0].Pan = -1
	out = render(t, s, SampleRate/2)
	if chPeak(out, 0, len(out), 0) < 0.01 || chPeak(out, 0, len(out), 1) > 1e-6 {
		t.Fatalf("pan: left %v right %v", chPeak(out, 0, len(out), 0), chPeak(out, 0, len(out), 1))
	}
}

func TestDrumVoicesInInstrumentChain(t *testing.T) {
	for _, typ := range DrumVoiceTypes() {
		found := false
		for _, d := range Drums.types() {
			found = found || d == typ
		}
		if !found {
			t.Errorf("Drums chain target does not cover %q", typ)
		}
	}
	for _, typ := range []string{TypeKick, TypeSnare, TypeHat} {
		if !slices.Contains(Drums.types(), typ) {
			t.Errorf("Drums lost %q", typ)
		}
	}
	// a Drums chain reaches a song that only has a drum voice
	e := New()
	if err := e.SetSong(dvSong("clap")); err != nil {
		t.Fatal(err)
	}
	if err := e.SetChain(Drums, ChainSpec{{Type: "saturation"}}); err != nil {
		t.Fatalf("Drums chain on a clap song: %v", err)
	}
	if len(e.Chain(Drums)) != 1 {
		t.Fatal("chain not stored")
	}
}

func TestDrumVoiceFiloRoundTrip(t *testing.T) {
	types := DrumVoiceTypes()
	s := dvSong(append(types, TypeHat)...)
	s.Instruments[slices.Index(types, "openhat")].Params["choke"] = 3
	s.Instruments[slices.Index(types, "clap")].Params["level"] = 0.33
	data, err := MarshalFilo(s)
	if err != nil {
		t.Fatal(err)
	}
	back, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := back.Validate(); err != nil {
		t.Fatal(err)
	}
	for i, in := range s.Instruments {
		got := back.Instruments[i]
		if got.Type != in.Type || len(got.Params) != len(in.Params) {
			t.Fatalf("%s: %+v vs %+v", in.Type, got, in)
		}
		for k, v := range in.Params {
			if got.Params[k] != v {
				t.Errorf("%s.%s = %v, want %v", in.Type, k, got.Params[k], v)
			}
		}
	}
	again, _ := MarshalFilo(back)
	if !bytes.Equal(data, again) {
		t.Error("round trip is not byte-stable")
	}
	// unknown parameters of a drum voice are still rejected
	bad := bytes.Replace(data, []byte(`"choke"`), []byte(`"chokes"`), 1)
	if _, err := UnmarshalFilo(bad); err == nil {
		t.Error("unknown param accepted")
	}
}

func TestFullKitSong(t *testing.T) {
	data, err := os.ReadFile("../songs/full-kit.filo")
	if err != nil {
		t.Fatal(err)
	}
	s, err := UnmarshalFilo(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if again, _ := MarshalFilo(s); !bytes.Equal(again, data) {
		t.Error("songs/full-kit.filo is not in canonical form")
	}
	used := map[string]bool{}
	for _, in := range s.Instruments {
		used[in.Type] = true
	}
	for _, typ := range []string{"kick", "snare", "hat", "openhat", "clap", "crash", "ride", "tomhigh", "tommid", "tomlow", "shaker", "bass", "keys"} {
		if !used[typ] {
			t.Errorf("full-kit lacks %s", typ)
		}
	}
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	out := e.RenderBars(8)
	if p := finiteStats(t, out); p < 0.1 || p > 1.01 {
		t.Fatalf("peak %v", p)
	}
}

func TestDrumVoiceRenderNoAllocs(t *testing.T) {
	s := dvSong(DrumVoiceTypes()...)
	for r := 1; r < 16; r++ {
		for i := range s.Instruments {
			put(s, r, i, NoteCell(60, uint8(10+i)))
		}
	}
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.Play()
	e.Render(chunkFrames * 4) // warm up: the voices are created lazily
	out := make([][2]float32, chunkFrames)
	if a := testing.AllocsPerRun(50, func() { e.renderChunk(out) }); a != 0 {
		t.Fatalf("renderChunk allocates %v times per block", a)
	}
}

const dvBlock = 256

// renderVoice triggers v and renders secs seconds, returning the mono left channel.
func renderVoice(v DrumVoice, vel, semis, secs float64) []float32 {
	n := int(secs * SampleRate)
	out := make([][2]float32, n)
	v.Trigger(vel, semis)
	for pos := 0; pos < n; pos += dvBlock {
		v.Process(out[pos:min(pos+dvBlock, n)])
	}
	l := make([]float32, n)
	for i := range out {
		l[i] = out[i][0]
	}
	return l
}

func newTestVoice(t *testing.T, typ string) DrumVoice {
	t.Helper()
	v, err := NewDrumVoice(typ)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
