package receiver

import (
	"encoding/base64"
	"fmt"
	"image/png"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"stathop/internal/overview"
	"stathop/internal/translation"
)

func TestRememberedPhoneGetsPendingLayoutAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "phones.json")
	store, err := openRememberedPhones(path)
	if err != nil {
		t.Fatal(err)
	}
	key := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	if _, err := store.remember(key, "Android", "", FullAccess, SessionLifetime); err != nil {
		t.Fatal(err)
	}
	layout := overview.DefaultDashboardLayout()
	layout.VPS = "second"
	if err := store.ApplyDashboardLayout("phone:"+key, layout); err != nil {
		t.Fatal(err)
	}
	store, err = openRememberedPhones(path)
	if err != nil {
		t.Fatal(err)
	}
	phone, ok := store.phone(key)
	if !ok || phone.Layout == nil || phone.Layout.Received || phone.Layout.Draft.VPS != "second" {
		t.Fatalf("missing pending layout after restart: %+v", phone.Layout)
	}
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	server.options.Remembered = store
	server.options.Dashboard = func() overview.PhoneDashboard { return overview.PhoneDashboard{} }
	server.mu.Lock()
	server.openSessionLocked(phoneToken, "Android", FullAccess, SessionLifetime, phone)
	server.mu.Unlock()
	res := request(server, http.MethodGet, "/api/dashboard", phoneToken, "")
	assertStatus(t, res, http.StatusOK)
	version := decodeJSON[overview.PhoneDashboard](t, res).Layout
	assertStatus(t, request(server, http.MethodPost, "/api/dashboard/layout-receipt", phoneToken,
		fmt.Sprintf(`{"revision":%d}`, version.Revision)), http.StatusOK)
	reopened, err := openRememberedPhones(path)
	if err != nil {
		t.Fatal(err)
	}
	phone, _ = reopened.phone(key)
	if !phone.Layout.Received {
		t.Fatal("layout receipt was lost on restart")
	}
}

func TestDashboardLayoutAppliesOnlyToTargetAndRequiresReceipt(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	server.options.Dashboard = func() overview.PhoneDashboard { return overview.PhoneDashboard{} }
	const second = "second-layout-phone"
	server.mu.Lock()
	server.openSessionLocked(phoneToken, "iPhone", FullAccess, SessionLifetime, RememberedPhone{})
	server.openSessionLocked(second, "Android", FullAccess, SessionLifetime, RememberedPhone{})
	server.mu.Unlock()
	layout := overview.DefaultDashboardLayout()
	layout.Widgets[1].Hidden = true
	layout.Minutes = 40
	if err := server.ApplyDashboardLayout("session:1", layout); err != nil {
		t.Fatal(err)
	}
	first := request(server, http.MethodGet, "/api/dashboard", phoneToken, "")
	assertStatus(t, first, http.StatusOK)
	assigned := decodeJSON[overview.PhoneDashboard](t, first).Layout
	if assigned == nil || assigned.Received || assigned.Draft.Minutes != 40 || !assigned.Draft.Widgets[1].Hidden {
		t.Fatalf("unexpected assignment: %+v", assigned)
	}
	other := request(server, http.MethodGet, "/api/dashboard", second, "")
	assertStatus(t, other, http.StatusOK)
	if decodeJSON[overview.PhoneDashboard](t, other).Layout != nil {
		t.Fatal("the other device received the assignment")
	}
	receipt := fmt.Sprintf(`{"revision":%d}`, assigned.Revision)
	assertStatus(t, request(server, http.MethodPost, "/api/dashboard/layout-receipt", second, receipt), http.StatusConflict)
	assertStatus(t, request(server, http.MethodPost, "/api/dashboard/layout-receipt", phoneToken, receipt), http.StatusOK)
	if got := decodeJSON[overview.PhoneDashboard](t, request(server, http.MethodGet, "/api/dashboard", phoneToken, "")).Layout; !got.Received {
		t.Fatal("acknowledgement was not recorded")
	}
	layout.Widgets[1] = overview.LayoutWidget{Kind: "weather", W: 3, H: 1}
	if err := server.ApplyDashboardLayout("session:1", layout); err == nil {
		t.Fatal("an overlapping layout was accepted")
	}
	if err := server.SetDeviceAccess(1, UseInput); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, request(server, http.MethodPost, "/api/dashboard/layout-receipt", phoneToken, receipt), http.StatusForbidden)
}

