package receiver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"syncvoice/internal/running"
)

func TestMediaShortcutRequiresConfiguredConfirmation(t *testing.T) {
	s := newServer(testAddress, "PC", nil, nil)
	defer s.Close()
	id := strings.Repeat("a", 32)
	launched := 0
	s.options.Media = MediaOptions{
		Apps:   func() []MediaApp { return []MediaApp{{ID: id, Name: "Example", Confirm: true}} },
		Launch: func(string) MediaLaunchResult { launched++; return MediaLaunchRequested },
	}
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	plain := `{"sequence":1,"action":"launch_app","appId":"` + id + `"}`
	assertStatus(t, request(s, http.MethodPost, "/api/media/actions", phoneToken, plain), http.StatusForbidden)
	if launched != 0 {
		t.Fatal("unconfirmed shortcut executed")
	}
	confirmed := `{"sequence":1,"action":"launch_app","appId":"` + id + `","confirmed":true}`
	assertStatus(t, request(s, http.MethodPost, "/api/media/actions", phoneToken, confirmed), http.StatusOK)
	assertStatus(t, request(s, http.MethodPost, "/api/media/actions", phoneToken, confirmed), http.StatusOK)
	if launched != 1 {
		t.Fatalf("confirmed shortcut executed %d times", launched)
	}
}

func TestMediaTrackCoverAndSeekHonorPermissions(t *testing.T) {
	s := newServer(testAddress, "PC", nil, nil)
	defer s.Close()
	seeks := 0
	s.options.Media = MediaOptions{
		NowPlaying: func() MediaTrack {
			return MediaTrack{Title: "Song", Artist: "Artist", Playback: "playing", Position: 15, Duration: 90, CanSeek: true, PlaybackAvailable: true}
		},
		Playback: func(MediaAction) bool { return true },
		Seek:     func(position int64) bool { seeks++; return position == 30 },
		Cover:    func() ([]byte, string) { return []byte("sample"), "image/png" },
		Apps:     func() []MediaApp { return nil }, Launch: func(string) MediaLaunchResult { return MediaAppUnavailable },
	}
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	id := s.Devices()[0].ID
	if err := s.SetDeviceAccess(id, OpenApps); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, request(s, "GET", "/api/media/cover", phoneToken, ""), http.StatusForbidden)
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, `{"sequence":1,"action":"seek","position":30}`), http.StatusForbidden)
	if seeks != 0 {
		t.Fatal("seek ran without Media permission")
	}
	if err := s.SetDeviceAccess(id, UseMedia); err != nil {
		t.Fatal(err)
	}
	info := request(s, "GET", "/api/media", phoneToken, "")
	if info.Code != http.StatusOK || !strings.Contains(info.Body.String(), `"artist":"Artist"`) || !strings.Contains(info.Body.String(), `"canSeek":true`) {
		t.Fatal(info.Body.String())
	}
	cover := request(s, "GET", "/api/media/cover", phoneToken, "")
	if cover.Code != http.StatusOK || cover.Header().Get("Content-Type") != "image/png" {
		t.Fatal(cover.Code, cover.Header())
	}
	seek := `{"sequence":1,"action":"seek","position":30}`
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, seek), http.StatusOK)
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, seek), http.StatusOK)
	if seeks != 1 {
		t.Fatalf("seek replayed %d times", seeks)
	}
}

