package engine

import (
	"sync"
	"sync/atomic"
)

// Mute and solo.
//
// Model: the state lives per channel (index into Song.Channels). Each channel's
// summed voice output is scaled by an audibility gain right where it enters its
// instrument bus, so the instrument's effect chain, the master chain and every
// meter see exactly what is heard. Voices keep running while a channel is
// silenced, so unmuting mid-note resumes the note, and reverb/delay tails in
// the chain ring out naturally.
//
// Semantics: if any channel is soloed, only soloed channels sound; otherwise
// every channel sounds. Mute wins over solo on the same channel (a channel
// that is both muted and soloed is silent, and still counts as "a solo
// exists" so the unsoloed channels stay silent too).
//
// The gain follows its target with a ~5 ms linear ramp, so toggling never
// clicks.
//
// Implementation: the flags are an immutable table swapped atomically
// (copy-on-write under a mutex that only control-side setters take). The audio
// goroutine loads the pointer once per chunk and never locks. The table grows
// to whatever channel index is set, so it works for any channel count; an
// index beyond the table is simply audible. When channels are inserted or
// removed, call InsertChannelMute / RemoveChannelMute with the same index so
// the flags follow their channels instead of pointing at a stale one.
//
// Instrument helpers (SetInstrumentMute/Solo) fan out to every channel whose
// pattern cells select that instrument; there is no separate instrument-level
// state. InstrumentMute reports true only when all such channels are muted.
//
// The state is runtime-only: it is not part of the song or the .filo file and
// resets with a new Engine. TODO: persist mute/solo in .filo if wanted.
//
// Render, RenderBars, RenderSong and the WAV export are made on a private copy
// of the engine that inherits the current mute/solo state: what you hear is
// what you export. To export everything, call ClearSolo and unmute first.

type muteTable struct {
	mute, solo []bool
	anySolo    bool
}

func (t *muteTable) audible(ch int) bool {
	if t == nil {
		return true
	}
	if ch < len(t.mute) && t.mute[ch] {
		return false
	}
	if t.anySolo {
		return ch < len(t.solo) && t.solo[ch]
	}
	return true
}

type muteState struct {
	mu  sync.Mutex
	tab atomic.Pointer[muteTable]
}

// edit applies fn to a private copy of the table and publishes it.
func (m *muteState) edit(fn func(t *muteTable)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := &muteTable{}
	if old := m.tab.Load(); old != nil {
		n.mute, n.solo = append([]bool(nil), old.mute...), append([]bool(nil), old.solo...)
	}
	fn(n)
	n.anySolo = false
	for _, s := range n.solo {
		n.anySolo = n.anySolo || s
	}
	m.tab.Store(n)
}

func growTo(s []bool, n int) []bool {
	for len(s) < n {
		s = append(s, false)
	}
	return s
}

// SetChannelMute mutes or unmutes channel ch. Negative indexes are ignored.
func (e *Engine) SetChannelMute(ch int, on bool) {
	if ch < 0 {
		return
	}
	e.mute.edit(func(t *muteTable) {
		t.mute = growTo(t.mute, ch+1)
		t.mute[ch] = on
	})
}

// SetChannelSolo solos or unsolos channel ch. Negative indexes are ignored.
func (e *Engine) SetChannelSolo(ch int, on bool) {
	if ch < 0 {
		return
	}
	e.mute.edit(func(t *muteTable) {
		t.solo = growTo(t.solo, ch+1)
		t.solo[ch] = on
	})
}

// ChannelMute reports whether channel ch is muted.
func (e *Engine) ChannelMute(ch int) bool {
	t := e.mute.tab.Load()
	return t != nil && ch >= 0 && ch < len(t.mute) && t.mute[ch]
}

// ChannelSolo reports whether channel ch is soloed.
func (e *Engine) ChannelSolo(ch int) bool {
	t := e.mute.tab.Load()
	return t != nil && ch >= 0 && ch < len(t.solo) && t.solo[ch]
}

// ClearSolo removes every solo (mutes are kept).
func (e *Engine) ClearSolo() {
	e.mute.edit(func(t *muteTable) { clear(t.solo) })
}

// ChannelAudible reports whether channel ch currently sounds: not muted, and
// either nothing is soloed or it is soloed.
func (e *Engine) ChannelAudible(ch int) bool {
	return e.mute.tab.Load().audible(ch)
}

// InsertChannelMute shifts the flags of channels >= ch up by one, leaving the
// new channel ch unmuted and unsoloed. Call it when a channel is inserted.
func (e *Engine) InsertChannelMute(ch int) {
	e.mute.edit(func(t *muteTable) {
		ins := func(s []bool) []bool {
			if ch < 0 || ch >= len(s) {
				return s
			}
			return append(s[:ch], append([]bool{false}, s[ch:]...)...)
		}
		t.mute, t.solo = ins(t.mute), ins(t.solo)
	})
}

