package main

import (
	"slices"
	"testing"

	"syncvoice/internal/receiver"
)

type fakeMicrophones struct {
	names  []string
	state  map[string]bool // true is muted
	broken map[string]bool
}

func (f *fakeMicrophones) active() []string { return f.names }

func (f *fakeMicrophones) muted(id string) (bool, bool) {
	muted, ok := f.state[id]
	return muted, ok
}

func (f *fakeMicrophones) mute(id string, muted bool) bool {
	if f.broken[id] {
		return false
	}
	f.state[id] = muted
	return true
}

func TestMicrophoneSwitch(t *testing.T) {
	devices := &fakeMicrophones{names: []string{"headset", "webcam", "studio"}, state: map[string]bool{"headset": false, "webcam": false, "studio": true}}
	var s microphoneSwitch
	expect := func(action receiver.MediaAction, muted, ok bool, loud ...string) {
		t.Helper()
		gotMuted, gotOK := s.apply(devices, action)
		var on []string
		for _, id := range devices.names {
			if m, known := devices.state[id]; known && !m {
				on = append(on, id)
			}
		}
		if gotMuted != muted || gotOK != ok || !slices.Equal(on, loud) {
			t.Fatalf("%q: muted %v ok %v on %v; want %v %v %v", action, gotMuted, gotOK, on, muted, ok, loud)
		}
	}
	expect("", false, true, "headset", "webcam")
	expect(receiver.MediaMicMute, true, true)
	expect("", true, true)
	// The one that was muted before stays muted.
	expect(receiver.MediaMicUnmute, false, true, "headset", "webcam")
	// Someone turned one on in Windows meanwhile.
	expect(receiver.MediaMicMute, true, true)
	devices.state["webcam"] = false
	expect("", false, true, "webcam")
	expect(receiver.MediaMicMute, true, true)
	// The headset was unplugged.
	devices.names = []string{"webcam", "studio"}
	expect(receiver.MediaMicUnmute, false, true, "webcam")
	// Everything was muted elsewhere: turning on must work anyway.
	devices.state["webcam"] = true
	expect(receiver.MediaMicUnmute, false, true, "webcam", "studio")
	// A microphone that Windows does not mute must not look muted.
	devices.broken = map[string]bool{"webcam": true}
	expect(receiver.MediaMicMute, false, false, "webcam")
	devices.names = nil
	expect("", false, false)
	expect(receiver.MediaMicMute, false, false)
}

func TestWindowsMicrophonesAnswer(t *testing.T) {
	var s microphoneSwitch
	before, ok := s.windows("")
	if !ok {
		t.Skip("no microphone here")
	}
	for _, action := range []receiver.MediaAction{receiver.MediaMicMute, receiver.MediaMicUnmute} {
		if muted, ok := s.windows(action); !ok || muted != (action == receiver.MediaMicMute) {
			t.Error(action, muted, ok)
		}
	}
	if before {
		s.windows(receiver.MediaMicMute)
	}
}
