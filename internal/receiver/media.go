package receiver

import (
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"syncvoice/internal/running"
)

type MediaAction string

const (
	MediaPrevious       MediaAction = "previous"
	MediaPlayPause      MediaAction = "play_pause"
	MediaNext           MediaAction = "next"
	MediaVolumeUp       MediaAction = "volume_up"
	MediaVolumeDown     MediaAction = "volume_down"
	MediaMute           MediaAction = "mute"
	MediaUnmute         MediaAction = "unmute"
	MediaMicMute        MediaAction = "mic_mute"
	MediaMicUnmute      MediaAction = "mic_unmute"
	MediaLaunchApp      MediaAction = "launch_app"
	MediaSeek           MediaAction = "seek"
	MediaSystemLock     MediaAction = "system_lock"
	MediaSystemDesktop  MediaAction = "system_desktop"
	MediaSystemSleep    MediaAction = "system_sleep"
	MediaSystemShutdown MediaAction = "system_shutdown"
	MediaSystemCapture  MediaAction = "system_capture"
	MediaSystemMute     MediaAction = "system_mute"
	MediaSystemMic      MediaAction = "system_mic"
	// MediaSystemShutdownLater shuts down after the running scripts ended.
	MediaSystemShutdownLater MediaAction = "system_shutdown_later"
	// Offered only while a shutdown requested in StatHop waits or counts down.
	MediaSystemCancelShutdown MediaAction = "system_cancel_shutdown"
)

