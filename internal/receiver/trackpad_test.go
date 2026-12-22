package receiver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var (
	trackpadTestID  = base64.RawURLEncoding.EncodeToString([]byte("trackpad-test-01"))
	trackpadOtherID = base64.RawURLEncoding.EncodeToString([]byte("trackpad-test-02"))
)

func trackpadTestServer(t *testing.T, result Delivery) (*Server, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	var calls, releases atomic.Int32
	s := newServer(testAddress, "PC", func(string) Delivery { return Sent }, nil)
	s.options.Trackpad = TrackpadOptions{
		Apply:   func([]TrackpadEvent) Delivery { calls.Add(1); return result },
		Release: func() { releases.Add(1) },
	}
	t.Cleanup(s.Close)
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	return s, &calls, &releases
}

func startTrackpadTest(t *testing.T, s *Server, token, id string) trackpadResponse {
	t.Helper()
	res := request(s, "POST", "/api/trackpad/start", token, fmt.Sprintf(`{"id":%q}`, id))
	assertStatus(t, res, http.StatusOK)
	return decodeJSON[trackpadResponse](t, res)
}

func trackpadTestFrame(s *Server, token, id string, sequence uint64, events ...TrackpadEvent) *httptest.ResponseRecorder {
	body, _ := json.Marshal(trackpadFrame{ID: id, Sequence: sequence, Events: events})
	return request(s, "POST", "/api/trackpad/events", token, string(body))
}

