package engine

import (
	"fmt"
	"math"
	"strings"
)

// Instrument editing for the UI: described parameters (labels, units,
// choices), live parameter changes and type swaps.

// instParamLabels labels the layer and bass parameters that the generators
// do not describe themselves.
var instParamLabels = map[string]string{
	"level": "Level", "cutoff": "Cutoff", "resonance": "Resonance", "envAmount": "Env amt",
	"decay": "Decay", "glide": "Glide", "glidetime": "Glide time", "waveform": "Waveform", "strumdir": "Strum",
	"voices": "Voices", "choke": "Choke group",
}

// InstrumentParamInfo describes the parameters of an instrument type, in the
// order of InstrumentParamSpecs, with labels, units, log hints and, for
// enumerated parameters (the bass waveform), Choices. Tone generators and
// drum voices contribute their own descriptions.
func InstrumentParamInfo(typ string) []ParamSpec {
	own := map[string]ParamSpec{}
	switch {
	case typ == TypeChords:
		typ = "keys"
		fallthrough
	case IsToneType(typ):
		if g, err := NewToneGen(typ); err == nil {
			for _, p := range g.Params() {
				own[p.Name] = p
			}
		}
	case isDrumVoiceType(typ):
		if v, err := NewDrumVoice(typ); err == nil {
			for _, p := range v.Params() {
				own[p.Name] = p
			}
		}
	}
	var out []ParamSpec
	for _, sp := range InstrumentParamSpecs(typ) {
		ps, ok := own[sp.Name]
		if !ok {
			ps = ParamSpec{Name: sp.Name, Label: instParamLabels[sp.Name], Min: sp.Min, Max: sp.Max, Default: sp.Def}
			if ps.Label == "" {
				ps.Label = sp.Name
			}
			switch sp.Name {
			case "cutoff":
				ps.Unit, ps.Log = "Hz", true
			case "decay":
				ps.Unit, ps.Log = "s", true
			case "glidetime":
				ps.Unit, ps.Log = "ms", true
			case "glide":
				for g := GlideOff; g <= GlideAlways; g++ {
					ps.Choices = append(ps.Choices, g.String())
				}
			case "waveform":
				for w := Sine; w <= Triangle; w++ {
					ps.Choices = append(ps.Choices, w.String())
				}
			}
		}
		out = append(out, ps)
	}
	return out
}

// SetInstrumentParam sets one parameter of an instrument (clamped, and
// rounded for integer parameters) while the song plays.
func (e *Engine) SetInstrumentParam(id int, name string, v float64) error {
	var err error
	uerr := e.UpdateSong(func(s *Song) {
		in := s.Instrument(id)
		if in == nil {
			err = fmt.Errorf("engine: no instrument %02X", id)
			return
		}
		for _, sp := range InstrumentParamSpecs(in.Type) {
			if sp.Name == name {
				v = clamp(v, sp.Min, sp.Max)
				if name == "waveform" || name == "voices" || name == "glide" {
					v = math.Round(v)
				}
				in.Params[name] = v
				return
			}
		}
		err = fmt.Errorf("engine: instrument type %q has no parameter %q", in.Type, name)
	})
	if err != nil {
		return err
	}
	return uerr
}

// SetInstrumentType swaps the type of an instrument: parameters return to the
// new type's defaults, the effect chain, ID and the pattern cells stay. The
// name follows the type when it was the old type's name.
func (e *Engine) SetInstrumentType(id int, typ string) error {
	ok := false
	for _, t := range InstrumentTypes() {
		ok = ok || t == typ
	}
	if !ok {
		return fmt.Errorf("engine: unknown instrument type %q", typ)
	}
	var err error
	uerr := e.UpdateSong(func(s *Song) {
		in := s.Instrument(id)
		if in == nil {
			err = fmt.Errorf("engine: no instrument %02X", id)
			return
		}
		if strings.EqualFold(in.Name, in.Type) {
			in.Name = typ
		}
		in.Type = typ
		in.Params = normalizeInstrumentParams(typ, nil)
	})
	if err != nil {
		return err
	}
	return uerr
}

// InstrumentType returns the type of an instrument ("" if unknown).
func (e *Engine) InstrumentType(id int) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if in := e.song.Instrument(id); in != nil {
		return in.Type
	}
	return ""
}

// InstrumentParams returns a copy of an instrument's parameters.
func (e *Engine) InstrumentParams(id int) map[string]float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	in := e.song.Instrument(id)
	if in == nil {
		return nil
	}
	out := make(map[string]float64, len(in.Params))
	for k, v := range in.Params {
		out[k] = v
	}
	return out
}

// GridInstrument returns the ID of the instrument the grid view plays on
// grid channel ch (ChanKick..ChanChords); 0 when there is none.
func (e *Engine) GridInstrument(ch int) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	typ, ok := gridChannelType[ch]
	if !ok {
		return 0
	}
	return int(gridChannelInstrument(e.song, ch, typ, false))
}

var gridChannelType = map[int]string{
	ChanKick: TypeKick, ChanSnare: TypeSnare, ChanHat: TypeHat, ChanBass: TypeBass, ChanChords: TypeChords,
}

// gridChannelInstrument is the instrument of a grid channel: the one its
// cells already use (so a type swap sticks), else the first of the channel's
// type. With create set a missing one is added to s.
func gridChannelInstrument(s *Song, ch int, typ string, create bool) uint8 {
	if len(s.Order) > 0 {
		for _, c := range s.Patterns[gridPatternIndex(s)].Cells {
			if ch < len(c) && c[ch].Instr != 0 && s.Instrument(int(c[ch].Instr)) != nil {
				return c[ch].Instr
			}
		}
	}
	if in := s.firstOfType(typ); in != nil {
		return uint8(in.ID)
	}
	if !create {
		return 0
	}
	return gridInstrumentID(s, typ)
}
