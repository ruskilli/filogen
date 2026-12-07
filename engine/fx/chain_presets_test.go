package fx

import "testing"

// stubEffect is a do-nothing processor registered under the name of a real
// effect, because package fx cannot import the effect packages.
type stubEffect struct{ Base }

func (*stubEffect) Process([][2]float32) {}
func (*stubEffect) Reset()               {}

func init() {
	RegisterEffect("crush", func(float64) Effect {
		e := &stubEffect{}
		e.Init("crush", Processor, MixSpec(1))
		return e
	})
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
