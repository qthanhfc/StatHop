package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"image/png"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"github.com/skip2/go-qrcode"
	"syncvoice/internal/imagestore"
	"syncvoice/internal/overview"
	"syncvoice/internal/receiver"
)

func TestStudioAssets(t *testing.T) {
	page := studioPage("testNonce", true)
	if os.Getenv("SYNCVOICE_STUDIO_PREVIEW") == "1" {
		target := filepath.Join("..", "..", ".build", "studio-phase5", "studio.html")
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(page), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"StatHop", "Thiết bị", "data-act=\"pair\"", "data-page-link=\"layout\"", "data-stage=\"3\"", "data-page=\"inbox\"", "window.chrome", "nonce=\"testNonce\"", "data:font/woff2;base64,"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q", want)
		}
	}
	iconSource := `src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(studioIconPNG) + `"`
	if strings.Count(page, iconSource) != 2 {
		t.Error("expected the StatHop icon in both desktop headers")
	}
	for _, bad := range []string{"__CSS__", "__JS__", "__NONCE__", "__PAGES__", "__SETUP__", "__APP_ICON__", `data-act="classic"`, "Mở giao diện cũ", "482 913", "<sc-", "<dc-import", "Dash Studio", "http://", "https://", "sg-prod-01", "backup-eu", "1.4.2", "example.com", "planned -->", `title="Chưa hỗ trợ"`, ">Chưa hỗ trợ<"} {
		if strings.Contains(page, bad) {
			t.Errorf("unexpected %q", bad)
		}
	}
	// The preview shares the fonts of the page. Each one can be put back.
	fonts := embeddedFont.FindAllString(page, -1)
	whole := receiver.DashboardPreview("testNonce")
	small := shareFonts(whole, page)
	for i, font := range fonts {
		small = strings.ReplaceAll(small, "page-font:"+strconv.Itoa(i)+";", font)
	}
	if small != whole || strings.Contains(whole, "page-font:") || strings.Count(page, "<style") != 1 {
		t.Error("the phone preview lost its fonts")
	}
	if len(page) > 1500000 {
		t.Error("embedded page too large for NavigateToString")
	}
	for _, key := range []string{"layout", "sources", "alerts", "remote", "inbox", "devices", "settings"} {
		if !studioPageName(key) || strings.Count(page, "data-page=\""+key+"\"") != 1 || !strings.Contains(page, "data-page-link=\""+key+"\"") {
			t.Errorf("incomplete or duplicated page %s", key)
		}
	}
	for _, invalid := range []string{"", "setup", "classic", "../unknown"} {
		if studioPageName(invalid) {
			t.Errorf("unexpected saved route %q", invalid)
		}
	}
}

func hasVisibleStyle(w walk.Window) bool {
	return win.GetWindowLong(w.Handle(), win.GWL_STYLE)&win.WS_VISIBLE != 0
}

// Requires the installed WebView2 runtime. Run explicitly to keep headless CI
// independent from the local Windows profile and the native message loop.
func TestStudioWebView(t *testing.T) {
	if os.Getenv("SYNCVOICE_TEST_WEBVIEW") != "1" {
		t.Skip("requires WebView2 runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &desktop{}
	if err := d.createWindow(walk.IconApplication()); err != nil {
		t.Fatal(err)
	}
	defer disposeWindow(d.window)
	d.renderDashboard()
	d.startStudio()
	defer d.studio.close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		tick := time.NewTicker(150 * time.Millisecond)
		defer tick.Stop()
		deadline := time.Now().Add(12 * time.Second)
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				d.onUI(func() {
					if d.studio.ready || time.Now().After(deadline) {
						walk.App().Exit(0)
					}
				})
			}
		}
	}()
	d.window.Run()
	s := &d.studio
	if !s.ready || s.previous == "" {
		t.Fatalf("WebView2 failed to load (controller=%t, browser=%t, firstNav=%t)", s.controller != nil, s.browser != nil, s.firstNavigation)
	}
	if !hasVisibleStyle(s.host) || hasVisibleStyle(s.placeholder) || hasVisibleStyle(d.dashboard.backing) {
		t.Fatal("the window should show only the new desktop view after WebView2 loads")
	}
	if err := s.host.SetBoundsPixels(walk.Rectangle{Width: 932, Height: 600}); err != nil {
		t.Fatal(err)
	}
	s.resize()
	if bounds, err := s.controller.GetBounds(); err != nil || bounds == nil || bounds.Right != 932 || bounds.Bottom != 600 {
		t.Fatalf("controller did not follow the host: %+v, %v", bounds, err)
	}
	s.unavailable()
	if s.ready || hasVisibleStyle(s.host) || !hasVisibleStyle(s.placeholder) || hasVisibleStyle(d.dashboard.backing) {
		t.Fatal("a WebView2 failure should only display the error status")
	}
}

