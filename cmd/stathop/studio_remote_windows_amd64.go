package main

import (
	"cmp"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"stathop/internal/receiver"
	"stathop/internal/userdata"
)

type remoteSettings struct {
	Border      bool                          `json:"border"`
	IdleMinutes int                           `json:"idleMinutes"`
	Trackpad    receiver.TrackpadPreferences  `json:"trackpad"`
	MediaSource string                        `json:"mediaSource,omitempty"`
	MediaDevice string                        `json:"mediaDevice,omitempty"`
	MediaCover  bool                          `json:"mediaCover,omitempty"`
	System      map[receiver.MediaAction]bool `json:"system,omitempty"`
	Screen      screenSettings                `json:"screen"`
}

var remoteSystemActions = []receiver.MediaAction{receiver.MediaSystemLock, receiver.MediaSystemDesktop, receiver.MediaSystemSleep,
	receiver.MediaSystemShutdown, receiver.MediaSystemCapture, receiver.MediaSystemMute, receiver.MediaSystemMic}

func remoteSettingsPath() string {
	if dir, err := userdata.Settings(); err == nil {
		return filepath.Join(dir, "remote-control.json")
	}
	return ""
}

func validRemoteIdle(minutes int) bool {
	return minutes == 0 || minutes == 10 || minutes == 30
}

func readRemoteSettings(path string) remoteSettings {
	defaults := remoteSettings{Border: true, IdleMinutes: 10, Trackpad: receiver.DefaultTrackpadPreferences(), Screen: screenSettings{IdleMinutes: 5}}
	settings := defaults
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &settings) != nil || !validRemoteIdle(settings.IdleMinutes) {
		return defaults
	}
	if !settings.Screen.valid() {
		settings.Screen = defaults.Screen
	}
	return settings
}

type studioRemotePhone struct {
	Key, Name, Expires           string
	ID                           uint64
	Online, Pointer, Media, Apps bool
	receiver.RemoteControlStatus
}

type studioRemoteControl struct {
	Phones       []studioRemotePhone
	Border       bool
	IdleMinutes  int
	Feedback     string
	Trackpad     receiver.TrackpadPreferences
	MediaSource  string
	MediaDevice  string
	MediaSources []mediaChoice
	MediaDevices []mediaChoice
	MediaCover   bool
	System       map[receiver.MediaAction]bool
	Mic          studioPhoneMic
	Screen       studioScreen
}

type studioScreen struct {
	screenSettings
	Trusted []string // phones that need no question
	Viewer  string
}

func remoteDeviceKey(id uint64, rememberedKey string) string {
	if rememberedKey != "" {
		return "phone:" + rememberedKey
	}
	return "session:" + strconv.FormatUint(id, 10)
}

func (s *studioView) remoteState(active map[string]studioRemotePhone) studioRemoteControl {
	d := s.owner
	if d.remembered != nil {
		for _, remembered := range d.remembered.Phones() {
			key := remoteDeviceKey(0, remembered.Key)
			if _, live := active[key]; live {
				continue
			}
			active[key] = studioRemotePhone{Key: key, Name: remembered.Name(d.english),
				Pointer: remembered.Access.Has(receiver.UsePointer), Media: remembered.Access.Has(receiver.UseMedia), Apps: remembered.Access.Has(receiver.OpenApps)}
		}
	}
	phones := make([]studioRemotePhone, 0, len(active))
	for _, phone := range active {
		phones = append(phones, phone)
	}
	slices.SortFunc(phones, func(a, b studioRemotePhone) int {
		if name := cmp.Compare(a.Name, b.Name); name != 0 {
			return name
		}
		return cmp.Compare(a.Key, b.Key)
	})
	if s.page == "remote" && !s.mediaChoicesBusy && time.Since(s.mediaChoicesRead) > 5*time.Second {
		s.mediaChoicesBusy = true
		go func() {
			sources, devices := windowsMediaSources(), windowsAudioDevices()
			d.onUI(func() {
				s.mediaChoicesBusy = false
				s.mediaChoicesRead = time.Now()
				s.mediaSources = sources
				s.mediaDevices = devices
				s.refresh()
			})
		}()
	}
	return studioRemoteControl{Phones: phones, Border: d.remote.Border, IdleMinutes: d.remote.IdleMinutes, Feedback: s.remoteFeedback, Trackpad: d.remote.Trackpad, MediaSource: d.remote.MediaSource, MediaDevice: d.remote.MediaDevice, MediaSources: s.mediaSources, MediaDevices: s.mediaDevices, MediaCover: d.remote.MediaCover, System: d.remote.System, Mic: d.phoneMic.view, Screen: d.screenState()}
}

