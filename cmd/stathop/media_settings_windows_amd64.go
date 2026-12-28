package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"stathop/internal/receiver"
	"stathop/internal/running"
	"stathop/internal/userdata"
)

type windowsMediaSettings struct {
	mu       sync.RWMutex
	path     string
	selected []windowsMediaApp
	// Icons are kept by iconSource. iconRevision tells the page when to redraw.
	icons        map[string]shortcutIcon
	iconLoads    map[string]chan struct{}
	iconRevision int
	readIcon     func(windowsMediaApp) []byte
}

func openWindowsMediaSettings() *windowsMediaSettings {
	path := ""
	if config, err := userdata.Settings(); err == nil {
		path = filepath.Join(config, "media-apps.json")
	}
	return loadWindowsMediaSettings(path)
}

func loadWindowsMediaSettings(path string) *windowsMediaSettings {
	settings := &windowsMediaSettings{path: path, icons: make(map[string]shortcutIcon), iconLoads: make(map[string]chan struct{}), readIcon: readShortcutIcon}
	if data, err := os.ReadFile(path); err == nil {
		var apps []windowsMediaApp
		if json.Unmarshal(data, &apps) == nil {
			settings.selected = apps
		}
	}
	return settings
}

func (s *windowsMediaSettings) save(apps []windowsMediaApp) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return errors.New("user configuration directory unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".media-apps-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	writeErr := json.NewEncoder(temp).Encode(apps)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), s.path); err != nil {
		return err
	}
	s.selected = slices.Clone(apps)
	s.dropUnusedIcons()
	return nil
}

func (s *windowsMediaSettings) apps() []receiver.MediaApp {
	s.mu.RLock()
	defer s.mu.RUnlock()
	apps := make([]receiver.MediaApp, 0, len(s.selected))
	for _, app := range s.selected {
		apps = append(apps, receiver.MediaApp{ID: app.id(), Name: app.Name, Color: app.Color, Confirm: app.Confirm, Glyph: app.glyph()})
	}
	return apps
}

// selectedApp uses the caller's read or write lock.
func (s *windowsMediaSettings) selectedApp(id string) (windowsMediaApp, bool) {
	for _, app := range s.selected {
		if app.id() == id {
			return app, true
		}
	}
	return windowsMediaApp{}, false
}

func (s *windowsMediaSettings) launch(id string) receiver.MediaLaunchResult {
	s.mu.RLock()
	app, found := s.selectedApp(id)
	s.mu.RUnlock()
	if !found {
		return receiver.MediaAppUnavailable
	}
	if err := launchShortcut(app); err != nil {
		return receiver.MediaLaunchFailed
	}
	return receiver.MediaLaunchRequested
}

func (s *windowsMediaSettings) mediaOptions(editor *windowsEditTracker, settings *remoteMedia, open func() (running.Report, error), private func() bool) receiver.MediaOptions {
	return receiver.MediaOptions{
		Playback: func(action receiver.MediaAction) bool { return settings.play(editor, action) },
		Audio: func(action receiver.MediaAction) (receiver.MediaAudioState, bool) {
			_, device := settings.selected()
			return windowsAudioDevice(device, action)
		},
		Microphone: settings.microphones.windows,
		NowPlaying: func() receiver.MediaTrack {
			source, _ := settings.selected()
			track := readWindowsMedia(source)
			return receiver.MediaTrack{Title: track.Title, Artist: track.Artist, Playback: track.Playback, Position: track.Position, HasPosition: track.HasPosition, Duration: track.Duration, CanSeek: track.CanSeek, PlaybackAvailable: source == "" || track.Source != ""}
		},
		Seek:            settings.seek,
		Cover:           settings.cover,
		SystemAvailable: settings.systemAllowed,
		System:          settings.runSystem,
		ShutdownIn:      settings.shutdownIn,
		ShutdownLater:   settings.shutdownLater,
		ShutdownWait: func() *running.Wait {
			wait := settings.shutdownWait()
			if wait != nil && private() {
				wait.Scripts = running.Report{Scripts: wait.Scripts}.Private().Scripts
			}
			return wait
		},
		Capture: captureRemoteScreen,
		Running: open,
		Apps:    s.apps, Icon: s.icon, Launch: s.launch,
	}
}