func TestTrackpadIsAdvertisedOnlyWithAnInputAndReleaseAdapter(t *testing.T) {
	s, _, _ := trackpadTestServer(t, Sent)
	for _, supported := range []bool{true, false} {
		if !supported {
			s.options.Trackpad.Release = nil
		}
		res := request(s, "GET", "/api/session", phoneToken, "")
		var state struct {
			Trackpad bool `json:"trackpad"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil || state.Trackpad != supported {
			t.Fatalf("trackpad capability: %s, %v", res.Body.String(), err)
		}
	}
	res := request(s, "POST", "/api/trackpad/start", phoneToken, fmt.Sprintf(`{"id":%q}`, trackpadTestID))
	assertStatus(t, res, http.StatusNotFound)
}

func TestTrackpadRequiresPairingAndTheLocalOrigin(t *testing.T) {
	s, calls, _ := trackpadTestServer(t, Sent)
	body := fmt.Sprintf(`{"id":%q}`, trackpadTestID)
	assertStatus(t, request(s, "POST", "/api/trackpad/start", "", body), http.StatusUnauthorized)
	r := httptest.NewRequest("POST", "http://"+testAddress+"/api/trackpad/start", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+phoneToken)
	r.Header.Set("Origin", "https://outside.example")
	res := httptest.NewRecorder()
	s.ServeHTTP(res, r)
	assertStatus(t, res, http.StatusForbidden)
	res = trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "click", Button: "left"})
	assertStatus(t, res, http.StatusConflict)
	if calls.Load() != 0 {
		t.Fatal("unowned input reached the mouse adapter")
	}
}

func TestTrackpadPreservesSequenceAndDoesNotReplayClicksOrMotion(t *testing.T) {
	s, calls, releases := trackpadTestServer(t, Sent)
	start := startTrackpadTest(t, s, phoneToken, trackpadTestID)
	if start.Result != "active" || start.Next != 1 || start.LeaseMS != trackpadLease.Milliseconds() {
		t.Fatal(start)
	}
	for i := 0; i < 2; i++ {
		res := trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "move", DX: 15, DY: -4}, TrackpadEvent{Kind: "click", Button: "left"})
		assertStatus(t, res, http.StatusOK)
		if got := decodeJSON[trackpadResponse](t, res); got.Result != "sent" || got.Next != 2 {
			t.Fatal(got)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("duplicate native application: %d", calls.Load())
	}
	res := trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "scroll", DY: 120})
	assertStatus(t, res, http.StatusOK)
	assertStatus(t, request(s, "POST", "/api/send", phoneToken, `{"sequence":1,"text":"still works"}`), http.StatusOK)
	if calls.Load() != 2 || releases.Load() != 0 {
		t.Fatalf("mouse calls=%d, releases=%d", calls.Load(), releases.Load())
	}
}

func TestConflictingOrOutOfOrderFramesStopAndReleaseControl(t *testing.T) {
	for _, sequence := range []uint64{1, 3} {
		t.Run(fmt.Sprint(sequence), func(t *testing.T) {
			s, calls, releases := trackpadTestServer(t, Sent)
			startTrackpadTest(t, s, phoneToken, trackpadTestID)
			assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "down", Button: "left"}), http.StatusOK)
			assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, sequence, TrackpadEvent{Kind: "click", Button: "right"}), http.StatusConflict)
			if calls.Load() != 1 || releases.Load() != 1 {
				t.Fatalf("calls=%d releases=%d", calls.Load(), releases.Load())
			}
			assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "move", DX: 1}), http.StatusConflict)
		})
	}
}

func TestOnePhoneCannotInterruptAnotherPhonesDrag(t *testing.T) {
	s, calls, releases := trackpadTestServer(t, Sent)
	assertStatus(t, pairRequest(s, qrCode(t, s), otherToken), http.StatusOK)
	startTrackpadTest(t, s, phoneToken, trackpadTestID)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "down", Button: "left"}), http.StatusOK)
	assertStatus(t, request(s, "POST", "/api/trackpad/start", otherToken, fmt.Sprintf(`{"id":%q}`, trackpadOtherID)), http.StatusConflict)
	assertStatus(t, trackpadTestFrame(s, otherToken, trackpadTestID, 2, TrackpadEvent{Kind: "up", Button: "left"}), http.StatusConflict)
	assertStatus(t, request(s, "POST", "/api/trackpad/stop", otherToken, fmt.Sprintf(`{"id":%q}`, trackpadTestID)), http.StatusOK)
	s.Disconnect(s.Devices()[1].ID)
	if calls.Load() != 1 || releases.Load() != 0 {
		t.Fatal("another phone interrupted control")
	}
	s.Disconnect(s.Devices()[0].ID)
	if releases.Load() != 1 {
		t.Fatal("disconnect did not release the owner's drag")
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "move", DX: 10}), http.StatusUnauthorized)
}

func TestStoppingAndOldRequestsCannotAffectANewControlSession(t *testing.T) {
	s, calls, releases := trackpadTestServer(t, Sent)
	startTrackpadTest(t, s, phoneToken, trackpadTestID)
	for i := 0; i < 2; i++ {
		assertStatus(t, request(s, "POST", "/api/trackpad/stop", phoneToken, fmt.Sprintf(`{"id":%q}`, trackpadTestID)), http.StatusOK)
	}
	if releases.Load() != 1 {
		t.Fatal("stop was not idempotent")
	}
	startTrackpadTest(t, s, phoneToken, trackpadOtherID)
	assertStatus(t, request(s, "POST", "/api/trackpad/stop", phoneToken, fmt.Sprintf(`{"id":%q}`, trackpadTestID)), http.StatusOK)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "down", Button: "left"}), http.StatusConflict)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadOtherID, 1, TrackpadEvent{Kind: "move", DX: 10}), http.StatusOK)
	if releases.Load() != 1 || calls.Load() != 1 {
		t.Fatalf("old requests changed the new session: %d / %d", releases.Load(), calls.Load())
	}
	s.Close()
	if releases.Load() != 2 {
		t.Fatal("close did not release control")
	}
}

func TestTrackpadValidatesTheEntireFrameBeforeNativeInput(t *testing.T) {
	s, calls, _ := trackpadTestServer(t, Sent)
	startTrackpadTest(t, s, phoneToken, trackpadTestID)
	cases := [][]TrackpadEvent{
		nil, make([]TrackpadEvent, trackpadMaxEvents+1),
		{{Kind: "move", DX: trackpadMaxDelta + 1}}, {{Kind: "scroll", DY: -trackpadMaxDelta - 1}},
		{{Kind: "click", Button: "middle"}}, {{Kind: "click", Button: "left", DX: 1}},
		{{Kind: "move", Button: "left"}}, {{Kind: "keepalive", DY: 1}},
		{{Kind: "move", DX: 1}, {Kind: "keyboard"}},
	}
	for _, events := range cases {
		assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, events...), http.StatusBadRequest)
	}
	assertStatus(t, request(s, "POST", "/api/trackpad/events", phoneToken, fmt.Sprintf(`{"id":%q,"sequence":1,"events":[{"kind":"move","dx":2147483648}]}`, trackpadTestID)), http.StatusBadRequest)
	if calls.Load() != 0 {
		t.Fatal("invalid input reached the mouse adapter")
	}
}

func TestBlockedAndPartialInputIsNotReplayed(t *testing.T) {
	for _, result := range []Delivery{Blocked, Uncertain} {
		t.Run(string(result), func(t *testing.T) {
			s, calls, releases := trackpadTestServer(t, result)
			startTrackpadTest(t, s, phoneToken, trackpadTestID)
			first := trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "click", Button: "left"})
			if got := decodeJSON[trackpadResponse](t, first); got.Result != string(result) {
				t.Fatal(got)
			}
			assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "click", Button: "left"}), http.StatusConflict)
			if calls.Load() != 1 || releases.Load() != 1 {
				t.Fatalf("calls=%d releases=%d", calls.Load(), releases.Load())
			}
		})
	}
}

func TestTrackpadLeaseReleasesWithoutWaitingForTheTextLock(t *testing.T) {
	t.Parallel()
	s, _, releases := trackpadTestServer(t, Sent)
	released := make(chan struct{}, 1)
	s.options.Trackpad.Release = func() {
		releases.Add(1)
		select {
		case released <- struct{}{}:
		default:
		}
	}
	startTrackpadTest(t, s, phoneToken, trackpadTestID)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "down", Button: "left"}), http.StatusOK)
	s.mu.Lock()
	select {
	case <-released:
	case <-time.After(trackpadLease + time.Second):
		s.mu.Unlock()
		t.Fatal("lease expiry was blocked by a text operation")
	}
	s.mu.Unlock()
	if releases.Load() != 1 {
		t.Fatal("lease was not released exactly once")
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "move", DX: 1}), http.StatusConflict)
}

func TestTrackpadKeepaliveExtendsTheLease(t *testing.T) {
	t.Parallel()
	s, _, releases := trackpadTestServer(t, Sent)
	startTrackpadTest(t, s, phoneToken, trackpadTestID)
	time.Sleep(1400 * time.Millisecond)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "keepalive"}), http.StatusOK)
	time.Sleep(1400 * time.Millisecond)
	if releases.Load() != 0 {
		t.Fatal("an old expiry timer released an active session")
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "up", Button: "left"}), http.StatusOK)
}

func TestCancelledRequestsCannotStartControlOrExecuteDelayedInput(t *testing.T) {
	s, calls, releases := trackpadTestServer(t, Sent)
	cancelled := func(path, body string) *httptest.ResponseRecorder {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		r := httptest.NewRequest("POST", "http://"+testAddress+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Authorization", "Bearer "+phoneToken)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	assertStatus(t, cancelled("/api/trackpad/start", fmt.Sprintf(`{"id":%q}`, trackpadTestID)), http.StatusRequestTimeout)
	startTrackpadTest(t, s, phoneToken, trackpadOtherID)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadOtherID, 1, TrackpadEvent{Kind: "down", Button: "left"}), http.StatusOK)
	body, _ := json.Marshal(trackpadFrame{ID: trackpadOtherID, Sequence: 2, Events: []TrackpadEvent{{Kind: "click", Button: "right"}}})
	assertStatus(t, cancelled("/api/trackpad/events", string(body)), http.StatusRequestTimeout)
	if calls.Load() != 1 || releases.Load() != 1 {
		t.Fatalf("cancelled input ran or drag was not released: calls=%d releases=%d", calls.Load(), releases.Load())
	}
}

func TestTrackpadModifiersRequireBothPermissionsAndWhitelistedKeys(t *testing.T) {
	s, calls, releases := trackpadTestServer(t, Sent)
	s.options.Trackpad.Modifiers = true
	device := s.Devices()[0].ID
	if err := s.SetDeviceAccess(device, UsePointer); err != nil {
		t.Fatal(err)
	}
	if start := startTrackpadTest(t, s, phoneToken, trackpadTestID); start.Modifiers {
		t.Fatal("advertised modifier access without input permission")
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "keyDown", Key: "ctrl"}), http.StatusForbidden)
	if calls.Load() != 0 {
		t.Fatal("unapproved input reached adapter")
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "move", DX: 1}), http.StatusOK)
	if err := s.SetDeviceAccess(device, UseInput|UsePointer); err != nil {
		t.Fatal(err)
	}
	if start := startTrackpadTest(t, s, phoneToken, trackpadTestID); !start.Modifiers {
		t.Fatal("modifier capability missing")
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "keyDown", Key: "escape"}), http.StatusBadRequest)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "keyDown", Key: "shift", DX: 1}), http.StatusBadRequest)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "keyDown", Key: "shift"}), http.StatusOK)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 2, TrackpadEvent{Kind: "keyDown", Key: "shift"}), http.StatusOK)
	if calls.Load() != 2 {
		t.Fatal("unexpected number of injections:", calls.Load())
	}
	if err := s.SetDeviceAccess(device, UsePointer); err != nil {
		t.Fatal(err)
	}
	if releases.Load() != 1 {
		t.Fatal("revoking input did not release held keys")
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 3, TrackpadEvent{Kind: "keyUp", Key: "shift"}), http.StatusConflict)
}

func TestTrackpadPreferencesAndGesturePermissions(t *testing.T) {
	s, calls, _ := trackpadTestServer(t, Sent)
	s.options.Trackpad.Modifiers = true
	settings := DefaultTrackpadPreferences()
	settings.SwipeUp = "task-view"
	s.SetTrackpadPreferences(settings)
	device := s.Devices()[0].ID
	if err := s.SetDeviceAccess(device, UsePointer); err != nil {
		t.Fatal(err)
	}
	if start := startTrackpadTest(t, s, phoneToken, trackpadTestID); start.Preferences == nil || start.Preferences.SwipeUp != "task-view" {
		t.Fatal("missing trackpad preferences")
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "gesture", Key: "task-view"}), http.StatusForbidden)
	if calls.Load() != 0 {
		t.Fatal("gesture was delivered without input permission")
	}
	if err := s.SetDeviceAccess(device, UsePointer|UseInput); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "gesture", Key: "other"}), http.StatusBadRequest)
	assertStatus(t, trackpadTestFrame(s, phoneToken, trackpadTestID, 1, TrackpadEvent{Kind: "gesture", Key: "task-view"}), http.StatusOK)
	if calls.Load() != 1 {
		t.Fatal("valid gesture was not delivered")
	}
}