type MediaApp struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Color   string `json:"color,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
	// Glyph names a built-in picture for entries without a Windows icon.
	Glyph string `json:"glyph,omitempty"`
}

type MediaLaunchResult string

const (
	MediaLaunchRequested MediaLaunchResult = "launch_requested"
	MediaAppUnavailable  MediaLaunchResult = "app_unavailable"
	MediaLaunchFailed    MediaLaunchResult = "launch_failed"
)

type MediaOptions struct {
	Playback        func(MediaAction) bool
	NowPlayingTitle func() string
	NowPlaying      func() MediaTrack
	Seek            func(int64) bool
	Cover           func() ([]byte, string)
	SystemAvailable func(MediaAction) bool
	System          func(MediaAction) bool
	// ShutdownIn returns the time left before a requested shutdown, or zero.
	ShutdownIn func() time.Duration
	// ShutdownLater waits for every running script except those with the given
	// IDs and then shuts down. ShutdownWait returns nil when nothing is planned.
	ShutdownLater func(except []string) bool
	ShutdownWait  func() *running.Wait
	Capture       func() []byte
	// Running lists what is open, for a phone that is about to shut the PC down.
	Running func() (running.Report, error)
	// Audio reads the default output for an empty action. Volume and mute actions return the resulting state.
	Audio func(MediaAction) (MediaAudioState, bool)
	// Microphone reports whether the PC's microphones are muted, after muting or
	// unmuting them for an action. It fails without a microphone.
	Microphone func(MediaAction) (muted, ok bool)
	Apps       func() []MediaApp
	Icon       func(id string) []byte
	Launch     func(id string) MediaLaunchResult
}

type MediaTrack struct {
	Title             string `json:"title,omitempty"`
	Artist            string `json:"artist,omitempty"`
	Playback          string `json:"playbackState,omitempty"`
	Position          int64  `json:"position,omitempty"`
	HasPosition       bool   `json:"-"`
	Duration          int64  `json:"duration,omitempty"`
	CanSeek           bool   `json:"canSeek,omitempty"`
	PlaybackAvailable bool   `json:"playbackAvailable"`
}

type MediaAudioState struct {
	Volume int  `json:"volume"`
	Muted  bool `json:"muted"`
}

func (o MediaOptions) available() bool {
	return o.Playback != nil || o.NowPlayingTitle != nil || o.NowPlaying != nil || o.Audio != nil || o.canLaunch()
}

func (o MediaOptions) microphoneAllowed() bool {
	return o.Microphone != nil && o.SystemAvailable != nil && o.SystemAvailable(MediaSystemMic)
}

func (o MediaOptions) canLaunch() bool { return o.Apps != nil && o.Launch != nil }

type mediaCommand struct {
	Sequence  uint64      `json:"sequence"`
	Action    MediaAction `json:"action"`
	AppID     string      `json:"appId,omitempty"`
	Confirmed bool        `json:"confirmed,omitempty"`
	Position  int64       `json:"position,omitempty"`
	Except    string      `json:"except,omitempty"` // IDs of scripts, with commas between
}

type mediaResponse struct {
	Result string `json:"result"`
	Next   uint64 `json:"next"`
	*MediaAudioState
	MicMuted *bool `json:"micMuted,omitempty"`
}

type mediaState struct {
	last            mediaCommand
	receipt         mediaResponse
	inFlight        *mediaCommand
	capture         []byte
	captureSequence uint64
}

// lockMedia returns a paired phone with s.mu held when the feature is available.
func (s *Server) lockMedia(w http.ResponseWriter, r *http.Request) *phoneSession {
	s.mu.Lock()
	phone := s.sessionLocked(bearerToken(r))
	if phone == nil || phone.disconnected || s.closed {
		s.mu.Unlock()
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return nil
	}
	if phone.access&(UseMedia|OpenApps) == 0 {
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return nil
	}
	if !s.remoteRequestInLAN(r) {
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, errorInfo{"lan_required"})
		return nil
	}
	if !s.options.Media.available() {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, errorInfo{"media_unavailable"})
		return nil
	}
	return phone
}

func (s *Server) mediaInfo(w http.ResponseWriter, r *http.Request) {
	phone := s.lockMedia(w, r)
	if phone == nil {
		return
	}
	allowMedia, allowApps := phone.access.Has(UseMedia), phone.access.Has(OpenApps)
	allowInput := phone.access.Has(UseInput)
	paused := phone.controlPaused
	next := phone.media.last.Sequence + 1
	s.mu.Unlock()
	options := s.options.Media
	info := struct {
		Playback      bool                 `json:"playback"`
		Title         string               `json:"title,omitempty"`
		Artist        string               `json:"artist,omitempty"`
		PlaybackState string               `json:"playbackState,omitempty"`
		Position      *int64               `json:"position,omitempty"`
		Duration      int64                `json:"duration,omitempty"`
		CanSeek       bool                 `json:"canSeek,omitempty"`
		System        map[MediaAction]bool `json:"system,omitempty"`
		ShutdownIn    int                  `json:"shutdownIn,omitempty"`
		ShutdownWait  *running.Wait        `json:"shutdownWait,omitempty"`
		MuteShortcut  *bool                `json:"muteShortcut,omitempty"`
		MicMuted      *bool                `json:"micMuted,omitempty"`
		Paused        bool                 `json:"paused,omitempty"`
		*MediaAudioState
		Next uint64      `json:"next"`
		Apps *[]MediaApp `json:"apps,omitempty"`
	}{Playback: allowMedia && options.Playback != nil, Paused: paused, Next: next}
	if allowMedia && options.SystemAvailable != nil {
		value := options.SystemAvailable(MediaSystemMute)
		info.MuteShortcut = &value
	}
	if allowMedia && options.microphoneAllowed() {
		if muted, ok := options.Microphone(""); ok {
			info.MicMuted = &muted
		}
	}
	if allowInput && options.SystemAvailable != nil && options.System != nil {
		info.System = make(map[MediaAction]bool)
		for _, action := range []MediaAction{MediaSystemLock, MediaSystemDesktop, MediaSystemSleep, MediaSystemShutdown, MediaSystemCapture} {
			info.System[action] = options.SystemAvailable(action)
		}
		if options.ShutdownIn != nil {
			info.ShutdownIn = int((options.ShutdownIn() + time.Second - 1) / time.Second)
			info.System[MediaSystemCancelShutdown] = info.ShutdownIn > 0
		}
		if options.ShutdownLater != nil && options.ShutdownWait != nil {
			info.System[MediaSystemShutdownLater] = info.System[MediaSystemShutdown]
			info.ShutdownWait = options.ShutdownWait()
			if info.ShutdownWait != nil {
				info.System[MediaSystemCancelShutdown] = true
			}
		}
	}
	if allowMedia && options.NowPlaying != nil {
		track := options.NowPlaying()
		s.mu.Lock()
		if !s.closed && !phone.disconnected && phone.access.Has(UseMedia) {
			info.Title, info.Artist, info.PlaybackState = track.Title, track.Artist, track.Playback
			if track.HasPosition || track.Position > 0 {
				value := track.Position
				info.Position = &value
			}
			info.Duration, info.CanSeek = track.Duration, track.CanSeek && options.Seek != nil
			info.Playback = info.Playback && track.PlaybackAvailable
		}
		s.mu.Unlock()
	}
	if allowMedia && options.NowPlayingTitle != nil {
		title := strings.Join(strings.Fields(options.NowPlayingTitle()), " ")
		if chars := []rune(title); len(chars) > 512 {
			title = string(chars[:511]) + "\u2026"
		}
		s.mu.Lock()
		if !s.closed && !phone.disconnected && phone.access.Has(UseMedia) {
			info.Title = title
		}
		s.mu.Unlock()
	}
	if allowMedia && options.Audio != nil {
		if audio, ok := options.Audio(""); ok {
			info.MediaAudioState = &audio
		}
	}
	if allowApps && options.canLaunch() {
		apps := options.Apps()
		if apps == nil {
			apps = []MediaApp{}
		}
		info.Apps = &apps
	}
	writeJSON(w, http.StatusOK, info)
}

// mediaRunning lists the open apps and scripts for a phone that may lock, sleep
// or shut down the PC.
func (s *Server) mediaRunning(w http.ResponseWriter, r *http.Request) {
	phone := s.lockMedia(w, r)
	if phone == nil {
		return
	}
	allowed, paused := phone.access.Has(UseInput), phone.controlPaused
	s.mu.Unlock()
	options := s.options.Media
	switch {
	case !allowed || paused:
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return
	case options.Running == nil || options.SystemAvailable == nil ||
		!options.SystemAvailable(MediaSystemLock) && !options.SystemAvailable(MediaSystemSleep) && !options.SystemAvailable(MediaSystemShutdown):
		writeJSON(w, http.StatusNotFound, errorInfo{"running_unavailable"})
		return
	}
	report, err := options.Running()
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errorInfo{"running_unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) mediaAction(w http.ResponseWriter, r *http.Request) {
	var command mediaCommand
	if !readJSON(w, r, &command) {
		return
	}
	if command.Sequence == 0 || !validMediaCommand(command) {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	phone := s.lockMedia(w, r)
	if phone == nil {
		return
	}
	required := mediaActionAccess(command.Action)
	if !phone.access.Has(required) {
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return
	}
	state := &phone.media
	if command == state.last {
		receipt := state.receipt
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, receipt)
		return
	}
	if phone.controlPaused {
		next := state.last.Sequence + 1
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, mediaResponse{Result: "control_paused", Next: next})
		return
	}
	if command.Action == MediaSystemSleep || command.Action == MediaSystemShutdown || command.Action == MediaSystemShutdownLater || command.Action == MediaSystemCapture {
		if !command.Confirmed {
			next := state.last.Sequence + 1
			s.mu.Unlock()
			writeJSON(w, http.StatusForbidden, mediaResponse{Result: "confirmation_required", Next: next})
			return
		}
	}
	if isSystemAction(command.Action) && (s.options.Media.SystemAvailable == nil || !s.options.Media.SystemAvailable(command.Action)) {
		next := state.last.Sequence + 1
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, mediaResponse{Result: "unavailable", Next: next})
		return
	}
	if command.Action == MediaLaunchApp && !command.Confirmed && s.options.Media.Apps != nil {
		for _, app := range s.options.Media.Apps() {
			if app.ID == command.AppID && app.Confirm {
				next := state.last.Sequence + 1
				s.mu.Unlock()
				writeJSON(w, http.StatusForbidden, mediaResponse{Result: "confirmation_required", Next: next})
				return
			}
		}
	}
	if command.Sequence == state.last.Sequence || state.inFlight != nil && command.Sequence == state.inFlight.Sequence && command != *state.inFlight {
		next := state.last.Sequence + 1
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, mediaResponse{Result: "conflict", Next: next})
		return
	}
	if state.inFlight != nil || command.Sequence != state.last.Sequence+1 {
		response, status := state.status(command.Sequence)
		s.mu.Unlock()
		writeJSON(w, status, response)
		return
	}
	if r.Context().Err() != nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusRequestTimeout, mediaResponse{Result: "not_started", Next: command.Sequence})
		return
	}
	state.inFlight = &command
	s.mu.Unlock()

	var captured []byte
	response := mediaResponse{}
	if command.Action == MediaSystemCapture && s.options.Media.Capture != nil {
		captured = s.options.Media.Capture()
		if len(captured) > 0 && len(captured) <= 32*1024*1024 {
			response.Result = "captured"
		} else {
			captured = nil
			response.Result = "unavailable"
		}
	} else {
		response = s.options.Media.apply(command)
	}
	response.Next = command.Sequence + 1
	s.mu.Lock()
	state.last, state.receipt, state.inFlight = command, response, nil
	if command.Action == MediaSystemCapture {
		state.capture, state.captureSequence = captured, command.Sequence
	}
	switch response.Result {
	case "requested", "captured", "volume_changed", "mute_changed", "mic_changed", string(MediaLaunchRequested):
		if !phone.controlPaused && !phone.disconnected && phone.access.Has(required) {
			phone.controlUntil = time.Now().Add(1500 * time.Millisecond)
		}
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, response)
}

func mediaActionAccess(action MediaAction) Access {
	if isSystemAction(action) {
		return UseInput
	}
	if action == MediaLaunchApp {
		return OpenApps
	}
	return UseMedia
}

func isSystemAction(action MediaAction) bool {
	switch action {
	case MediaSystemLock, MediaSystemDesktop, MediaSystemSleep, MediaSystemShutdown, MediaSystemShutdownLater, MediaSystemCancelShutdown, MediaSystemCapture:
		return true
	}
	return false
}

func validMediaID(id string) bool {
	if len(id) != 32 {
		return false
	}
	var decoded [16]byte
	_, err := hex.Decode(decoded[:], []byte(id))
	return err == nil
}

func validScriptIDs(list string) bool {
	return len(list) <= 4096 && strings.Trim(list, "0123456789abcdef-,") == ""
}

func validMediaCommand(command mediaCommand) bool {
	if command.Except != "" && command.Action != MediaSystemShutdownLater {
		return false
	}
	switch command.Action {
	case MediaPrevious, MediaPlayPause, MediaNext, MediaVolumeUp, MediaVolumeDown, MediaMute, MediaUnmute, MediaMicMute, MediaMicUnmute:
		return command.AppID == "" && command.Position == 0
	case MediaLaunchApp:
		return validMediaID(command.AppID) && command.Position == 0
	case MediaSeek:
		return command.AppID == "" && command.Position >= 0 && command.Position <= 7*24*3600
	case MediaSystemLock, MediaSystemDesktop, MediaSystemSleep, MediaSystemShutdown, MediaSystemCancelShutdown, MediaSystemCapture:
		return command.AppID == "" && command.Position == 0
	case MediaSystemShutdownLater:
		return command.AppID == "" && command.Position == 0 && validScriptIDs(command.Except)
	default:
		return false
	}
}

func (s *Server) mediaCapture(w http.ResponseWriter, r *http.Request) {
	phone := s.lockMedia(w, r)
	if phone == nil {
		return
	}
	sequence, err := strconv.ParseUint(r.PathValue("sequence"), 10, 64)
	if err != nil || !phone.access.Has(UseInput) || phone.controlPaused || sequence == 0 || sequence != phone.media.captureSequence || s.options.Media.SystemAvailable == nil || !s.options.Media.SystemAvailable(MediaSystemCapture) {
		s.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	data := phone.media.capture
	s.mu.Unlock()
	if len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", `attachment; filename="StatHop-screenshot.png"`)
	w.Write(data)
}

func (o MediaOptions) apply(command mediaCommand) mediaResponse {
	switch command.Action {
	case MediaPrevious, MediaPlayPause, MediaNext:
		if o.Playback != nil && o.Playback(command.Action) {
			return mediaResponse{Result: "requested"}
		}
	case MediaVolumeUp, MediaVolumeDown, MediaMute, MediaUnmute:
		if o.Audio != nil {
			if audio, ok := o.Audio(command.Action); ok {
				result := "volume_changed"
				if command.Action == MediaMute || command.Action == MediaUnmute {
					result = "mute_changed"
				}
				return mediaResponse{Result: result, MediaAudioState: &audio}
			}
		}
	case MediaMicMute, MediaMicUnmute:
		if o.microphoneAllowed() {
			if muted, ok := o.Microphone(command.Action); ok {
				return mediaResponse{Result: "mic_changed", MicMuted: &muted}
			}
		}
	case MediaLaunchApp:
		if o.canLaunch() {
			return mediaResponse{Result: string(o.Launch(command.AppID))}
		}
	case MediaSeek:
		if o.Seek != nil && o.Seek(command.Position) {
			return mediaResponse{Result: "requested"}
		}
	case MediaSystemLock, MediaSystemDesktop, MediaSystemSleep, MediaSystemShutdown, MediaSystemCancelShutdown:
		if o.System != nil && o.System(command.Action) {
			return mediaResponse{Result: "requested"}
		}
	case MediaSystemShutdownLater:
		if o.ShutdownLater != nil && o.ShutdownLater(strings.FieldsFunc(command.Except, func(r rune) bool { return r == ',' })) {
			return mediaResponse{Result: "requested"}
		}
	}
	return mediaResponse{Result: "unavailable"}
}

func (s *Server) mediaAppIcon(w http.ResponseWriter, r *http.Request) {
	phone := s.lockMedia(w, r)
	if phone == nil {
		return
	}
	allowed := phone.access.Has(OpenApps)
	s.mu.Unlock()
	if !allowed {
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return
	}
	id := r.PathValue("id")
	if options := s.options.Media; options.canLaunch() && options.Icon != nil && validMediaID(id) {
		if data := options.Icon(id); len(data) != 0 {
			w.Header().Set("Content-Type", "image/png")
			w.Write(data)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) mediaCover(w http.ResponseWriter, r *http.Request) {
	phone := s.lockMedia(w, r)
	if phone == nil {
		return
	}
	allowed := phone.access.Has(UseMedia)
	s.mu.Unlock()
	if !allowed {
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return
	}
	if s.options.Media.Cover == nil {
		http.NotFound(w, r)
		return
	}
	data, contentType := s.options.Media.Cover()
	s.mu.Lock()
	allowed = !s.closed && !phone.disconnected && phone.access.Has(UseMedia)
	s.mu.Unlock()
	if !allowed {
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return
	}
	if len(data) == 0 || len(data) > 2*1024*1024 || (contentType != "image/png" && contentType != "image/jpeg" && contentType != "image/gif" && contentType != "image/webp") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Write(data)
}

func (s *Server) mediaActionStatus(w http.ResponseWriter, r *http.Request) {
	sequence, err := strconv.ParseUint(r.PathValue("sequence"), 10, 64)
	if err != nil || sequence == 0 {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	phone := s.lockMedia(w, r)
	if phone == nil {
		return
	}
	response, status := phone.media.status(sequence)
	s.mu.Unlock()
	writeJSON(w, status, response)
}

func (s *mediaState) status(sequence uint64) (mediaResponse, int) {
	next := s.last.Sequence + 1
	switch {
	case sequence == s.last.Sequence:
		return s.receipt, http.StatusOK
	case s.inFlight != nil && sequence == s.inFlight.Sequence:
		return mediaResponse{Result: "processing", Next: next}, http.StatusAccepted
	case sequence == next:
		return mediaResponse{Result: "not_started", Next: next}, http.StatusNotFound
	default:
		return mediaResponse{Result: "conflict", Next: next}, http.StatusConflict
	}
}
