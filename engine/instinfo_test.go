package engine

import "testing"

func TestInstrumentParamInfoMatchesSpecsForEveryType(t *testing.T) {
	for _, typ := range InstrumentTypes() {
		specs, info := InstrumentParamSpecs(typ), InstrumentParamInfo(typ)
		if len(specs) != len(info) {
			t.Fatalf("%s: %d specs, %d infos", typ, len(specs), len(info))
		}
		for i := range specs {
			if info[i].Name != specs[i].Name || info[i].Label == "" {
				t.Fatalf("%s param %d: %+v vs %+v", typ, i, info[i], specs[i])
			}
		}
	}
	var wf *ParamSpec
	for _, p := range InstrumentParamInfo(TypeBass) {
		if p.Name == "waveform" {
			p := p
			wf = &p
		}
	}
	if wf == nil || len(wf.Choices) != 4 || wf.Choices[int(Saw)] != "Saw" {
		t.Fatalf("bass waveform info: %+v", wf)
	}
}

func TestSetInstrumentParamAndType(t *testing.T) {
	e := New()
	defer e.Stop()
	bass := e.GridInstrument(ChanBass)
	if err := e.SetInstrumentParam(bass, "cutoff", 1e9); err != nil {
		t.Fatal(err)
	}
	if got := e.InstrumentParams(bass)["cutoff"]; got != 12000 {
		t.Fatalf("cutoff %v not clamped", got)
	}
	if err := e.SetInstrumentParam(bass, "waveform", 1.6); err != nil || e.InstrumentParams(bass)["waveform"] != 2 {
		t.Fatalf("waveform not rounded: %v %v", err, e.InstrumentParams(bass)["waveform"])
	}
	if e.SetInstrumentParam(bass, "nope", 1) == nil || e.SetInstrumentParam(99, "level", 1) == nil {
		t.Fatal("bad name or id should fail")
	}
	if err := e.SetInstrumentChain(bass, ChainSpec{{Type: "crush"}}); err != nil {
		t.Fatal(err)
	}
	if err := e.SetInstrumentType(bass, "guitar"); err != nil {
		t.Fatal(err)
	}
	if e.InstrumentType(bass) != "guitar" || len(e.InstrumentChain(bass)) != 1 {
		t.Fatal("swap should keep ID and chain")
	}
	if _, ok := e.InstrumentParams(bass)["waveform"]; ok {
		t.Fatal("params should be the new type's")
	}
	if e.SetInstrumentType(bass, "nonsense") == nil {
		t.Fatal("unknown type should fail")
	}
	// the grid keeps using the swapped instrument and does not add a bass
	e.UpdatePattern(func(p *Pattern) { p.Bass[0].On = !p.Bass[0].On })
	if e.GridInstrument(ChanBass) != bass {
		t.Fatal("grid lost the swapped instrument")
	}
	for _, in := range e.Song().Instruments {
		if in.Type == TypeBass {
			t.Fatal("a new bass instrument was created")
		}
	}
}
