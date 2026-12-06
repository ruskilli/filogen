package engine

import "testing"

func TestInstrumentChainFastPathResetsOmittedParams(t *testing.T) {
	e := New()
	spec := ChainSpec{{Type: "saturation", Params: map[string]float64{"drive": 0.9, "mix": 0.5}}}
	if err := e.SetInstrumentChain(InstBass, spec); err != nil {
		t.Fatal(err)
	}
	before := (*e.chainTab.Load())[InstBass]
	if err := e.SetInstrumentChain(InstBass, ChainSpec{{Type: "saturation", Params: map[string]float64{"drive": 0.2}}}); err != nil {
		t.Fatal(err)
	}
	if (*e.chainTab.Load())[InstBass] != before {
		t.Fatal("same structure must not rebuild the chain")
	}
	got := e.InstrumentChain(InstBass)[0].Params
	def, _ := NewEffect("saturation")
	if got["drive"] != 0.2 || got["mix"] != def.Get("mix") {
		t.Fatalf("omitted mix should return to its default %v: %v", def.Get("mix"), got)
	}
}

func TestBusesFollowInstrumentNamesAndCapAtMaxBuses(t *testing.T) {
	e := New()
	if err := e.UpdateSong(func(s *Song) {
		for id := 10; len(s.Instruments) < MaxBuses+4; id++ {
			s.Instruments = append(s.Instruments, NewInstrument(id, "x", TypeHat))
		}
		s.Instruments[0].Name = "boom"
	}); err != nil {
		t.Fatal(err)
	}
	e.Play()
	e.Render(4096)
	m := e.Meters()
	if len(m.Buses) != MaxBuses || m.Buses[0].Name != "boom" {
		t.Fatalf("%d buses, first %q", len(m.Buses), m.Buses[0].Name)
	}
}
