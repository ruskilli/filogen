package fx

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ChainPreset is a named, reusable effect chain.
type ChainPreset struct {
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Chain       ChainSpec `json:"chain"`
}

// LofiClassicChain is the master chain that gave filogen its original
// sound: wow/flutter, bit crush, tone low-pass, tanh saturation, vinyl
// crackle and hiss. No chain is applied by default.
func LofiClassicChain() ChainSpec {
	return ChainSpec{
		{Type: "tape", Params: map[string]float64{"wow": 0.35, "flutter": 0.12, "saturation": 0, "tone": 1, "hiss": 0, "mix": 1}},
		{Type: "crush", Params: map[string]float64{"bits": 13.8, "downsample": 3.8, "mix": 1}},
		{Type: "tone", Params: map[string]float64{"cutoff": 600 * math.Pow(20000.0/600, 0.55), "highpass": 20, "mix": 1}},
		{Type: "saturation", Params: map[string]float64{"drive": 0.25, "mix": 1}},
		{Type: "vinyl", Params: map[string]float64{"crackle": 0.3, "dust": 0, "hiss": 0.3, "rumble": 0, "mix": 1}},
	}
}

// BuiltinChainPresets lists the presets that ship with filogen. Some refer to
// effect types that may not be registered in every build; use
// AvailableChainPresets to get only the usable ones.
func BuiltinChainPresets() []ChainPreset {
	p := func(typ string, kv ...any) EffectSpec {
		m := make(map[string]float64, len(kv)/2)
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1].(float64)
		}
		return EffectSpec{Type: typ, Params: m}
	}
	return []ChainPreset{
		{Name: "Lo-fi classic", Description: "Wobbly tape, bit crush, dark tone, soft saturation and vinyl noise.", Chain: LofiClassicChain()},
		{Name: "Old radio", Description: "Narrow telephone band, 8-bit grit and crackle.", Chain: ChainSpec{
			p("telephone", "low", 400.0, "high", 3000.0, "drive", 0.4),
			p("crush", "bits", 8.0),
			p("vinyl", "crackle", 0.5, "hiss", 0.4),
		}},
		{Name: "Rainy window", Description: "Muffled sound with rain outside and a little crackle.", Chain: ChainSpec{
			p("tone", "cutoff", 5000.0),
			p("rain", "mix", 0.35),
			p("vinyl", "crackle", 0.15, "hiss", 0.2, "mix", 0.6),
		}},
		{Name: "Dusty tape", Description: "Slow tape wobble, warm saturation and hiss.", Chain: ChainSpec{
			p("tape", "wow", 0.5, "flutter", 0.25, "saturation", 0.4, "tone", 0.6, "hiss", 0.3),
			p("saturation", "drive", 0.2),
		}},
		{Name: "Dreamy keys", Description: "Chorus, an echo and a large reverb.", Chain: ChainSpec{
			p("chorus"),
			p("delay", "time", 375.0, "feedback", 0.35, "mix", 0.25),
			p("reverb", "size", 0.8, "mix", 0.3),
		}},
		{Name: "Crunchy drums", Description: "Squashed, driven and crushed.", Chain: ChainSpec{
			p("compressor", "threshold", -20.0, "ratio", 4.0),
			p("saturation", "drive", 0.5),
			p("crush", "bits", 10.0),
		}},
		{Name: "By the creek", Description: "Babbling stream in the distance over light crackle.", Chain: ChainSpec{
			p("stream", "mix", 0.3, "distance", 0.4),
			p("vinyl", "crackle", 0.1, "mix", 0.5),
		}},
	}
}

// AvailableChainPresets returns the built-in presets whose effect types are
// all registered; the others are skipped.
func AvailableChainPresets() []ChainPreset { return filterChainPresets(BuiltinChainPresets()) }

func filterChainPresets(in []ChainPreset) []ChainPreset {
	var out []ChainPreset
	for _, p := range in {
		if p.validate() == nil {
			out = append(out, p)
		}
	}
	return out
}

// validate checks that the preset is named and every effect type is registered.
func (p ChainPreset) validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("preset has no name")
	}
	for i, es := range p.Chain {
		if _, err := NewEffect(es.Type); err != nil {
			return fmt.Errorf("slot %d: %w", i, err)
		}
	}
	return nil
}

// chainPresetSlug turns a preset name into a file name stem.
func chainPresetSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// SaveUserChainPreset writes p to dir as <slug>.json (replacing a preset of
// the same name), creating dir if needed. The write is atomic.
func SaveUserChainPreset(dir string, p ChainPreset) error {
	if err := p.validate(); err != nil {
		return err
	}
	slug := chainPresetSlug(p.Name)
	if slug == "" {
		return fmt.Errorf("engine: preset name %q has no usable characters", p.Name)
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, slug+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(append(data, '\n'))
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, slug+".json")); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// LoadUserChainPresets reads every *.json preset in dir, sorted by name. A
// file that is unreadable, malformed or uses an unknown effect type is
// skipped; the returned error joins one error per such file while the valid
// presets are still returned. A missing dir is not an error.
func LoadUserChainPresets(dir string) ([]ChainPreset, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []ChainPreset
	var errs []error
	for _, de := range entries {
		if de.IsDir() || filepath.Ext(de.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var p ChainPreset
		if err := json.Unmarshal(data, &p); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", de.Name(), err))
			continue
		}
		if err := p.validate(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", de.Name(), err))
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, errors.Join(errs...)
}
