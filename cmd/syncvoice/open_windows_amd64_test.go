package main

import (
	"runtime"
	"testing"

	"github.com/lxn/walk"
)

func TestTheWindowOpensOnTheDevicesPageWithACode(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("LOCALAPPDATA", t.TempDir())
	d := configDesktop(t, t.TempDir())
	if err := d.createWindow(walk.IconApplication()); err != nil {
		t.Skip("no window can be made here:", err)
	}
	defer disposeWindow(d.window)
	defer d.closeServer()
	// A PC without a local network cannot make a code and says so instead.
	asked := func() bool { return d.qr != nil || d.dashboard.noNetwork }
	forget := func() { d.clearQR(); d.dashboard.noNetwork = false }

	d.studio.page = "settings"
	d.openPairing()
	if d.studio.page != "devices" || d.studio.jump != "devices" || !asked() {
		t.Fatalf("opened on %q, code asked for: %t", d.studio.page, asked())
	}
	// A click on the tray icon leaves the page of an open window alone.
	d.studio.page, d.studio.jump = "alerts", ""
	d.openPairing()
	if d.studio.page != "alerts" || d.studio.jump != "" {
		t.Fatal("an open window changed its page")
	}
	d.window.Hide()
	forget()
	d.locked = true
	d.openPairing()
	if d.studio.page != "devices" || asked() || !d.pairUnlocked {
		t.Fatal("a locked window showed a code")
	}
	d.tray, _ = walk.NewNotifyIcon(d.window)
	if d.tray == nil || d.setupTray(walk.IconApplication()) != nil {
		t.Skip("no tray here")
	}
	defer d.tray.Dispose()
	d.setLocked(false)
	if !asked() || d.pairUnlocked {
		t.Fatal("unlocking did not ask for a code")
	}
}