func TestStudioFixture(t *testing.T) {
	if os.Getenv("SYNCVOICE_TEST_FIXTURE") != "1" {
		t.Skip("manual browser fixture")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", ".build", "studio-phase5"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	// Keep the actual LAN protocol, permissions, and transfer store. Redirect
	// input, mouse, media and app launches to an isolated device for this test.
	inbox := filepath.Join(t.TempDir(), "Downloads")
	if err := os.MkdirAll(inbox, 0700); err != nil {
		t.Fatal(err)
	}
	folder := func() imagestore.Folder { return imagestore.Folder{Path: inbox, Revision: 1} }
	apps := []receiver.MediaApp{}
	for i, name := range []string{"VS Code", "Terminal", "Trình duyệt", "Thư mục", "Claude", "Slack", "Ghi chú"} {
		apps = append(apps, receiver.MediaApp{ID: strings.Repeat(string(rune('0'+i)), 32), Name: name})
	}
	input := make(chan string, 4)
	server, err := receiver.Listen(netip.MustParseAddr("127.0.0.1"), "WORKSTATION", func(s string) receiver.Delivery { input <- s; return receiver.Sent }, nil, receiver.SendOptions{
		OutboundFiles: true,
		Images:        receiver.ImageOptions{Folder: folder},
		Documents:     receiver.DocumentOptions{Folder: folder},
		Trackpad: receiver.TrackpadOptions{
			Apply:   func([]receiver.TrackpadEvent) receiver.Delivery { return receiver.Sent },
			Release: func() {},
		},
		Media: receiver.MediaOptions{
			Playback: func(receiver.MediaAction) bool { return true },
			Audio: func(a receiver.MediaAction) (receiver.MediaAudioState, bool) {
				return receiver.MediaAudioState{Volume: 63, Muted: a == receiver.MediaMute}, true
			},
			Apps: func() []receiver.MediaApp { return apps },
			Launch: func(id string) receiver.MediaLaunchResult {
				if id == apps[0].ID {
					return receiver.MediaLaunchRequested
				}
				return receiver.MediaAppUnavailable
			},
		},
		Dashboard: func() overview.PhoneDashboard { return overview.PhoneDashboard{} },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err = os.WriteFile(filepath.Join(root, "studio.html"), []byte(studioPage("testNonce", true)), 0600); err != nil {
		t.Fatal(err)
	}
	// The browser may still request the scanner worker after sending text.
	// Keep the server available until the browser reports that it has closed.
	done := bufio.NewScanner(os.Stdin)
	for i := 0; i < 2; i++ {
		url, _ := server.NewPairingFor(receiver.FullAccess, time.Hour)
		qr, err := qrcode.New(url, qrcode.Medium)
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if err := png.Encode(&b, qr.Image(-6)); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(root, "test-code.png"), b.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		println("READY")
		select {
		case text := <-input:
			if text != "SyncVoice thử gửi" {
				t.Fatal("wrong text")
			}
		case <-time.After(45 * time.Second):
			t.Fatal("timeout")
		}
		phones := server.OnlineRecipients()
		if len(phones) == 0 {
			t.Fatal("no paired client")
		}
		id := phones[len(phones)-1].ID
		path := filepath.Join(root, "SyncVoice.txt")
		if err := os.WriteFile(path, []byte("SyncVoice browser fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		if queued, err := server.QueueFiles([]uint64{id}, []string{path, filepath.Join(root, "test-code.png")}); err != nil || queued.Queued != 2 {
			t.Fatalf("queue: %v, files: %d", err, queued.Queued)
		}
		println("RECEIVED")
		if !done.Scan() || done.Text() != "CLOSED" {
			t.Fatal("browser check did not finish")
		}
		if err := server.SetDeviceAccess(id, receiver.ViewDashboard); err != nil {
			t.Fatal(err)
		}
	}
}
