package engine

import (
	"math"
	"strings"
	"testing"
)

func TestChainOffCrossfadeIsBoundedAndClickFree(t *testing.T) {
	// A crush chain quantises a sine; switching the chain off must fade to
	// the dry signal within ChainFadeSeconds without a click.
	c, _, err := BuildChain(ChainSpec{{Type: "crush", Params: map[string]float64{"bits": 3, "mix": 1}}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.initOff(false)
	const n = 4096
	sig := func(i int) float32 { return float32(0.5 * math.Sin(2*math.Pi*220*float64(i)/SampleRate)) }
	run := func(from int) [][2]float32 {
		b := make([][2]float32, n)
		for i := range b {
			b[i] = [2]float32{sig(from + i), sig(from + i)}
		}
		c.Process(b)
		return b
	}
	wet := run(0)
	if wet[100][0] == sig(100) {
		t.Skip("crush did not alter the signal")
	}
	c.SetOff(true)
	out := run(n)
	fadeFrames := int(math.Ceil(ChainFadeSeconds*SampleRate)) + 2
	for i := fadeFrames; i < n; i++ {
		if out[i][0] != sig(n+i) {
			t.Fatalf("frame %d not dry", i)
		}
	}
	if out[0][0] == sig(n) && out[fadeFrames/2][0] == sig(n+fadeFrames/2) {
		t.Fatal("no crossfade happened")
	}
	// The recovered wet amount ramps down monotonically in steps no larger
	// than the fade slope: that is what makes it click free.
	ref, _, _ := BuildChain(ChainSpec{{Type: "crush", Params: map[string]float64{"bits": 3, "mix": 1}}}, 1)
	warm := make([][2]float32, n)
	for i := range warm {
		warm[i] = [2]float32{sig(i), sig(i)}
	}
	ref.Process(warm)
	rb := make([][2]float32, n)
	for i := range rb {
		rb[i] = [2]float32{sig(n + i), sig(n + i)}
	}
	ref.Process(rb)
	prev, prevI := 1.0, -1
	slope := 1 / (ChainFadeSeconds * SampleRate)
	for i := 0; i < fadeFrames; i++ {
		den := float64(rb[i][0] - sig(n+i))
		if math.Abs(den) < 0.05 {
			continue
		}
		m := float64(out[i][0]-sig(n+i)) / den
		if m > prev+1e-3 || prev-m > float64(i-prevI)*slope*1.01+1e-3 {
			t.Fatalf("wet amount %v after %v at frame %d", m, prev, i)
		}
		prev, prevI = m, i
	}
	c.SetOff(false)
	back := run(2 * n)
	if back[n-1][0] == sig(3*n-1) {
		t.Fatal("chain did not come back on")
	}
}

func TestChainBypassPersistsInFilo(t *testing.T) {
	e := New()
	defer e.Stop()
	id := e.Song().Instruments[0].ID
	if err := e.SetInstrumentChain(id, ChainSpec{{Type: "crush"}}); err != nil {
		t.Fatal(err)
	}
	if err := e.SetInstrumentChainBypass(id, true); err != nil {
		t.Fatal(err)
	}
	e.SetMasterChainBypass(true)
	if !e.InstrumentChainBypass(id) || !e.MasterChainBypass() {
		t.Fatal("flags not set")
	}
	// editing the chain keeps the flag
	if err := e.SetInstrumentChain(id, ChainSpec{{Type: "crush"}, {Type: "vinyl"}}); err != nil {
		t.Fatal(err)
	}
	if !e.InstrumentChainBypass(id) {
		t.Fatal("flag lost on chain edit")
	}
	b, err := MarshalFilo(e.Song())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"master_bypass": true`) || !strings.Contains(string(b), `"bypass": true`) {
		t.Fatalf("bypass not written:\n%s", b)
	}
	s, err := UnmarshalFilo(b)
	if err != nil {
		t.Fatal(err)
	}
	e2 := New()
	defer e2.Stop()
	if err := e2.SetSong(s); err != nil {
		t.Fatal(err)
	}
	if !e2.InstrumentChainBypass(id) || !e2.MasterChainBypass() {
		t.Fatal("flags not loaded")
	}
	// default songs do not write the keys, so old files stay valid
	b, _ = MarshalFilo(DefaultSong())
	if strings.Contains(string(b), "bypass") {
		t.Fatal("default song must not write bypass keys")
	}
	if err := e2.SetInstrumentChainBypass(99, true); err == nil {
		t.Fatal("unknown instrument should fail")
	}
}
