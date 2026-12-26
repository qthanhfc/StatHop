package main

import (
	"context"
	"sync/atomic"
	"time"

	"syncvoice/internal/market"
	"syncvoice/internal/overview"
)

type phoneDashboardState struct {
	market          *market.Service
	phoneSeen       atomic.Int64
	phoneSnapshot   atomic.Pointer[overview.PhoneDashboard]
	phoneOS         string
	sensors         overview.PhoneSensors
	sensorsRead     time.Time
	sensorsBusy     bool
	weather         *overview.PhoneWeather
	weatherPlace    overview.WeatherPlace
	weatherRead     time.Time
	weatherCancel   context.CancelFunc
	weatherRevision uint64
	sourceReads     map[string]sourceRead
	supplementalAI  overview.PhoneAI
	localAI         overview.LocalPhoneAI
	claudeRead      localAIRead
	antigravityRead localAIRead
	tokensRead      localAIRead
	tokenReaders    map[string]*overview.TokenReader // used by one reading at a time
}

type localAIRead struct {
	started time.Time
	busy    bool
}

func (read *localAIRead) start(ctx context.Context, now time.Time, manual bool) bool {
	if ctx == nil || ctx.Err() != nil || read.busy || !manual && now.Sub(read.started) < time.Minute {
		return false
	}
	read.started, read.busy = now, true
	return true
}

func (d *desktop) phoneDashboard() overview.PhoneDashboard {
	o := &d.dashboard.overview
	o.phoneSeen.Store(time.Now().Unix())
	var view overview.PhoneDashboard
	if snapshot := o.phoneSnapshot.Load(); snapshot != nil {
		view = *snapshot
	}
	view = d.phoneView(view, time.Now())
	view.Agenda = d.agenda.currentRevision(view.Display.Private)
	return view
}

func (d *desktop) refreshPhoneDashboard() {
	o := &d.dashboard.overview
	if o.ctx == nil || o.ctx.Err() != nil {
		return
	}
	now := time.Now()
	d.refreshPhoneSensors(now)
	d.refreshWeather(now, false)
}

func (d *desktop) refreshPhoneSensors(now time.Time) {
	o := &d.dashboard.overview
	if o.ctx == nil || o.ctx.Err() != nil {
		return
	}
	if !o.sensorsBusy && now.Sub(o.sensorsRead) >= 12*time.Second {
		o.sensorsRead = now
		o.sensorsBusy = true
		go func(ctx context.Context) {
			sensors := overview.ReadPhoneSensors(ctx)
			d.onUI(func() {
				o.sensors = sensors
				o.sensorsBusy = false
				d.finishComputerCheck(time.Now())
			})
		}(o.ctx)
	}
}

func (d *desktop) refreshClaudePhoneAI(now time.Time, manual bool) {
	o := &d.dashboard.overview
	if !o.claudeRead.start(o.ctx, now, manual) {
		return
	}
	go func(ctx context.Context) {
		quota := overview.ReadLocalClaudePhoneAI(ctx, now)
		d.onUI(func() {
			o.localAI.ClaudeQuota = quota
			o.claudeRead.busy = false
			finished := time.Now()
			claude := quota.HasMetrics() && sourceFresh(quota.Updated, finished, 25*time.Minute) ||
				sourceFresh(o.localAI.ClaudeTokens.Updated, finished, 15*time.Minute)
			d.recordSourceRead("claude", claude, finished)
			d.publishPhoneDashboard(finished, o.supplementalAI)
			d.studio.refresh()
		})
	}(o.ctx)
}

// refreshTokenLogs adds up the tokens of the sessions on this PC. The first
// reading may take a while; later ones only read what was added.
func (d *desktop) refreshTokenLogs(now time.Time, manual bool) {
	o := &d.dashboard.overview
	if !o.tokensRead.start(o.ctx, now, manual) {
		return
	}
	if o.tokenReaders == nil {
		o.tokenReaders = map[string]*overview.TokenReader{"claude": overview.NewClaudeTokenReader(), "codex": overview.NewCodexTokenReader()}
	}
	readers := o.tokenReaders
	go func(ctx context.Context) {
		read := func(source string, roots []string, log *overview.TokenLog) {
			ctx, done := context.WithTimeout(ctx, 40*time.Second)
			defer done()
			started := time.Now()
			result, ok := readers[source].Read(ctx, roots, started)
			slow := ctx.Err() != nil
			d.onUI(func() {
				if ok {
					// Tell what was found once, for a source that shows no numbers.
					if log.Updated.IsZero() || log.Skipped != result.Skipped {
						d.logger().Info("session files read", "source", source, "files", result.Files, "skipped", result.Skipped, "ms", time.Since(started).Milliseconds())
					}
					*log = result
				} else if log.Updated.IsZero() {
					d.logger().Info("no session totals", "source", source, "unfinished", slow)
				}
				d.publishPhoneDashboard(time.Now(), o.supplementalAI)
				d.studio.refresh()
			})
		}
		read("claude", overview.ClaudeSessionRoots(), &o.localAI.ClaudeTokens)
		read("codex", overview.CodexSessionRoots(), &o.localAI.CodexTokens)
		d.onUI(func() { o.tokensRead.busy = false })
	}(o.ctx)
}

