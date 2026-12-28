package adblock

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"stathop/internal/userdata"
)

type WindowsFilter struct {
	operation sync.Mutex
	mu        sync.Mutex

	path          string
	automaticPath string
	configErr     error
	automatic     bool
	allowed       []string
	loadErr       error
	changing      bool
	closed        bool
	problem       error
	resolver      *resolver
	listener      *dnsListeners
	guard         *guard
	wifi          *wifiShare
	until         time.Time
	timer         *time.Timer
}

type WindowsState struct {
	Automatic         bool
	Changing          bool
	On                bool
	Paused            time.Time
	NeedsReset        bool
	WaitingForNetwork bool
	Problem           error
	BlockedQueries    uint64
}

func OpenWindowsFilter() *WindowsFilter {
	filter := new(WindowsFilter)
	dir, err := userdata.Settings()
	if err != nil {
		filter.configErr, filter.problem = err, err
		return filter
	}
	filter.path = filepath.Join(dir, "dns-allowlist.txt")
	filter.automaticPath = filepath.Join(dir, "dns-automatic.txt")
	filter.allowed, filter.loadErr = readAllowlist(filter.path)
	saved, err := os.ReadFile(filter.automaticPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		// The filter changes the DNS settings of the PC, so it waits until
		// somebody turns it on. Up to v1.0.2 it started by itself. A PC that has
		// used StatHop before keeps that, and the answer is saved for next time.
		filter.automatic = usedBefore(dir)
		_ = filter.saveAutomatic(filter.automatic)
	case err == nil:
		filter.automatic, err = strconv.ParseBool(strings.TrimSpace(string(saved)))
		if err != nil {
			filter.problem = errors.New("invalid saved DNS startup setting")
		}
	default:
		filter.problem = fmt.Errorf("read DNS startup setting: %w", err)
	}
	return filter
}

func readAllowlist(path string) ([]string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxAllowlistBytes+1))
	if err != nil {
		return nil, err
	}
	return ParseAllowlist(string(data))
}

func (f *WindowsFilter) Allowlist() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.allowed, "\r\n")
}

func (f *WindowsFilter) SaveAllowlist(text string) error {
	allowed, err := ParseAllowlist(text)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.configErr != nil {
		return f.configErr
	}
	if err := saveDNSSetting(f.path, strings.Join(allowed, "\n")); err != nil {
		return err
	}
	f.allowed, f.loadErr = allowed, nil
	f.updatePolicy()
	return nil
}

// usedBefore must run before this start writes its log.
func usedBefore(dir string) bool {
	entries, _ := os.ReadDir(dir)
	return slices.ContainsFunc(entries, func(entry os.DirEntry) bool { return !entry.IsDir() || entry.Name() == "logs" })
}

func saveDNSSetting(path, value string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".dns-setting-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = io.WriteString(file, value)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (f *WindowsFilter) State() WindowsState {
	f.mu.Lock()
	defer f.mu.Unlock()
	state := WindowsState{
		Automatic: f.automatic, Changing: f.changing, On: f.guard != nil,
		WaitingForNetwork: errors.Is(f.problem, errDNSNetwork), Problem: f.problem,
	}
	if state.On {
		state.NeedsReset = f.guard.stopped()
		state.BlockedQueries = f.resolver.blockedQueries.Load()
		if time.Now().Before(f.until) {
			state.Paused = f.until
		}
	}
	return state
}

// WatchAutomatic retries when the network is still coming up. A refused
// elevation or other setup error waits for an explicit retry in the dialog.
func (f *WindowsFilter) WatchAutomatic(ctx context.Context, owner uintptr) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		_ = f.enable(ctx, owner, false)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (f *WindowsFilter) Enable(owner uintptr) error {
	return f.enable(context.Background(), owner, true)
}

func (f *WindowsFilter) enable(ctx context.Context, owner uintptr, manual bool) error {
	f.operation.Lock()
	defer f.operation.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	if f.closed || f.guard != nil {
		f.mu.Unlock()
		return nil
	}
	canRetry := f.problem == nil || errors.Is(f.problem, errDNSNetwork)
	if !manual && (!f.automatic || !canRetry) {
		f.mu.Unlock()
		return nil
	}
	if manual {
		if err := f.saveAutomatic(true); err != nil {
			f.mu.Unlock()
			return err
		}
		f.automatic = true
	}
	if f.loadErr != nil {
		err := fmt.Errorf("load saved DNS allowlist: %w", f.loadErr)
		f.problem = err
		f.mu.Unlock()
		return err
	}
	f.changing = true
	allowed := slices.Clone(f.allowed)
	f.mu.Unlock()

	err := f.activate(ctx, owner, allowed)
	f.mu.Lock()
	f.changing, f.problem = false, err
	f.mu.Unlock()
	return err
}

