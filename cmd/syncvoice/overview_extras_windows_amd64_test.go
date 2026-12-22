package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"syncvoice/internal/overview"
)

func TestPhoneExtrasFollowConfiguredSourcesWithoutSecrets(t *testing.T) {
	now := time.Now()
	d := &desktop{}
	o := &d.dashboard.overview
	o.phoneSnapshot.Store(&overview.PhoneDashboard{Host: overview.PhoneHost{Name: "PC"}})
	d.publishPhoneExtras(now)
	if s := o.phoneSnapshot.Load(); s.Calendar != nil || s.CI != nil || s.ExtraAI != nil || s.Host.Name != "PC" {
		t.Fatalf("unconfigured sources = %+v", s)
	}

	tokens := int64(1200)
	o.utilities.settings = utilitySettings{CalendarLink: []byte("protected-link"), Repo: "owner/repo", Branch: "main"}
	o.utilities.calendar = utilityRead[overview.CalendarPreview]{updated: now, data: overview.CalendarPreview{Events: []overview.CalendarEvent{{Title: "Họp", Start: now.Add(time.Hour)}}}}
	o.utilities.github = utilityRead[[]overview.GitHubRun]{updated: now.Add(-time.Hour), data: []overview.GitHubRun{{ID: 9, Name: "Build", Status: "completed", Conclusion: "failure", Created: now}}}
	o.additionalAI = []*additionalAIMonitor{{
		config: additionalAIConfig{ID: 1, Name: "Nguồn riêng", Source: "https://private.example/usage", Secret: []byte("key-secret")},
		read:   utilityRead[overview.AdditionalAIUsage]{updated: now, err: errors.New("offline"), data: overview.AdditionalAIUsage{TodayTokens: &tokens}},
	}}
	d.publishPhoneExtras(now)
	s := o.phoneSnapshot.Load()
	if len(s.Calendar.Events) != 1 || s.Calendar.Stale || s.CI.Runs[0].State != "failure" || !s.CI.Stale ||
		len(s.ExtraAI) != 1 || !s.ExtraAI[0].Stale || *s.ExtraAI[0].Usage.TodayTokens != tokens {
		t.Fatalf("extras = %+v %+v %+v", s.Calendar, s.CI, s.ExtraAI)
	}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private.example", "secret", "protected", "cHJvdGVjdGVk"} {
		if strings.Contains(string(data), private) {
			t.Errorf("the phone snapshot contains %q", private)
		}
	}

	// A disconnected source disappears instead of leaving its last values.
	o.utilities.settings, o.additionalAI = utilitySettings{}, nil
	d.publishPhoneExtras(now)
	if s := o.phoneSnapshot.Load(); s.Calendar != nil || s.CI != nil || s.ExtraAI != nil {
		t.Fatal("removed sources stayed on the phone")
	}
}
