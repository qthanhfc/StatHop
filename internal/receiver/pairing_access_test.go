package receiver

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"stathop/internal/imagestore"
	"stathop/internal/overview"
)

func pairWithKey(t *testing.T, s *Server, rights Access, token, key string) sessionInfo {
	t.Helper()
	address, _ := s.NewPairingFor(rights, time.Hour)
	_, code, _ := strings.Cut(address, "#")
	response := request(s, "POST", "/api/pair", "", fmt.Sprintf(`{"code":%q,"token":%q,"rememberKey":%q}`, code, token, key))
	assertStatus(t, response, http.StatusOK)
	return decodeJSON[sessionInfo](t, response)
}

func newPhoneKey(t *testing.T) string {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(public)
}

func fullServer(t *testing.T) (*Server, *RememberedPhones, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "phones", "remembered.json")
	store, err := openRememberedPhones(path)
	if err != nil {
		t.Fatal(err)
	}
	folder := func() imagestore.Folder { return imagestore.Folder{Path: t.TempDir(), Revision: 1} }
	s := newServer(testAddress, "PC", func(string) Delivery { return Sent }, nil)
	t.Cleanup(s.Close)
	s.options = SendOptions{Remembered: store, OutboundFiles: true,
		Images: ImageOptions{Folder: folder}, Documents: DocumentOptions{Folder: folder}, ReceivedFile: func(string, Device, int64) {},
		Trackpad:  TrackpadOptions{Apply: func([]TrackpadEvent) Delivery { return Sent }, Release: func() {}},
		Media:     MediaOptions{Playback: func(MediaAction) bool { return true }, Apps: func() []MediaApp { return nil }, Launch: func(string) MediaLaunchResult { return MediaLaunchRequested }},
		Dashboard: func() overview.PhoneDashboard { return overview.PhoneDashboard{} }}
	return s, store, path
}

func TestNarrowPairingProfilesAreRememberedWithTheirLimits(t *testing.T) {
	capabilities := []string{"input", "trackpad", "media", "dashboard", "images", "documents", "inbox", "textClipboard"}
	for _, tc := range []struct {
		access Access
		name   string
		allows []string
	}{
		{ViewDashboard, "view", []string{"dashboard"}},
		{PointerAndMedia, "remote", []string{"trackpad", "media"}},
	} {
		s, store, _ := fullServer(t)
		token := testToken('n')
		if session := pairWithKey(t, s, tc.access, token, newPhoneKey(t)); !session.Remembered {
			t.Errorf("%s: the phone was not remembered", tc.name)
		}
		if phones := store.Phones(); len(phones) != 1 || phones[0].Access != tc.access || tc.access.String() != tc.name {
			t.Errorf("%s: saved %+v as %s", tc.name, phones, tc.access)
		}
		info := decodeJSON[map[string]any](t, request(s, "GET", "/api/session", token, ""))
		for _, capability := range capabilities {
			offered := info[capability] != nil && info[capability] != false
			if offered != slices.Contains(tc.allows, capability) {
				t.Errorf("%s: %s offered = %v", tc.name, capability, offered)
			}
		}
		if response := request(s, "POST", "/api/send", token, `{"sequence":1,"text":"xin chào"}`); response.Code != http.StatusForbidden {
			t.Errorf("%s: typing answered %d", tc.name, response.Code)
		}
	}
	for _, action := range []MediaAction{MediaSystemLock, MediaSystemShutdown, MediaLaunchApp} {
		if PointerAndMedia.Has(mediaActionAccess(action)) {
			t.Errorf("trackpad and music allow %s", action)
		}
	}
}

// Only the caller knows that an address belongs to Tailscale.
func TestListenerAcceptsATailscaleAddressOnlyWhenMarked(t *testing.T) {
	refused := func(ip string, options SendOptions) bool {
		s, err := Listen(netip.MustParseAddr(ip), "PC", nil, nil, options)
		if err == nil {
			s.Close()
		}
		return err != nil && strings.Contains(err.Error(), "requires a private")
	}
	if !refused("100.104.45.3", SendOptions{}) || !refused("203.0.113.9", SendOptions{Tailnet: true}) {
		t.Fatal("the listener accepted an address from the internet")
	}
	// This computer does not have the address, so opening the port fails later.
	if refused("100.104.45.3", SendOptions{Tailnet: true}) {
		t.Fatal("the listener refused a Tailscale address")
	}
}