func (d *desktop) refreshAntigravityPhoneAI(now time.Time, manual bool) {
	o := &d.dashboard.overview
	if !o.antigravityRead.start(o.ctx, now, manual) {
		return
	}
	go func(ctx context.Context) {
		usage := overview.ReadLocalAntigravityPhoneAI(ctx)
		d.onUI(func() {
			o.localAI.Antigravity = usage
			o.antigravityRead.busy = false
			finished := time.Now()
			d.recordSourceRead("antigravity", usage.HasMetrics() && sourceFresh(usage.Updated, finished, 3*time.Minute), finished)
			d.publishPhoneDashboard(finished, o.supplementalAI)
			d.studio.refresh()
		})
	}(o.ctx)
}

func (d *desktop) publishPhoneDashboard(now time.Time, supplemental overview.PhoneAI) {
	o := &d.dashboard.overview
	usage := supplemental.WithCodex(o.codexData, now).WithLocalUsage(o.localAI, now).WithCollector(o.collector, now)
	o.supplementalAI = supplemental
	var lastUsage overview.PhoneAI
	if last := o.phoneSnapshot.Load(); last != nil {
		lastUsage = last.AI
	}
	location := o.weatherPlace.DashboardLocation()
	snapshot := &overview.PhoneDashboard{
		Host:     d.currentPhoneHost(),
		AI:       usage.WithLastUsage(lastUsage, now),
		Location: &location,
	}
	for key, service := range map[string]*overview.PhoneUsage{
		"claude": &snapshot.AI.Claude, "codex": &snapshot.AI.Codex, "antigravity": &snapshot.AI.Antigravity,
	} {
		if result, ok := o.sourceReads[key]; ok {
			service.Stale = !result.OK && !service.Updated.After(result.At) && service.HasMetrics()
		}
	}
	o.setPhoneVPS(snapshot, now)
	o.setPhoneExtras(snapshot, now)
	if o.weather != nil && now.Sub(o.weather.Updated) < 90*time.Minute {
		snapshot.Weather = o.weather
	}
	o.phoneSnapshot.Store(snapshot)
}

func (d *desktop) publishPhoneVPS(now time.Time) {
	o := &d.dashboard.overview
	if current := o.phoneSnapshot.Load(); current != nil {
		next := *current
		o.setPhoneVPS(&next, now)
		o.phoneSnapshot.Store(&next)
	}
}

func (o *desktopOverview) setPhoneVPS(snapshot *overview.PhoneDashboard, now time.Time) {
	snapshot.VPSList = o.phoneVPSSnapshots(now)
	snapshot.VPS = nil
	if len(snapshot.VPSList) > 0 {
		snapshot.VPS = &snapshot.VPSList[0]
	}
}

// publishPhoneExtras updates the additional AI card without
// waiting for the next full snapshot.
func (d *desktop) publishPhoneExtras(now time.Time) {
	o := &d.dashboard.overview
	if current := o.phoneSnapshot.Load(); current != nil {
		next := *current
		o.setPhoneExtras(&next, now)
		o.phoneSnapshot.Store(&next)
	}
}

func (o *desktopOverview) setPhoneExtras(snapshot *overview.PhoneDashboard, now time.Time) {
	snapshot.ExtraAI = nil
	for _, monitor := range o.additionalAI {
		snapshot.ExtraAI = append(snapshot.ExtraAI, overview.PhoneExtraAI{Name: monitor.config.Name,
			Updated: monitor.read.updated, Stale: monitor.read.stale(now), Usage: monitor.read.data})
	}
}