// RemoveChannelMute drops the flags of channel ch and shifts the later ones
// down. Call it when a channel is removed.
func (e *Engine) RemoveChannelMute(ch int) {
	e.mute.edit(func(t *muteTable) {
		rm := func(s []bool) []bool {
			if ch < 0 || ch >= len(s) {
				return s
			}
			return append(s[:ch], s[ch+1:]...)
		}
		t.mute, t.solo = rm(t.mute), rm(t.solo)
	})
}

// instrumentChannels lists the channels whose cells select instrument id.
func (e *Engine) instrumentChannels(id int) []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	used := make([]bool, len(e.song.Channels))
	for _, p := range e.song.Patterns {
		for _, row := range p.Cells {
			for ch, c := range row {
				if ch < len(used) && int(c.Instr) == id {
					used[ch] = true
				}
			}
		}
	}
	var out []int
	for ch, u := range used {
		if u {
			out = append(out, ch)
		}
	}
	return out
}

// SetInstrumentMute mutes or unmutes every channel playing instrument id.
func (e *Engine) SetInstrumentMute(id int, on bool) {
	for _, ch := range e.instrumentChannels(id) {
		e.SetChannelMute(ch, on)
	}
}

// SetInstrumentSolo solos or unsolos every channel playing instrument id.
func (e *Engine) SetInstrumentSolo(id int, on bool) {
	for _, ch := range e.instrumentChannels(id) {
		e.SetChannelSolo(ch, on)
	}
}

// InstrumentMute reports whether instrument id has channels and all are muted.
func (e *Engine) InstrumentMute(id int) bool {
	chs := e.instrumentChannels(id)
	for _, ch := range chs {
		if !e.ChannelMute(ch) {
			return false
		}
	}
	return len(chs) > 0
}

// InstrumentSolo reports whether instrument id has channels and all are soloed.
func (e *Engine) InstrumentSolo(id int) bool {
	chs := e.instrumentChannels(id)
	for _, ch := range chs {
		if !e.ChannelSolo(ch) {
			return false
		}
	}
	return len(chs) > 0
}

// stepMute advances the channel's smoothed gain (mute/solo times the channel
// volume) one sample toward gainWant, ~5 ms per unit of gain, so one ramp
// covers mute, solo and fader changes.
func (c *channel) stepMute() float64 {
	const step = 1.0 / (0.005 * SampleRate)
	switch {
	case c.mg < c.gainWant:
		c.mg = min(c.gainWant, c.mg+step)
	case c.mg > c.gainWant:
		c.mg = max(c.gainWant, c.mg-step)
	}
	return c.mg
}

// Channel volume and pan (song settings, saved in .filo; unlike mute/solo).
//
// Volume is a fader gain 0.001..VolumeMax (default 1 = 0 dB, shown in dB) in
// ChannelSettings.Volume; the zero value means 1 so older songs are unchanged.
//
// Pan is ChannelSettings.Pan, the channel's base pan. Pattern commands act on
// top of it: playback starts every channel at the base pan, an 8xx command
// replaces the pan until the song restarts, and Pxy slides from wherever it
// is. Moving the base pan while playing steers the channel to the new base
// (over ~5 ms), replacing any pan a command had set.

// VolumeMax is the top of the channel fader (about +3.5 dB).
const VolumeMax = 1.5

// VolumeMin is the bottom of the channel fader (-60 dB); use mute for silence.
const VolumeMin = 0.001

// Gain returns the fader gain, treating the zero value as unity.
func (c ChannelSettings) Gain() float64 {
	if c.Volume == 0 {
		return 1
	}
	return clamp(c.Volume, VolumeMin, VolumeMax)
}

// SetChannelVolume sets the fader gain of channel ch (clamped to range).
func (e *Engine) SetChannelVolume(ch int, v float64) {
	v = clamp(v, VolumeMin, VolumeMax)
	_ = e.UpdateSong(func(s *Song) {
		if ch >= 0 && ch < len(s.Channels) {
			s.Channels[ch].Volume = v
		}
	})
}

// ChannelVolume returns the fader gain of channel ch (1 for unknown ones).
func (e *Engine) ChannelVolume(ch int) float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ch < 0 || ch >= len(e.song.Channels) {
		return 1
	}
	return e.song.Channels[ch].Gain()
}

// SetChannelPan sets the base pan of channel ch, -1 (left) .. +1 (right).
func (e *Engine) SetChannelPan(ch int, p float64) {
	p = clamp(p, -1, 1)
	_ = e.UpdateSong(func(s *Song) {
		if ch >= 0 && ch < len(s.Channels) {
			s.Channels[ch].Pan = p
		}
	})
}

// ChannelPan returns the base pan of channel ch (0 for unknown ones).
func (e *Engine) ChannelPan(ch int) float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ch < 0 || ch >= len(e.song.Channels) {
		return 0
	}
	return e.song.Channels[ch].Pan
}
