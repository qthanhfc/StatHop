package main

import (
	"slices"
	"strings"
	"time"
)

type studioSourcePhone struct {
	ID                      uint64
	LatencyMS               *int64
	MediaRead               bool
	Title, Artist, Playback string
}

func (s *studioView) sourcePhoneState(phones []studioDevice) *studioSourcePhone {
	d := s.owner
	server := d.server
	if server == nil || !d.window.Visible() {
		return nil
	}
	i := slices.IndexFunc(phones, func(phone studioDevice) bool { return phone.ID == s.sourcePhone })
	if i < 0 {
		server.WatchPhoneLatency(0)
		s.sourceMediaRead = time.Time{}
		s.sourceMediaTrack = windowsMediaTrack{}
		return nil
	}
	device := phones[i]
	state := &studioSourcePhone{ID: device.ID}
	// A phone can reconnect before its presence timer expires. Keep requesting
	// probes while it is selected, but only display measurements while online.
	latency := server.WatchPhoneLatency(device.ID)
	if device.Online {
		state.LatencyMS = latency
	}
	if !device.Online || !device.Media {
		s.sourceMediaRead = time.Time{}
		s.sourceMediaTrack = windowsMediaTrack{}
		return state
	}
	state.MediaRead = !s.sourceMediaRead.IsZero()
	if state.MediaRead {
		track := s.sourceMediaTrack
		state.Title, state.Artist, state.Playback = track.Title, track.Artist, track.Playback
	}
	if !s.sourceMediaBusy && time.Since(s.sourceMediaRead) >= 2*time.Second {
		s.sourceMediaBusy = true
		go func() {
			source, _ := d.remoteMedia.selected()
			track := readWindowsMedia(source)
			track.Title, track.Artist = mediaSummary(track.Title), mediaSummary(track.Artist)
			d.onUI(func() {
				s.sourceMediaBusy = false
				if d.server == server && s.sourcePhone == device.ID {
					s.sourceMediaRead, s.sourceMediaTrack = time.Now(), track
				}
				s.refresh()
			})
		}()
	}
	return state
}

func mediaSummary(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	if chars := []rune(value); len(chars) > 512 {
		return string(chars[:511]) + "…"
	}
	return value
}