func TestSystemCaptureRequiresPermissionConfirmationAndNoReplay(t *testing.T) {
	s := newServer(testAddress, "PC", nil, nil)
	defer s.Close()
	captures := 0
	allowed := true
	s.options.Media = MediaOptions{
		Playback:        func(MediaAction) bool { return true },
		SystemAvailable: func(action MediaAction) bool { return allowed && action == MediaSystemCapture },
		System:          func(MediaAction) bool { return false },
		Capture:         func() []byte { captures++; return []byte("fake-png") },
	}
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	id := s.Devices()[0].ID
	if err := s.SetDeviceAccess(id, UseMedia); err != nil {
		t.Fatal(err)
	}
	confirmed := `{"sequence":1,"action":"system_capture","confirmed":true}`
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, confirmed), http.StatusForbidden)
	if err := s.SetDeviceAccess(id, UseMedia|UseInput); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, `{"sequence":1,"action":"system_capture"}`), http.StatusForbidden)
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, confirmed), http.StatusOK)
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, confirmed), http.StatusOK)
	if captures != 1 {
		t.Fatalf("capture count %d", captures)
	}
	assertStatus(t, request(s, "GET", "/api/media/capture/1", phoneToken, ""), http.StatusOK)
	allowed = false
	assertStatus(t, request(s, "GET", "/api/media/capture/1", phoneToken, ""), http.StatusNotFound)
}

func TestShutdownCanBeCancelledOnlyWhileItCountsDown(t *testing.T) {
	s := newServer(testAddress, "PC", nil, nil)
	defer s.Close()
	left := time.Duration(0)
	var actions []MediaAction
	s.options.Media = MediaOptions{
		Playback: func(MediaAction) bool { return true },
		SystemAvailable: func(action MediaAction) bool {
			return action == MediaSystemShutdown || action == MediaSystemCancelShutdown && left > 0
		},
		System: func(action MediaAction) bool {
			actions = append(actions, action)
			left = 0
			if action == MediaSystemShutdown {
				left = 29500 * time.Millisecond
			}
			return true
		},
		ShutdownIn: func() time.Duration { return left },
	}
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	id := s.Devices()[0].ID
	if err := s.SetDeviceAccess(id, UseMedia|UseInput); err != nil {
		t.Fatal(err)
	}
	info := func(want string) {
		t.Helper()
		if body := request(s, "GET", "/api/media", phoneToken, "").Body.String(); !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
	info(`"system_cancel_shutdown":false`)
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, `{"sequence":1,"action":"system_cancel_shutdown"}`), http.StatusForbidden)
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, `{"sequence":1,"action":"system_shutdown"}`), http.StatusForbidden)
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, `{"sequence":1,"action":"system_shutdown","confirmed":true}`), http.StatusOK)
	info(`"system_cancel_shutdown":true`)
	info(`"shutdownIn":30`)
	if err := s.SetDeviceAccess(id, UseMedia); err != nil {
		t.Fatal(err)
	}
	if body := request(s, "GET", "/api/media", phoneToken, "").Body.String(); strings.Contains(body, "shutdown") {
		t.Fatalf("a phone without input access sees %s", body)
	}
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, `{"sequence":2,"action":"system_cancel_shutdown"}`), http.StatusForbidden)
	if err := s.SetDeviceAccess(id, UseMedia|UseInput); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, `{"sequence":2,"action":"system_cancel_shutdown"}`), http.StatusOK)
	info(`"system_cancel_shutdown":false`)
	if len(actions) != 2 || actions[1] != MediaSystemCancelShutdown {
		t.Fatal(actions)
	}
}

