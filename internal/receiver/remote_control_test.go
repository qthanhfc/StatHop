package receiver

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStopRemoteControlOnlyPausesSelectedPhone(t *testing.T) {
	s, calls, releases := trackpadTestServer(t, Sent)
	s.options.Media = MediaOptions{Playback: func(MediaAction) bool { return true }}
	assertStatus(t, pairRequest(s, qrCode(t, s), otherToken), http.StatusOK)
	devices := s.Devices()
	startTrackpadTest(t, s, phoneToken, trackpadTestID)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "down", Button: "left"}), http.StatusOK)
	if err := s.SetRemoteControlPaused(devices[1].ID, true); err != nil {
		t.Fatal(err)
	}
	if info, _ := s.DeviceConnection(devices[0].ID); !info.Control.Trackpad || releases.Load() != 0 || !s.RemoteControlActive() {
		t.Fatal("pausing another phone interrupted the active device")
	}
	if err := s.SetRemoteControlPaused(devices[0].ID, true); err != nil {
		t.Fatal(err)
	}
	info, ok := s.DeviceConnection(devices[0].ID)
	if !ok || info.Access != FullAccess || !info.Control.Paused || info.Control.Trackpad || s.RemoteControlActive() || releases.Load() != 1 {
		t.Fatalf("stopping should release inputs and keep pairing and permissions: %+v", info)
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "click", Button: "left"}), http.StatusForbidden)
	start := fmt.Sprintf(`{"id":%q}`, trackpadOtherID)
	assertStatus(t, request(s, http.MethodPost, "/api/trackpad/start", phoneToken, start), http.StatusForbidden)
	assertStatus(t, request(s, http.MethodGet, "/api/session", phoneToken, ""), http.StatusOK)
	media := `{"sequence":1,"action":"next"}`
	assertStatus(t, request(s, http.MethodPost, "/api/media/actions", phoneToken, media), http.StatusForbidden)
	if err := s.SetRemoteControlPaused(devices[0].ID, false); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, request(s, http.MethodPost, "/api/media/actions", phoneToken, media), http.StatusOK)
	if info, _ := s.DeviceConnection(devices[0].ID); !info.Control.MediaAction || calls.Load() != 1 {
		t.Fatal("resuming should accept new actions without replaying old input")
	}
	assertStatus(t, request(s, http.MethodPost, "/api/media/actions", otherToken, media), http.StatusForbidden)
}

func TestRemoteTrackpadKeepaliveDoesNotDelayIdleStop(t *testing.T) {
	s, _, releases := trackpadTestServer(t, Sent)
	startTrackpadTest(t, s, phoneToken, trackpadTestID)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "down", Button: "left"}), http.StatusOK)
	s.trackpad.mu.Lock()
	s.trackpad.lastInput = time.Now().Add(-2 * time.Minute)
	lastInput := s.trackpad.lastInput
	s.trackpad.mu.Unlock()
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "keepalive"}), http.StatusOK)
	s.trackpad.mu.Lock()
	changed := s.trackpad.lastInput != lastInput
	s.trackpad.mu.Unlock()
	if changed {
		t.Fatal("a heartbeat was treated as input")
	}
	s.SetTrackpadIdleTimeout(time.Minute)
	id := s.Devices()[0].ID
	info, _ := s.DeviceConnection(id)
	if !info.Control.IdleStopped || info.Control.Paused || s.RemoteControlActive() || releases.Load() != 1 {
		t.Fatalf("idle expiration failed to release control: %+v", info)
	}
	response := trackpadTestFrame(s, phoneToken, trackpadTestID, 3, TrackpadEvent{Kind: "keepalive"})
	assertStatus(t, response, http.StatusConflict)
	if decodeJSON[trackpadResponse](t, response).Result != "idle" {
		t.Fatal("the old trackpad session did not receive an idle result")
	}
	startTrackpadTest(t, s, phoneToken, trackpadOtherID)
	if info, _ = s.DeviceConnection(id); info.Control.IdleStopped || !info.Control.Trackpad {
		t.Fatalf("reopening should start a fresh trackpad session: %+v", info)
	}
}

func TestRemoteControlUsesPairingSubnet(t *testing.T) {
	s, _, _ := trackpadTestServer(t, Sent)
	s.options.RemoteLAN = netip.MustParsePrefix("192.168.20.0/24")
	s.options.Media = MediaOptions{Playback: func(MediaAction) bool { return true }}
	post := func(peer, path, input string, expected int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "http://"+testAddress+path, strings.NewReader(input))
		r.RemoteAddr = peer
		r.Header.Set("Authorization", "Bearer "+phoneToken)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		assertStatus(t, w, expected)
	}
	trackpad := fmt.Sprintf(`{"id":%q}`, trackpadTestID)
	media := `{"sequence":1,"action":"next"}`
	post("192.168.21.4:40000", "/api/trackpad/start", trackpad, http.StatusForbidden)
	post("192.168.21.4:40000", "/api/media/actions", media, http.StatusForbidden)
	post("192.168.20.4:40000", "/api/trackpad/start", trackpad, http.StatusOK)
	post("192.168.20.4:40000", "/api/media/actions", media, http.StatusOK)
}

func TestRemotePermissionsSurviveRememberedReconnect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "remembered.json")
	store, err := openRememberedPhones(path)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	key := base64.RawURLEncoding.EncodeToString(publicKey)
	first := newServer(testAddress, "PC", nil, nil)
	t.Cleanup(first.Close)
	first.options.Remembered = store
	assertStatus(t, request(first, http.MethodPost, "/api/pair", "", fmt.Sprintf(`{"code":%q,"token":%q,"rememberKey":%q}`, qrCode(t, first), phoneToken, key)), http.StatusOK)
	if err := first.SaveDeviceAccess(first.Devices()[0].ID, UseMedia); err != nil {
		t.Fatal(err)
	}
	first.Close()
	reopened, err := openRememberedPhones(path)
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := reopened.phone(key)
	if want := FullAccess&^RemoteControlAccess | UseMedia; saved.Access != want {
		t.Fatalf("saved access %v, want %v", saved.Access, want)
	}
}
