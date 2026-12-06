package engine

import (
	"testing"

	"github.com/ruskilli/filogen/theory"
)

func chordOnlyEngine(pat Pattern) *Engine {
	pat.Kick, pat.Snare, pat.Hat = [StepsPerBar]bool{}, [StepsPerBar]bool{}, [StepsPerBar]bool{}
	pat.Bass = [StepsPerBar]BassStep{}
	e := New()
	_ = e.SetChain(Master, nil)
	e.UpdateParams(func(p *Params) {
		p.Chords.Release = 0.05
	})
	e.SetPattern(pat)
	e.Play()
	return e
}

func TestChordPresetsAllParse(t *testing.T) {
	for _, s := range ChordPresets() {
		if _, err := theory.ParseChord(s); err != nil {
			t.Errorf("preset %q: %v", s, err)
		}
	}
}

func TestChordRhythmHonoursStepsAndLength(t *testing.T) {
	var pat Pattern
	pat.Progression = DefaultPattern().Progression
	pat.ChordSteps[4] = ChordStep{On: true, Length: 2}
	e := chordOnlyEngine(pat)
	stepFrames := int(60 / e.Params().Tempo / 4 * SampleRate)
	out := e.Render(StepsPerBar * stepFrames)
	if peak, _, _ := stats(out[:3*stepFrames]); peak > 1e-3 {
		t.Fatalf("chords sound before first trigger: %v", peak)
	}
	if peak, _, _ := stats(out[4*stepFrames : 7*stepFrames]); peak < 0.01 {
		t.Fatalf("chord trigger inaudible: %v", peak)
	}
	if peak, _, _ := stats(out[10*stepFrames : 12*stepFrames]); peak > 1e-3 {
		t.Fatalf("2-step chord still sounding long after release: %v", peak)
	}
}

func TestCurrentChord(t *testing.T) {
	e := New()
	if got := e.CurrentChord().String(); got != "Dm9" {
		t.Fatalf("stopped CurrentChord = %q", got)
	}
}