func (s *studioView) remoteAction(r studioAction) {
	if s.page != "remote" {
		return
	}
	d := s.owner
	s.remoteFeedback = ""
	switch r.Action {
	case "mic-start":
		d.startPhoneMic()
	case "mic-stop":
		d.phoneMic.stop()
	case "mic-copy":
		d.copyPhoneMicLink()
	case "remote-pause", "remote-resume":
		if d.server == nil || d.server.SetRemoteControlPaused(r.ID, r.Action == "remote-pause") != nil {
			s.remoteFeedback = d.text("Phiên của điện thoại đã hết. Mở lại StatHop trên điện thoại.", "The phone session ended. Reopen StatHop on the phone.")
		}
	case "remote-border", "remote-idle":
		next := d.remote
		if r.Action == "remote-border" {
			if r.Value != "on" && r.Value != "off" {
				return
			}
			next.Border = r.Value == "on"
		} else {
			minutes, err := strconv.Atoi(r.Value)
			if err != nil || !validRemoteIdle(minutes) {
				return
			}
			next.IdleMinutes = minutes
		}
		if err := writeOverviewJSON(remoteSettingsPath(), next); err != nil {
			s.remoteFeedback = d.text("Không lưu được thiết lập điều khiển.", "Could not save remote control settings.")
			return
		}
		d.remote = next
		if d.server != nil {
			d.server.SetTrackpadIdleTimeout(time.Duration(next.IdleMinutes) * time.Minute)
		}
	case "trackpad-setting":
		next := d.remote
		p := &next.Trackpad
		switch r.Key {
		case "speed":
			value, err := strconv.ParseFloat(r.Value, 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0.5 || value > 3 {
				return
			}
			p.Speed = value
			p.SpeedRevision++
		case "acceleration", "naturalScroll", "vibrate", "holdDrag":
			if r.Value != "true" && r.Value != "false" {
				return
			}
			value := r.Value == "true"
			switch r.Key {
			case "acceleration":
				p.Acceleration = value
			case "naturalScroll":
				p.NaturalScroll = value
			case "vibrate":
				p.Vibrate = value
			case "holdDrag":
				p.HoldDrag = value
			}
		case "twoFinger":
			if !slices.Contains([]string{"right", "left", "off"}, r.Value) {
				return
			}
			p.TwoFinger = r.Value
		case "swipeHorizontal":
			if !slices.Contains([]string{"switch", "off"}, r.Value) {
				return
			}
			p.SwipeHorizontal = r.Value
		case "swipeUp":
			if !slices.Contains([]string{"task-view", "off"}, r.Value) {
				return
			}
			p.SwipeUp = r.Value
		default:
			return
		}
		if err := writeOverviewJSON(remoteSettingsPath(), next); err != nil {
			s.remoteFeedback = d.text("Không lưu được thiết lập điều khiển.", "Could not save remote control settings.")
			return
		}
		d.remote = next
		if d.server != nil {
			d.server.SetTrackpadPreferences(next.Trackpad)
		}
	case "media-setting":
		next := d.remote
		var choices []mediaChoice
		switch r.Key {
		case "source":
			choices = s.mediaSources
		case "device":
			choices = s.mediaDevices
		case "cover":
			if r.Value != "true" && r.Value != "false" {
				return
			}
		default:
			return
		}
		if r.Key != "cover" && r.Value != "" && !slices.ContainsFunc(choices, func(c mediaChoice) bool { return c.ID == r.Value }) {
			s.remoteFeedback = d.text("Nguồn vừa ngắt kết nối.", "The selected source is unavailable.")
			return
		}
		if r.Key == "source" {
			next.MediaSource = r.Value
		} else if r.Key == "device" {
			next.MediaDevice = r.Value
		} else {
			next.MediaCover = r.Value == "true"
		}
		if err := writeOverviewJSON(remoteSettingsPath(), next); err != nil {
			s.remoteFeedback = d.text("Không lưu được thiết lập Media.", "Could not save Media settings.")
			return
		}
		d.remote = next
		d.remoteMedia.configure(next.MediaSource, next.MediaDevice, next.MediaCover)
	case "screen-setting":
		next := d.remote
		switch r.Key {
		case "enabled", "viewOnly", "alwaysAsk":
			if r.Value != "true" && r.Value != "false" {
				return
			}
			value := r.Value == "true"
			switch r.Key {
			case "enabled":
				next.Screen.Enabled = value
			case "viewOnly":
				next.Screen.ViewOnly = value
			case "alwaysAsk":
				next.Screen.AlwaysAsk = value
			}
		case "idle":
			minutes, err := strconv.Atoi(r.Value)
			if err != nil {
				return
			}
			next.Screen.IdleMinutes = minutes
		case "detail":
			next.Screen.Detail = r.Value
		default:
			return
		}
		if !next.Screen.valid() {
			return
		}
		if err := writeOverviewJSON(remoteSettingsPath(), next); err != nil {
			s.remoteFeedback = d.text("Không lưu được thiết lập xem màn hình.", "Could not save the screen viewing settings.")
			return
		}
		d.remote = next
		d.screen.configure(next.Screen)
		if d.server != nil {
			d.server.ApplyScreenSettings()
		}
	case "screen-stop":
		if d.server != nil {
			d.server.StopScreen()
		}
	case "screen-forget":
		if d.remembered == nil || d.remembered.ForgetScreenTrust() != nil {
			s.remoteFeedback = d.text("Không lưu được thiết lập xem màn hình.", "Could not save the screen viewing settings.")
		}
	case "system-setting":
		action := receiver.MediaAction(r.Key)
		if !slices.Contains(remoteSystemActions, action) || (r.Value != "true" && r.Value != "false") {
			return
		}
		next := d.remote
		next.System = make(map[receiver.MediaAction]bool, len(d.remote.System)+1)
		for key, value := range d.remote.System {
			next.System[key] = value
		}
		next.System[action] = r.Value == "true"
		if err := writeOverviewJSON(remoteSettingsPath(), next); err != nil {
			s.remoteFeedback = d.text("Không lưu được thao tác hệ thống.", "Could not save system actions.")
			return
		}
		d.remote = next
		d.remoteMedia.setSystem(next.System)
	}
	d.refreshRemoteBorder()
}
