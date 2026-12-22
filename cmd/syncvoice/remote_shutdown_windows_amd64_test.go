package main

import (
	"errors"
	"os/exec"
	"slices"
	"testing"
	"time"

	"syncvoice/internal/receiver"
)

func TestShutdownCanBeCancelled(t *testing.T) {
	original := runShutdown
	defer func() { runShutdown = original }()
	var calls []string
	var result error
	runShutdown = func(args ...string) error {
		calls = append(calls, args[0])
		return result
	}
	changes := 0
	media := &remoteMedia{shutdownChanged: func() { changes++ }}

	if media.runSystem(receiver.MediaSystemShutdown) || media.runSystem(receiver.MediaSystemCancelShutdown) || len(calls) != 0 {
		t.Fatal("nothing should run before the owner allows it")
	}
	media.setSystem(map[receiver.MediaAction]bool{receiver.MediaSystemShutdown: true})
	result = errors.New("denied")
	if media.runSystem(receiver.MediaSystemShutdown) || media.shutdownIn() != 0 {
		t.Fatal("a refused shutdown should not start the countdown")
	}
	result = nil
	if !media.runSystem(receiver.MediaSystemShutdown) || media.shutdownIn() <= 28*time.Second || media.shutdownIn() > shutdownDelay {
		t.Fatal(media.shutdownIn())
	}
	// Turning the permission off must not remove the way to cancel.
	media.setSystem(nil)
	if !media.systemAllowed(receiver.MediaSystemCancelShutdown) {
		t.Fatal("cancel is unavailable during the countdown")
	}
	result = errors.New("denied")
	if media.runSystem(receiver.MediaSystemCancelShutdown) || media.shutdownIn() == 0 {
		t.Fatal("a failed cancel should keep the countdown visible")
	}
	result = nil
	if !media.runSystem(receiver.MediaSystemCancelShutdown) || media.shutdownIn() != 0 || changes != 2 {
		t.Fatal(media.shutdownIn(), changes)
	}
	if want := []string{"/s", "/s", "/a", "/a"}; !slices.Equal(calls, want) {
		t.Fatal(calls)
	}

	// Someone may have already stopped it with Windows itself.
	media.setShutdown(time.Now().Add(shutdownDelay))
	runShutdown = func(...string) error { return exec.Command("cmd.exe", "/c", "exit 1116").Run() }
	if !media.cancelShutdown() || media.shutdownIn() != 0 {
		t.Fatal("an already stopped shutdown should count as cancelled")
	}
}
