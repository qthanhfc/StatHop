package main

import (
	"testing"
	"time"
)

func TestMediaTimelineUsesWindowsUpdateTime(t *testing.T) {
	now := time.Unix(1800000000, 0)
	const ticks = int64(10000000)
	updated := (now.Unix() + 11644473600 - 12) * ticks
	if got := mediaTimelinePosition(30*ticks, updated, true, true, 100, now); got != 42 {
		t.Fatalf("playing = %d", got)
	}
	if got := mediaTimelinePosition(30*ticks, updated, true, false, 100, now); got != 30 {
		t.Fatalf("paused = %d", got)
	}
	if got := mediaTimelinePosition(95*ticks, updated, true, true, 100, now); got != 100 {
		t.Fatalf("end = %d", got)
	}
	if got := mediaTimelinePosition(0, 0, false, true, 100, now); got != 0 {
		t.Fatalf("missing timestamp = %d", got)
	}
}
