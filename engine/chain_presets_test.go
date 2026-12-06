package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuiltinPresetsBuildWhenTypesRegistered(t *testing.T) {
	avail := map[string]bool{}
	for _, p := range AvailableChainPresets() {
		avail[p.Name] = true
	}
	for _, p := range BuiltinChainPresets() {
		_, _, err := BuildChain(p.Chain, 1)
		if (err == nil) != avail[p.Name] {
			t.Errorf("%s: buildable=%v but available=%v", p.Name, err == nil, avail[p.Name])
		}
		if err != nil {
			continue
		}
		for _, es := range p.Chain {
			eff, _ := NewEffect(es.Type)
			known := map[string]bool{}
			for _, ps := range eff.Params() {
				known[ps.Name] = true
			}
			for k := range es.Params {
				if !known[k] {
					t.Errorf("%s: %s has no param %q", p.Name, es.Type, k)
				}
			}
		}
	}
	if !avail["Lo-fi classic"] || !avail["Old radio"] {
		t.Fatal("core presets must be available")
	}
}

func TestPresetsWithMissingTypesAreFiltered(t *testing.T) {
	in := []ChainPreset{
		{Name: "ok", Chain: ChainSpec{{Type: "crush"}}},
		{Name: "bad", Chain: ChainSpec{{Type: "crush"}, {Type: "no-such-effect"}}},
	}
	out := filterChainPresets(in)
	if len(out) != 1 || out[0].Name != "ok" {
		t.Fatalf("got %+v", out)
	}
}

func TestUserPresetRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fx")
	p := ChainPreset{Name: "My Fancy Preset!", Description: "d", Chain: ChainSpec{
		{Type: "crush", Params: map[string]float64{"bits": 9}, Bypass: true},
		{Type: "vinyl"},
	}}
	if err := SaveUserChainPreset(dir, p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "my-fancy-preset.json")); err != nil {
		t.Fatal(err)
	}
	got, err := LoadUserChainPresets(dir)
	if err != nil || len(got) != 1 {
		t.Fatalf("load: %v %+v", err, got)
	}
	if got[0].Name != p.Name || got[0].Description != "d" || len(got[0].Chain) != 2 ||
		got[0].Chain[0].Params["bits"] != 9 || !got[0].Chain[0].Bypass {
		t.Fatalf("round trip mismatch: %+v", got[0])
	}
	if tmps, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(tmps) != 0 {
		t.Fatalf("leftover temp files %v", tmps)
	}
}

func TestLoadUserPresetsSkipsBadFiles(t *testing.T) {
	dir := t.TempDir()
	if err := SaveUserChainPreset(dir, ChainPreset{Name: "good", Chain: ChainSpec{{Type: "crush"}}}); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{nope"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "unknown.json"), []byte(`{"name":"u","chain":[{"type":"zzz"}]}`), 0o644)
	got, err := LoadUserChainPresets(dir)
	if err == nil {
		t.Fatal("expected error for bad files")
	}
	if len(got) != 1 || got[0].Name != "good" {
		t.Fatalf("got %+v", got)
	}
	if err := SaveUserChainPreset(dir, ChainPreset{Name: "x", Chain: ChainSpec{{Type: "zzz"}}}); err == nil {
		t.Fatal("saving unknown type must fail")
	}
	if got, err := LoadUserChainPresets(filepath.Join(dir, "missing")); got != nil || err != nil {
		t.Fatalf("missing dir: %v %v", got, err)
	}
}
