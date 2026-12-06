package engine

import (
	"math"
	"testing"
)

func meterSong(rpb, bpb, rows int) *Song {
	s := testSong(1, rows)
	s.RowsPerBeat, s.BeatsPerBar = rpb, bpb
	return s
}

func TestTwelveEightRowsLandAtThirdOfABeat(t *testing.T) {
	s := meterSong(3, 4, 24)
	s.Swing = 1 // ignored for odd RowsPerBeat
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.Play()
	ps := positions(e, int(60.0/80*SampleRate*4)+3000)
	third := 60.0 / 80 / 3 * SampleRate
	for i := 1; i < 12; i++ {
		if d := float64(ps[i].at - ps[i-1].at); math.Abs(d-third) > 2 {
			t.Fatalf("row %d lasted %v samples, want %v (swing must be ignored)", i, d, third)
		}
	}
	if math.Abs(float64(ps[12].at)-12*third) > 3 {
		t.Fatalf("bar of 12 rows ends at %d, want %v", ps[12].at, 12*third)
	}
}

func TestSwingStillAppliesToEvenRowsPerBeat(t *testing.T) {
	s := meterSong(2, 4, 16)
	s.Swing = 1
	e := New()
	_ = e.SetSong(s)
	e.Play()
	ps := positions(e, int(60.0/80*SampleRate*2))
	half := 60.0 / 80 / 2 * SampleRate
	if d := float64(ps[1].at - ps[0].at); math.Abs(d-1.5*half) > 3 {
		t.Fatalf("first row of a swung pair lasted %v, want %v", d, 1.5*half)
	}
}

// clickAccents renders a metronome-only song and returns the onsets and
// whether each click is an accent (1600 Hz) or a normal (1000 Hz) click.
func clickAccents(t *testing.T, rpb, bpb, rows int, frames int) (at []int, accent []bool) {
	t.Helper()
	s := meterSong(rpb, bpb, rows)
	e := New()
	if err := e.SetSong(s); err != nil {
		t.Fatal(err)
	}
	e.UpdateParams(func(p *Params) { p.Metronome = MetronomeParams{On: true, Level: 1} })
	e.Play()
	out := e.Render(frames)
	at, _ = onsets(out)
	for _, a := range at {
		accent = append(accent, zeroCrossings(out, a) > 65)
	}
	return at, accent
}

func TestMetronomeAccentsFollowMeter(t *testing.T) {
	row := rowSamples(80) * 4 / 3 // rows per beat 3
	for _, c := range []struct {
		name    string
		bpb     int
		rows    int
		beats   int
		accents int // beats between accents
	}{{"12/8", 4, 24, 8, 4}, {"6/8", 2, 12, 4, 2}} {
		at, acc := clickAccents(t, 3, c.bpb, c.rows, int(row*float64(c.beats*3))-50)
		if len(at) != c.beats {
			t.Fatalf("%s: %d clicks, want %d", c.name, len(at), c.beats)
		}
		for k := range at {
			if want := float64(k*3) * row; math.Abs(float64(at[k])-want) > 40 {
				t.Fatalf("%s: click %d at %d, want %.0f (every 3 rows)", c.name, k, at[k], want)
			}
			if acc[k] != (k%c.accents == 0) {
				t.Fatalf("%s: click %d accent=%v", c.name, k, acc[k])
			}
		}
	}
}

func TestCountInIsOneBarOfTheMeter(t *testing.T) {
	s := meterSong(3, 2, 12) // 6/8: two beats per bar
	s.Swing = 0
	e := New()
	_ = e.SetSong(s)
	e.UpdateParams(func(p *Params) { p.Metronome = MetronomeParams{Level: 1, CountIn: true} })
	e.Play()
	beat := 60.0 / 80 * SampleRate
	out := e.Render(int(2*beat) - 500)
	if !e.IsCountingIn() {
		t.Fatal("still counting in at the end of the bar minus a little")
	}
	e.Render(1000)
	if e.IsCountingIn() {
		t.Fatalf("count-in should last 2 beats; clicks %d", len(func() []int { a, _ := onsets(out); return a }()))
	}
}

func TestMeterValidationAndFile(t *testing.T) {
	s := DefaultSong()
	s.BeatsPerBar = 17
	if err := New().SetSong(s); err == nil {
		t.Fatal("17 beats per bar must be rejected")
	}
	s = DefaultSong()
	s.RowsPerBeat, s.BeatsPerBar = 3, 4
	b, err := MarshalFilo(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalFilo(b)
	if err != nil || got.RowsPerBeat != 3 || got.BeatsPerBar != 4 {
		t.Fatalf("meter lost in the file: %v %+v", err, got)
	}
}