func (f *WindowsFilter) activate(ctx context.Context, owner uintptr, allowed []string) error {
	inspectCtx, cancel := context.WithTimeout(ctx, 14*time.Second)
	entries, err := inspectDNS(inspectCtx)
	cancel()
	if err != nil {
		return err
	}
	plan, err := preparePlan(entries)
	if err != nil {
		return err
	}
	r := newResolver(plan.upstreams, allowed)
	if !r.upstreamReachable() {
		return fmt.Errorf("%w: the existing DNS servers did not answer the connectivity check", errDNSNetwork)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	listener, err := listenLocal(r, plan.loopbacks...)
	if err != nil {
		return fmt.Errorf("open local DNS port 53: %w", err)
	}
	worker, err := launchGuard(owner, plan)
	if err != nil {
		listener.close()
		return err
	}
	f.mu.Lock()
	r.setPolicy(f.allowed, f.until)
	f.resolver, f.listener, f.guard = r, listener, worker
	f.mu.Unlock()
	if err := worker.awaitReady(); err != nil {
		restoreErr := worker.restore()
		if restoreErr == nil || errors.Is(restoreErr, errGuardBusy) ||
			errors.Is(restoreErr, errPending) || errors.Is(restoreErr, errApply) {
			f.closeListener()
		}
		return err
	}
	return nil
}

func (f *WindowsFilter) Disable(owner uintptr) error {
	return f.stop(owner, false)
}

// Shutdown restores Windows DNS without changing the user's startup setting.
func (f *WindowsFilter) Shutdown(owner uintptr) error {
	return f.stop(owner, true)
}

func (f *WindowsFilter) stop(owner uintptr, quitting bool) error {
	f.operation.Lock()
	defer f.operation.Unlock()
	var sharingErr error
	if quitting {
		sharingErr = f.stopWiFiShare()
	}
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return sharingErr
	}
	var preferenceErr error
	if !quitting {
		f.automatic, f.problem = false, nil
		preferenceErr = f.saveAutomatic(false)
	}
	worker := f.guard
	if worker == nil {
		f.closed = quitting
		f.mu.Unlock()
		return errors.Join(preferenceErr, sharingErr)
	}
	f.changing = true
	f.mu.Unlock()

	restoreErr := worker.restore()
	if restoreErr != nil && worker.stopped() {
		restoreErr = recoverDNS(owner)
	}
	if restoreErr == nil {
		f.closeListener()
	}
	f.mu.Lock()
	f.changing = false
	f.closed = quitting && restoreErr == nil
	f.mu.Unlock()
	return errors.Join(preferenceErr, restoreErr, sharingErr)
}

func (f *WindowsFilter) saveAutomatic(automatic bool) error {
	if f.configErr != nil {
		return f.configErr
	}
	if err := saveDNSSetting(f.automaticPath, strconv.FormatBool(automatic)+"\n"); err != nil {
		return fmt.Errorf("save DNS startup setting: %w", err)
	}
	return nil
}

// Close lets the elevated guard restore DNS on exit without opening a second
// UAC prompt. A failure leaves the startup restore task available.
func (f *WindowsFilter) Close() {
	f.operation.Lock()
	defer f.operation.Unlock()
	_ = f.stopWiFiShare()
	f.mu.Lock()
	f.closed = true
	worker := f.guard
	f.mu.Unlock()
	if worker != nil {
		_ = worker.restore()
		f.closeListener()
	}
}

func (f *WindowsFilter) closeListener() {
	f.mu.Lock()
	listener, worker := f.listener, f.guard
	f.listener, f.guard, f.resolver = nil, nil, nil
	f.clearPauseIfIdle()
	f.mu.Unlock()
	listener.close()
	worker.close()
}

func (f *WindowsFilter) clearPauseIfIdle() {
	if f.resolver != nil || f.wifi != nil {
		return
	}
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	f.until = time.Time{}
}

func (f *WindowsFilter) TogglePause() {
	f.mu.Lock()
	defer f.mu.Unlock()
	pcActive := f.guard != nil && !f.guard.stopped()
	wifiActive := f.wifi != nil && !f.wifi.firewall.stopped()
	if f.changing || (!pcActive && !wifiActive) {
		return
	}
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	if time.Now().Before(f.until) {
		f.until = time.Time{}
	} else {
		deadline := time.Now().Add(pauseDuration)
		f.until = deadline
		f.timer = time.AfterFunc(pauseDuration, func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.until == deadline {
				f.until = time.Time{}
				f.timer = nil
				f.updatePolicy()
			}
		})
	}
	f.updatePolicy()
}

func (f *WindowsFilter) updatePolicy() {
	if f.resolver != nil {
		f.resolver.setPolicy(f.allowed, f.until)
		_ = windows.SetEvent(f.guard.flush)
	}
	if f.wifi != nil {
		f.wifi.resolver.setPolicy(f.allowed, f.until)
	}
}