func TestPhoneHomeScreenManifest(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	page := request(server, http.MethodGet, "/", "", "")
	assertStatus(t, page, http.StatusOK)
	if !strings.Contains(page.Header().Get("Content-Security-Policy"), "manifest-src 'self'") ||
		!strings.Contains(page.Body.String(), `rel="manifest" href="/stathop.webmanifest"`) {
		t.Fatal("phone page does not allow its local manifest")
	}
	if !strings.Contains(page.Body.String(), "<title>StatHop</title>") ||
		!strings.Contains(page.Body.String(), `name="apple-mobile-web-app-title" content="StatHop"`) {
		t.Fatal("phone page does not advertise the StatHop name")
	}
	if !strings.Contains(page.Body.String(), `rel="apple-touch-icon" href="/stathop-icon-192.png"`) {
		t.Fatal("iOS home screen does not use the StatHop icon")
	}
	// A page installed before the app had its name asks for its own files.
	for _, path := range []string{"/syncvoice.webmanifest", "/syncvoice-icon-192.png", "/syncvoice-icon-512.png"} {
		assertStatus(t, request(server, http.MethodGet, path, "", ""), http.StatusOK)
	}
	result := request(server, http.MethodGet, "/stathop.webmanifest", "", "")
	assertStatus(t, result, http.StatusOK)
	if result.Header().Get("Content-Type") != "application/manifest+json" {
		t.Fatal("manifest has the wrong content type")
	}
	value := decodeJSON[struct {
		Name      string
		ShortName string `json:"short_name"`
		ID        string
		Display   string
		Start     string `json:"start_url"`
		Icons     []struct{ Src string }
	}](t, result)
	if value.Name != "StatHop" || value.ShortName != "StatHop" {
		t.Fatal("expected the StatHop name in the manifest")
	}
	if value.ID != "/" || value.Display != "standalone" || value.Start != "/" || len(value.Icons) != 2 {
		t.Fatal("expected the existing standalone app identity, start page and icons")
	}
	for _, icon := range []struct {
		path string
		size int
	}{
		{"/stathop-icon-64.png", 64},
		{value.Icons[0].Src, 192},
		{value.Icons[1].Src, 512},
	} {
		res := request(server, http.MethodGet, icon.path, "", "")
		assertStatus(t, res, http.StatusOK)
		if res.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("incorrect icon type at %s", icon.path)
		}
		size, err := png.DecodeConfig(res.Body)
		if err != nil || size.Width != icon.size || size.Height != icon.size {
			t.Fatalf("icon at %s must be %d × %d, got %d × %d: %v", icon.path, icon.size, icon.size, size.Width, size.Height, err)
		}
	}
}

func TestSessionShowsOutputOnlyWithInputAccess(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	reads := 0
	server.options.DisplayOutput = func() translation.Language { reads++; return "en" }
	server.options.SelectedOutput = func() translation.Language {
		t.Fatal("displaying the current language invoked the send handler")
		return ""
	}
	type info struct{ Output string }
	pair := pairRequest(server, qrCode(t, server), phoneToken)
	assertStatus(t, pair, http.StatusOK)
	if decodeJSON[info](t, pair).Output != "en" || reads != 1 {
		t.Fatal("the phone did not receive the computer's output language")
	}
	if err := server.SetDeviceAccess(server.Devices()[0].ID, ViewDashboard); err != nil {
		t.Fatal(err)
	}
	revoked := request(server, "GET", "/api/session", phoneToken, "")
	assertStatus(t, revoked, http.StatusOK)
	if decodeJSON[info](t, revoked).Output != "" || reads != 1 {
		t.Fatal("the dashboard-only session read the output language")
	}
}

func TestDashboardRequiresActivePhonePermission(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	reads := 0
	sampled := time.Now().Add(-time.Second)
	server.options.Dashboard = func() overview.PhoneDashboard {
		reads++
		return overview.PhoneDashboard{Host: overview.PhoneHost{Name: "PC", Updated: sampled}}
	}
	get := func() int { return request(server, "GET", "/api/dashboard", phoneToken, "").Code }
	if got := get(); got != http.StatusUnauthorized {
		t.Fatalf("unpaired dashboard status = %d", got)
	}
	pair := pairRequest(server, qrCode(t, server), phoneToken)
	assertStatus(t, pair, http.StatusOK)
	if !decodeJSON[struct{ Dashboard bool }](t, pair).Dashboard {
		t.Fatal("paired phone did not receive dashboard capability")
	}
	view := request(server, "GET", "/api/dashboard", phoneToken, "")
	if view.Code != http.StatusOK || reads != 1 {
		t.Fatalf("dashboard status = %d, reads = %d", view.Code, reads)
	}
	got := decodeJSON[overview.PhoneDashboard](t, view)
	if got.HostSampleAgeMS == nil || *got.HostSampleAgeMS < 1000 || *got.HostSampleAgeMS > time.Since(sampled).Milliseconds() {
		t.Fatalf("dashboard sample age = %+v", got)
	}
	id := server.Devices()[0].ID
	if err := server.SetDeviceAccess(id, FullAccess&^ViewDashboard); err != nil {
		t.Fatal(err)
	}
	if got := get(); got != http.StatusForbidden || reads != 1 {
		t.Fatalf("dashboard after revocation = %d, reads = %d", got, reads)
	}
	server.Disconnect(id)
	if got := get(); got != http.StatusUnauthorized {
		t.Fatalf("disconnected dashboard status = %d", got)
	}
}