func TestFilesOnlyPairingLimitsAndDoesNotRememberAPhone(t *testing.T) {
	s, store, _ := fullServer(t)
	guest := testToken('g')
	if session := pairWithKey(t, s, FilesOnly, guest, newPhoneKey(t)); session.Remembered || store.HasPhones() {
		t.Fatal("a phone paired for files only was remembered")
	}
	info := decodeJSON[map[string]any](t, request(s, "GET", "/api/session", guest, ""))
	for _, capability := range []string{"input", "trackpad", "media", "dashboard", "textClipboard", "scanText"} {
		if value, ok := info[capability]; ok && value != false {
			t.Errorf("files-only session offers %s: %v", capability, value)
		}
	}
	for _, capability := range []string{"images", "documents", "inbox"} {
		if info[capability] == nil || info[capability] == false {
			t.Errorf("files-only session lacks %s", capability)
		}
	}
	for path, body := range map[string]string{
		"/api/send":           `{"sequence":1,"text":"xin chào"}`,
		"/api/trackpad/start": `{}`,
		"/api/media/actions":  `{"sequence":1,"action":"next"}`,
		"/api/share/link":     `{}`,
	} {
		if status := request(s, "POST", path, guest, body).Code; status < 400 {
			t.Errorf("files-only session reached %s: %d", path, status)
		}
	}
	if status := request(s, "GET", "/api/dashboard", guest, "").Code; status != http.StatusForbidden {
		t.Errorf("files-only session reached the dashboard: %d", status)
	}

	// Scanning a limited code with a remembered phone lowers its saved access.
	key, own := newPhoneKey(t), testToken('h')
	if session := pairWithKey(t, s, FullAccess, own, key); !session.Remembered {
		t.Fatal("the owner's phone was not remembered")
	}
	pairWithKey(t, s, FilesOnly, testToken('k'), key)
	if phones := store.Phones(); len(phones) != 1 || phones[0].Access != FilesOnly {
		t.Fatalf("saved phones = %+v", phones)
	}
	assertStatus(t, request(s, "GET", "/api/session", own, ""), http.StatusUnauthorized)
}

func TestRevokeAllEndsSessionsAndForgetsPhones(t *testing.T) {
	s, store, path := fullServer(t)
	first, second := testToken('m'), testToken('n')
	keys := []string{newPhoneKey(t), newPhoneKey(t)}
	pairWithKey(t, s, FullAccess, first, keys[0])
	pairWithKey(t, s, FullAccess, second, keys[1])
	address, _ := s.NewPairing()
	_, code, _ := strings.Cut(address, "#")
	challenge := func(key string) int {
		return request(s, "POST", "/api/remember/challenge", "", fmt.Sprintf(`{"key":%q,"interactive":true}`, key)).Code
	}
	if challenge(keys[0]) != http.StatusOK {
		t.Fatal("the phone should be remembered first")
	}

	// A file in place of the folder makes the first save fail.
	dir := filepath.Dir(path)
	if err := os.Rename(dir, dir+"-kept"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if s.RevokeAll() == nil {
		t.Fatal("a failed save was not reported")
	}
	check := func() {
		t.Helper()
		for _, token := range []string{first, second} {
			assertStatus(t, request(s, "GET", "/api/session", token, ""), http.StatusUnauthorized)
		}
		for _, key := range keys {
			if status := challenge(key); status != http.StatusUnauthorized {
				t.Fatalf("a revoked phone could reconnect: %d", status)
			}
		}
		if s.HasDevices() || len(s.proofs) != 0 {
			t.Fatal("sessions or pending proofs survived")
		}
	}
	check()
	assertStatus(t, pairRequest(s, code, first), http.StatusGone)

	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir+"-kept", dir); err != nil {
		t.Fatal(err)
	}
	if reopened, _ := openRememberedPhones(path); len(reopened.Phones()) != 2 {
		t.Fatal("the test did not keep the unsaved list")
	}
	if err := s.RevokeAll(); err != nil {
		t.Fatal(err)
	}
	check()
	if reopened, err := openRememberedPhones(path); err != nil || reopened.HasPhones() {
		t.Fatal("the saved list still has phones", err)
	}
	if store.NeverPaired() {
		t.Fatal("revoking should not reset the pairing history")
	}
	pairWithKey(t, s, FullAccess, first, keys[0])
}

func testToken(fill byte) string {
	return base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{fill}, sessionBytes))
}
