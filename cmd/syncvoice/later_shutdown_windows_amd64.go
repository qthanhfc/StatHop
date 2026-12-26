package main

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"syncvoice/internal/receiver"
	"syncvoice/internal/running"
)

// Nobody has just asked for this shutdown, so there is more time to stop it.
const plannedDelay = 60 * time.Second

// plannedShutdown waits for scripts. It is lost when StatHop quits.
type plannedShutdown struct {
	finish *running.Finish
	left   []running.Script
	stop   chan struct{}
}

var (
	plannedEvery = 5 * time.Second
	readRunning  = running.Now
)

func (m *remoteMedia) shutdownLater(except []string) bool {
	if !m.systemAllowed(receiver.MediaSystemShutdownLater) || m.shutdownIn() > 0 {
		return false
	}
	report, err := readRunning()
	if err != nil {
		return false
	}
	finish := running.WaitFor(report, except)
	plan := &plannedShutdown{finish: finish, left: finish.Left(report), stop: make(chan struct{})}
	m.dropPlan(nil)
	m.mu.Lock()
	m.planned = plan
	m.mu.Unlock()
	m.announceShutdown()
	go m.followPlan(plan, plannedEvery)
	return true
}

func (m *remoteMedia) followPlan(plan *plannedShutdown, every time.Duration) {
	defer keepAwake()()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for quiet := false; ; {
		select {
		case <-plan.stop:
			return
		case <-ticker.C:
		}
		report, err := readRunning()
		if err != nil {
			quiet = false // unknown is not finished
			continue
		}
		left := plan.finish.Left(report)
		m.mu.Lock()
		changed := len(left) != len(plan.left)
		plan.left = left
		m.mu.Unlock()
		// The next command of a chain needs a moment to start.
		if done := quiet && len(left) == 0; !done {
			quiet = len(left) == 0
			if changed {
				m.announceShutdown()
			}
			continue
		}
		// Whoever drops the plan decides, so a late cancel still counts.
		if !m.dropPlan(plan) {
			return
		}
		if !m.systemAllowed(receiver.MediaSystemShutdown) || !m.countDown(plannedDelay) {
			m.announceShutdown()
		}
		return
	}
}

// dropPlan forgets a plan, or any plan for nil. It reports whether there was one.
func (m *remoteMedia) dropPlan(plan *plannedShutdown) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.planned == nil || plan != nil && m.planned != plan {
		return false
	}
	close(m.planned.stop)
	m.planned = nil
	return true
}

// shutdownWait returns nil when no shutdown waits.
func (m *remoteMedia) shutdownWait() *running.Wait {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.planned == nil {
		return nil
	}
	return running.Waiting(m.planned.left)
}

var (
	kernelPower        = windows.NewLazySystemDLL("kernel32.dll")
	powerCreateRequest = kernelPower.NewProc("PowerCreateRequest")
	powerSetRequest    = kernelPower.NewProc("PowerSetRequest")
)

// keepAwake stops Windows from going to sleep by itself, which would pause the
// scripts. The screen may still turn off. The result ends it.
func keepAwake() func() {
	reason := struct {
		version, flags uint32
		text           *uint16
		_              [2]uintptr
	}{flags: 1, text: windows.StringToUTF16Ptr("StatHop waits for scripts before it shuts down the PC")}
	handle, _, _ := powerCreateRequest.Call(uintptr(unsafe.Pointer(&reason)))
	if handle == 0 || windows.Handle(handle) == windows.InvalidHandle {
		return func() {}
	}
	const systemRequired = 1
	powerSetRequest.Call(handle, systemRequired)
	return sync.OnceFunc(func() { windows.CloseHandle(windows.Handle(handle)) })
}