func TestShutdownAfterScripts(t *testing.T) {
	s := newServer(testAddress, "PC", nil, nil)
	defer s.Close()
	var wait *running.Wait
	var except []string
	s.options.Media = MediaOptions{
		Playback:        func(MediaAction) bool { return true },
		SystemAvailable: func(MediaAction) bool { return true },
		System:          func(MediaAction) bool { wait = nil; return true },
		ShutdownIn:      func() time.Duration { return 0 },
		ShutdownLater: func(ids []string) bool {
			except, wait = ids, &running.Wait{Count: 1, Scripts: []running.Script{{Name: "job.py"}}}
			return true
		},
		ShutdownWait: func() *running.Wait { return wait },
	}
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	if err := s.SetDeviceAccess(s.Devices()[0].ID, UseMedia|UseInput); err != nil {
		t.Fatal(err)
	}
	act := func(body string, status int) {
		t.Helper()
		assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, body), status)
	}
	if body := request(s, "GET", "/api/media", phoneToken, "").Body.String(); !strings.Contains(body, `"system_shutdown_later":true`) || strings.Contains(body, "shutdownWait") {
		t.Fatal(body)
	}
	act(`{"sequence":1,"action":"system_shutdown_later"}`, http.StatusForbidden) // not confirmed
	act(`{"sequence":1,"action":"system_shutdown_later","confirmed":true,"except":"x y"}`, http.StatusBadRequest)
	act(`{"sequence":1,"action":"system_shutdown","confirmed":true,"except":"a1-2"}`, http.StatusBadRequest)
	if wait != nil {
		t.Fatal("a refused request was planned")
	}
	act(`{"sequence":1,"action":"system_shutdown_later","confirmed":true,"except":"a1-2,b3-4"}`, http.StatusOK)
	if len(except) != 2 || except[1] != "b3-4" {
		t.Fatal(except)
	}
	if body := request(s, "GET", "/api/media", phoneToken, "").Body.String(); !strings.Contains(body, `"shutdownWait":{"count":1,"scripts":[{"name":"job.py"}]}`) || !strings.Contains(body, `"system_cancel_shutdown":true`) {
		t.Fatal(body)
	}
	act(`{"sequence":2,"action":"system_cancel_shutdown"}`, http.StatusOK)
	if wait != nil {
		t.Fatal("the plan was not cancelled")
	}
}

