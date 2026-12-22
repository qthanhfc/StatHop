package overview

import (
	"testing"
	"time"
)

func TestAlertFreshContinuityAndRearm(t *testing.T) {
	now := time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC)
	rule := AlertRule{Kind: AlertVPSCPU, Target: "primary", Threshold: 90, HoldSeconds: 300}
	if !rule.Valid() {
		t.Fatal("valid VPS rule rejected")
	}
	var p AlertProgress
	seen := 0
	step := func(minutes int, value float64, sampleAge time.Duration) {
		at := now.Add(time.Duration(minutes) * time.Minute)
		if raised, _ := p.Observe(rule, at, AlertSample{At: at.Add(-sampleAge), Value: value}, 90*time.Second); raised {
			seen++
		}
	}
	for i := 0; i < 3; i++ {
		step(i, 95, 0)
	}
	step(4, 95, 2*time.Minute)
	for i := 5; i < 10; i++ {
		step(i, 95, 0)
	}
	if seen != 0 {
		t.Fatal("gap or pending raised the alert")
	}
	step(10, 96, 0)
	step(11, 96, 0)
	step(12, 96, 2*time.Minute)
	step(13, 96, 0)
	if seen != 1 {
		t.Fatal("expected exactly one alert across stale readings")
	}
	step(14, 90, 0)
	for i := 15; i <= 20; i++ {
		step(i, 96, 0)
	}
	if seen != 2 {
		t.Fatal("healthy sample did not rearm the alert")
	}
}
func TestAlertDuplicateDoesNotMeetDuration(t *testing.T) {
	now := time.Now()
	p := AlertProgress{}
	r := AlertRule{Threshold: 90, HoldSeconds: 60}
	s := AlertSample{At: now, Value: 95}
	for i := 0; i < 80; i++ {
		if raised, _ := p.Observe(r, now.Add(time.Duration(i)*time.Second), s, 90*time.Second); raised {
			t.Fatal("duplicate sample raised")
		}
	}
}
func TestAlertQuietAcrossMidnight(t *testing.T) {
	for _, row := range []struct {
		h, m  int
		quiet bool
	}{{22, 59, false}, {23, 0, true}, {0, 1, true}, {6, 59, true}, {7, 0, false}} {
		now := time.Date(2026, 12, 21, row.h, row.m, 0, 0, time.Local)
		if AlertQuiet(now, true, 23*60, 7*60) != row.quiet {
			t.Fatalf("time %v", now)
		}
	}
}

func TestAlertDuplicateExporterSampleWithClockJitter(t *testing.T) {
	now := time.Now()
	rule := AlertRule{Threshold: 90, HoldSeconds: 60}
	p := AlertProgress{}
	p.Observe(rule, now, AlertSample{At: now, Value: 95, Sequence: 10}, 90*time.Second)
	later := now.Add(time.Minute)
	if raised, _ := p.Observe(rule, later, AlertSample{At: later, Value: 95, Sequence: 10}, 90*time.Second); raised {
		t.Fatal("the same exporter sample was counted twice")
	}
	if raised, _ := p.Observe(rule, later, AlertSample{At: later, Value: 95, Sequence: 11}, 90*time.Second); !raised {
		t.Fatal("a distinct fresh sample should meet the duration")
	}
}

func TestAlertQuotaResetRequiresFreshConfirmedCycle(t *testing.T) {
	at := time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)
	end := at.Add(time.Minute)
	s := AlertResetProgress{}
	q := func(value float64, reset time.Time) *PhoneLimit {
		return &PhoneLimit{Used: &value, Reset: reset.Unix()}
	}
	if s.Observe(at, at, q(87, end), "pool-a") {
		t.Fatal("initial observation")
	}
	if s.Observe(end, end.Add(-10*time.Second), q(2, end.Add(5*time.Hour)), "pool-a") {
		t.Fatal("premature cycle change")
	}
	if s.Observe(end, end, nil, "pool-a") {
		t.Fatal("clock alone")
	}
	s = AlertResetProgress{}
	s.Observe(at, at, q(87, end), "pool-a")
	next := end.Add(time.Minute)
	if s.Observe(next, next, q(4, next.Add(5*time.Hour)), "pool-b") {
		t.Fatal("different pool")
	}
	s = AlertResetProgress{}
	s.Observe(at, at, q(87, end), "pool-a")
	if !s.Observe(next, next, q(4, next.Add(5*time.Hour)), "pool-a") {
		t.Fatal("valid reset missed")
	}
	if s.Observe(next.Add(time.Second), next, q(4, next.Add(5*time.Hour)), "pool-a") {
		t.Fatal("reset repeated")
	}
	if (AlertRule{Kind: AlertAIReset, Target: "claude", Metric: "5h"}).Valid() {
		t.Fatal("cache without reset time permitted")
	}
}
