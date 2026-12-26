package main

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"syncvoice/internal/receiver"
	"syncvoice/internal/running"
)

func TestShutdownWaitsForScripts(t *testing.T) {
	originalRun, originalRead := runShutdown, readRunning
	defer func() { runShutdown, readRunning = originalRun, originalRead }()
	var mu sync.Mutex
	var calls []string
	scripts := []running.Script{{ID: "1-1", Name: "server.js"}, {ID: "2-2", Name: "job.py"}}
	var problem error
	runShutdown = func(args ...string) error {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, args[len(args)-1])
		return nil
	}
	readRunning = func() (running.Report, error) {
		mu.Lock()
		defer mu.Unlock()
		return running.Report{Scripts: slices.Clone(scripts)}, problem
	}
	set := func(err error, list ...running.Script) { mu.Lock(); scripts, problem = list, err; mu.Unlock() }
	called := func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(calls) }
	pause := func() { time.Sleep(80 * time.Millisecond) }
	until := func(what string, ok func() bool) {
		t.Helper()
		for range 200 {
			if ok() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal(what)
	}
	every := plannedEvery
	plannedEvery = 10 * time.Millisecond
	defer func() { plannedEvery = every }()

	m := &remoteMedia{}
	if m.shutdownLater(nil) || m.shutdownWait() != nil {
		t.Fatal("planned without permission")
	}
	m.setSystem(map[receiver.MediaAction]bool{receiver.MediaSystemShutdown: true})
	set(errors.New("not read"))
	if m.shutdownLater(nil) {
		t.Fatal("planned without knowing what runs")
	}
	server, job := running.Script{ID: "1-1", Name: "server.js"}, running.Script{ID: "2-2", Name: "job.py"}
	set(nil, server, job)
	if !m.shutdownLater([]string{"1-1"}) || !m.systemAllowed(receiver.MediaSystemCancelShutdown) {
		t.Fatal("not planned")
	}
	if w := m.shutdownWait(); w == nil || w.Count != 1 || w.Scripts[0].Name != "job.py" {
		t.Fatalf("%+v", w)
	}
	pause()
	// Not knowing is not the same as finished.
	set(errors.New("not read"))
	pause()
	if len(called()) != 0 || m.shutdownWait() == nil {
		t.Fatal("shut down while the job runs", called())
	}
	// The job starts something else, then everything but the server ends.
	set(nil, server, running.Script{ID: "3-3", Name: "upload.py"})
	pause()
	if w := m.shutdownWait(); len(called()) != 0 || w == nil || w.Scripts[0].Name != "upload.py" {
		t.Fatal("did not wait for the next script")
	}
	set(nil, server)
	until("no shutdown", func() bool { return m.shutdownIn() > 50*time.Second })
	if m.shutdownWait() != nil || !slices.Equal(called(), []string{"60"}) {
		t.Fatal(called())
	}
	if m.shutdownLater(nil) {
		t.Fatal("planned during the countdown")
	}
	if !m.cancelShutdown() || m.shutdownIn() != 0 {
		t.Fatal("not cancelled")
	}

	// A cancelled plan does nothing, and does not bother Windows.
	set(nil, job)
	before := len(called())
	if !m.shutdownLater(nil) || !m.cancelShutdown() || m.shutdownWait() != nil {
		t.Fatal("the plan was not cancelled")
	}
	set(nil)
	pause()
	if len(called()) != before || m.shutdownIn() != 0 {
		t.Fatal("a cancelled plan ran", called())
	}
	// A shutdown right now replaces the plan.
	set(nil, job)
	if !m.shutdownLater(nil) || !m.runSystem(receiver.MediaSystemShutdown) || m.shutdownWait() != nil || !m.cancelShutdown() {
		t.Fatal("the plan was kept")
	}
	// The owner switched shutting down off in the meantime.
	if !m.shutdownLater(nil) {
		t.Fatal("not planned")
	}
	before = len(called())
	m.setSystem(nil)
	set(nil)
	until("the plan was kept", func() bool { return m.shutdownWait() == nil })
	if len(called()) != before {
		t.Fatal("shut down without permission")
	}
}