func TestMediaUsesPairedSessionsAndReplaysCompletedActions(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	appID, otherID := strings.Repeat("a", 32), strings.Repeat("b", 32)
	phone, second := strings.Repeat("a", 32), strings.Repeat("b", 32)
	launches := 0
	audio := MediaAudioState{Volume: 48}
	server.options.Media = MediaOptions{
		Playback: func(action MediaAction) bool { return action == MediaNext },
		Audio: func(action MediaAction) (MediaAudioState, bool) {
			switch action {
			case MediaVolumeUp:
				audio.Volume += 2
			case MediaMute:
				audio.Muted = true
			case MediaUnmute:
				audio.Muted = false
			}
			return audio, true
		},
		Apps: func() []MediaApp { return []MediaApp{{ID: appID, Name: "Máy tính"}} },
		Icon: func(id string) []byte {
			if id == appID {
				return []byte("sample icon")
			}
			return nil
		},
		Launch: func(id string) MediaLaunchResult {
			if id != appID {
				return MediaAppUnavailable
			}
			launches++
			return MediaLaunchRequested
		},
	}
	post := func(token string, cmd mediaCommand, code int, result string) mediaResponse {
		t.Helper()
		body, err := json.Marshal(cmd)
		if err != nil {
			t.Fatal(err)
		}
		reply := request(server, http.MethodPost, "/api/media/actions", token, string(body))
		var receipt mediaResponse
		if reply.Code != code || json.Unmarshal(reply.Body.Bytes(), &receipt) != nil || receipt.Result != result {
			t.Fatalf("media request got %d %s, want %d %s", reply.Code, reply.Body, code, result)
		}
		return receipt
	}
	launch := mediaCommand{Sequence: 1, Action: MediaLaunchApp, AppID: appID}
	post("", launch, http.StatusUnauthorized, "")
	for _, token := range []string{phone, second} {
		result := pairRequest(server, qrCode(t, server), token)
		if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"media":true`) {
			t.Fatalf("media not advertised to paired phone: %d %s", result.Code, result.Body)
		}
	}
	initial := request(server, http.MethodGet, "/api/media", phone, "")
	if initial.Code != http.StatusOK || !strings.Contains(initial.Body.String(), `"volume":48,"muted":false`) || !strings.Contains(initial.Body.String(), `"name":"Máy tính"`) {
		t.Fatalf("initial media info: %d %s", initial.Code, initial.Body)
	}
	post(phone, mediaCommand{Sequence: 1, Action: MediaLaunchApp, AppID: `C:\unselected.exe`}, http.StatusBadRequest, "")
	post(phone, launch, http.StatusOK, string(MediaLaunchRequested))
	post(phone, launch, http.StatusOK, string(MediaLaunchRequested))
	post(phone, mediaCommand{Sequence: 1, Action: MediaLaunchApp, AppID: otherID}, http.StatusConflict, "conflict")
	checked := request(server, http.MethodGet, "/api/media/actions/1", phone, "")
	if checked.Code != http.StatusOK || !strings.Contains(checked.Body.String(), string(MediaLaunchRequested)) || launches != 1 {
		t.Fatalf("media check: %d %s, launches %d", checked.Code, checked.Body, launches)
	}
	post(second, launch, http.StatusOK, string(MediaLaunchRequested))
	post(phone, mediaCommand{Sequence: 2, Action: MediaLaunchApp, AppID: otherID}, http.StatusOK, string(MediaAppUnavailable))
	receipt := post(phone, mediaCommand{Sequence: 3, Action: MediaVolumeUp}, http.StatusOK, "volume_changed")
	if receipt.MediaAudioState == nil || receipt.Volume != 50 || launches != 2 {
		t.Fatalf("audio %+v or launches %d", receipt.MediaAudioState, launches)
	}
	muted := post(phone, mediaCommand{Sequence: 4, Action: MediaMute}, http.StatusOK, "mute_changed")
	unmuted := post(phone, mediaCommand{Sequence: 5, Action: MediaUnmute}, http.StatusOK, "mute_changed")
	if muted.MediaAudioState == nil || unmuted.MediaAudioState == nil || !muted.Muted || unmuted.Muted || muted.Volume != 50 || unmuted.Volume != 50 {
		t.Fatalf("mute changed volume or returned the wrong state: %+v / %+v", muted.MediaAudioState, unmuted.MediaAudioState)
	}
	post(phone, mediaCommand{Sequence: 6, Action: MediaNext}, http.StatusOK, "requested")
	iconPath := "/api/media/apps/" + appID + "/icon"
	if icon := request(server, http.MethodGet, iconPath, phone, ""); icon.Code != 200 || icon.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("unexpected icon response: %d %s", icon.Code, icon.Body)
	}
	server.Disconnect(server.Devices()[0].ID)
	if icon := request(server, http.MethodGet, iconPath, phone, ""); icon.Code != http.StatusUnauthorized {
		t.Fatalf("disconnected phone received icon: %d", icon.Code)
	}
}

func TestMediaNowPlayingTitleRequiresMediaPermission(t *testing.T) {
	s := newServer(testAddress, "PC", nil, nil)
	t.Cleanup(s.Close)
	calls := 0
	title := "  Test track\nName  "
	s.options.Media = MediaOptions{NowPlayingTitle: func() string { calls++; return title }, Apps: func() []MediaApp { return nil }, Launch: func(string) MediaLaunchResult { return MediaAppUnavailable }}
	assertStatus(t, request(s, http.MethodGet, "/api/media", "", ""), http.StatusUnauthorized)
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	id := s.Devices()[0].ID
	if err := s.SetDeviceAccess(id, OpenApps); err != nil {
		t.Fatal(err)
	}
	info := func() map[string]any {
		res := request(s, http.MethodGet, "/api/media", phoneToken, "")
		assertStatus(t, res, http.StatusOK)
		return decodeJSON[map[string]any](t, res)
	}
	if got := info()["title"]; got != nil || calls != 0 {
		t.Fatal(got, calls)
	}
	if err := s.SetDeviceAccess(id, UseMedia); err != nil {
		t.Fatal(err)
	}
	if got := info()["title"]; got != "Test track Name" {
		t.Fatal(got)
	}
	title = " "
	if got := info()["title"]; got != nil || calls != 2 {
		t.Fatal(got, calls)
	}
}

func TestMicrophoneMuteFollowsPermissionSettingAndDevice(t *testing.T) {
	s := newServer(testAddress, "PC", nil, nil)
	muted, present, allowed := false, true, true
	var actions []MediaAction
	s.options.Media = MediaOptions{
		Playback:        func(MediaAction) bool { return true },
		SystemAvailable: func(action MediaAction) bool { return action != MediaSystemMic || allowed },
		Microphone: func(action MediaAction) (bool, bool) {
			if action != "" {
				actions = append(actions, action)
				muted = action == MediaMicMute
			}
			return muted, present
		},
	}
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	info := func(want string) {
		t.Helper()
		if body := request(s, "GET", "/api/media", phoneToken, "").Body.String(); want == "" && strings.Contains(body, "micMuted") || !strings.Contains(body, want) {
			t.Fatal(body)
		}
	}
	act := func(sequence int, action, want string) {
		t.Helper()
		if body := request(s, "POST", "/api/media/actions", phoneToken, fmt.Sprintf(`{"sequence":%d,"action":%q}`, sequence, action)).Body.String(); !strings.Contains(body, want) {
			t.Fatal(body)
		}
	}
	info(`"micMuted":false`)
	act(1, "mic_mute", `"result":"mic_changed","next":2,"micMuted":true`)
	act(1, "mic_mute", `"micMuted":true`) // A repeated request is not a second action.
	info(`"micMuted":true`)
	act(2, "mic_unmute", `"micMuted":false`)
	present = false
	info("")
	act(3, "mic_mute", `"result":"unavailable"`)
	present, allowed = true, false
	info("")
	act(4, "mic_unmute", `"result":"unavailable"`)
	if !slices.Equal(actions, []MediaAction{MediaMicMute, MediaMicUnmute, MediaMicMute}) {
		t.Fatal(actions)
	}
	allowed = true
	if err := s.SetDeviceAccess(s.Devices()[0].ID, FullAccess&^UseMedia); err != nil {
		t.Fatal(err)
	}
	info("")
	assertStatus(t, request(s, "POST", "/api/media/actions", phoneToken, `{"sequence":5,"action":"mic_unmute"}`), http.StatusForbidden)
	if len(actions) != 3 {
		t.Fatal(actions)
	}
}

func TestOnlyAPhoneThatMayShutDownSeesWhatIsRunning(t *testing.T) {
	s := newServer(testAddress, "PC", nil, nil)
	defer s.Close()
	allowed, failed := false, error(nil)
	s.options.Media = MediaOptions{
		Playback:        func(MediaAction) bool { return true },
		SystemAvailable: func(action MediaAction) bool { return allowed && action == MediaSystemShutdown },
		System:          func(MediaAction) bool { return true },
		Running: func() (running.Report, error) {
			return running.Report{Apps: []running.App{{Name: "Word", Windows: 2, Unsaved: true}}, Scripts: []running.Script{{Name: "train.py", Kind: "Python", Seconds: 60}}}, failed
		},
	}
	assertStatus(t, request(s, "GET", "/api/media/running", phoneToken, ""), http.StatusUnauthorized)
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	id := s.Devices()[0].ID
	access := func(rights Access) {
		t.Helper()
		if err := s.SetDeviceAccess(id, rights); err != nil {
			t.Fatal(err)
		}
	}
	access(UseMedia | UseInput)
	assertStatus(t, request(s, "GET", "/api/media/running", phoneToken, ""), http.StatusNotFound)
	allowed = true
	reply := request(s, "GET", "/api/media/running", phoneToken, "")
	assertStatus(t, reply, http.StatusOK)
	if want := `{"apps":[{"name":"Word","windows":2,"unsaved":true}],"scripts":[{"name":"train.py","kind":"Python","seconds":60}]}`; strings.TrimSpace(reply.Body.String()) != want {
		t.Fatal(reply.Body.String())
	}
	access(UseMedia)
	assertStatus(t, request(s, "GET", "/api/media/running", phoneToken, ""), http.StatusForbidden)
	access(UseMedia | UseInput)
	failed = http.ErrAbortHandler
	assertStatus(t, request(s, "GET", "/api/media/running", phoneToken, ""), http.StatusServiceUnavailable)
}
