package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func init() {
	// AppKit must run on the process's original thread.
	runtime.LockOSThread()
}

func runDesktop() error {
	path, _ := os.Executable()
	contents := filepath.Dir(filepath.Dir(path))
	if filepath.Base(contents) != "Contents" || filepath.Ext(filepath.Dir(contents)) != ".app" {
		return runControlPanel(openPanel)
	}
	return runFinderApp()
}

func runFinderApp() error {
	kit, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("load AppKit: %w", err)
	}
	defer purego.Dlclose(kit)

	var panel atomic.Pointer[string]
	app := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
	delegateClass, err := objc.RegisterClass("SyncVoiceAppDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{
			Cmd: objc.RegisterName("applicationDidFinishLaunching:"),
			Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
				go func() {
					if err := runControlPanel(func(address string) error {
						panel.Store(&address)
						return openPanel(address)
					}); err != nil {
						fmt.Fprintln(os.Stderr, "StatHop:", err)
					}
					terminateFinderApp(app)
				}()
			},
		},
		{
			Cmd: objc.RegisterName("applicationShouldHandleReopen:hasVisibleWindows:"),
			Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, _ bool) bool {
				if address := panel.Load(); address != nil {
					_ = openPanel(*address)
				}
				return false
			},
		},
	})
	if err != nil {
		return err
	}

	delegate := objc.ID(delegateClass).Send(objc.RegisterName("new"))
	defer delegate.Send(objc.RegisterName("release"))
	app.Send(objc.RegisterName("setDelegate:"), delegate)
	app.Send(objc.RegisterName("setActivationPolicy:"), 0) // NSApplicationActivationPolicyRegular
	defer app.Send(objc.RegisterName("setDelegate:"), objc.ID(0))

	app.Send(objc.RegisterName("run"))
	return nil
}

func terminateFinderApp(app objc.ID) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	app.Send(objc.RegisterName("performSelectorOnMainThread:withObject:waitUntilDone:"),
		objc.RegisterName("terminate:"), app, false)
}
