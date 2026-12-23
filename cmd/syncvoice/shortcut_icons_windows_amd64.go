package main

import (
	"context"
	"encoding/base64"
	"net/url"
	"strings"
	"time"

	"syncvoice/internal/siteicon"
)

// shortcutIcon is one remembered lookup. Empty data means that there was no icon,
// and the built-in picture stays until the next try.
type shortcutIcon struct {
	data  []byte
	retry time.Time
}

const (
	shortcutIconRetry   = 10 * time.Minute
	shortcutIconTimeout = 12 * time.Second
)

// iconSource identifies the icon, so renaming, recoloring and moving a shortcut
// keep it. Key shortcuts only use built-in pictures.
func (app windowsMediaApp) iconSource() string {
	switch app.Kind {
	case "", "app":
		return "app:" + app.id()
	case "website":
		if address, err := url.Parse(app.Target); err == nil && address.Host != "" {
			return "site:" + strings.ToLower(address.Scheme+"://"+address.Host)
		}
	}
	return ""
}

// glyph names the built-in picture that the phone and the PC show without an icon.
func (app windowsMediaApp) glyph() string {
	switch app.Kind {
	case "website":
		return "browser"
	case "keys", "command":
		return app.Target
	}
	return ""
}

func readShortcutIcon(app windowsMediaApp) []byte {
	if app.Kind != "website" {
		return windowsMediaAppIcon(app)
	}
	ctx, cancel := context.WithTimeout(context.Background(), shortcutIconTimeout)
	defer cancel()
	icon, _ := siteicon.Fetch(ctx, app.Target)
	return icon
}

// icon can wait for Windows or for a website, so never call it on the UI thread.
// Phones and the PC window that ask at the same time share one lookup.
func (s *windowsMediaSettings) icon(id string) []byte {
	for {
		s.mu.Lock()
		app, found := s.selectedApp(id)
		source := app.iconSource()
		if !found || source == "" {
			s.mu.Unlock()
			return nil
		}
		if known, ok := s.icons[source]; ok && (len(known.data) > 0 || time.Now().Before(known.retry)) {
			s.mu.Unlock()
			return known.data
		}
		if wait, busy := s.iconLoads[source]; busy {
			s.mu.Unlock()
			<-wait
			continue
		}
		done := make(chan struct{})
		s.iconLoads[source] = done
		read := s.readIcon
		s.mu.Unlock()

		data := read(app)

		s.mu.Lock()
		delete(s.iconLoads, source)
		if s.usesIcon(source) {
			s.icons[source] = shortcutIcon{data: data, retry: time.Now().Add(shortcutIconRetry)}
			if len(data) > 0 {
				s.iconRevision++
			}
		}
		s.mu.Unlock()
		close(done)
		return data
	}
}

// usesIcon and dropUnusedIcons expect the caller's lock.
func (s *windowsMediaSettings) usesIcon(source string) bool {
	for _, app := range s.selected {
		if app.iconSource() == source {
			return true
		}
	}
	return false
}

func (s *windowsMediaSettings) dropUnusedIcons() {
	for source := range s.icons {
		if !s.usesIcon(source) {
			delete(s.icons, source)
		}
	}
	s.iconRevision++ // A shortcut can also start to use an icon that is already here.
}

// iconChanges returns the icons for the page when they differ from revision, and
// the shortcuts that still need a lookup.
func (s *windowsMediaSettings) iconChanges(revision int) (icons map[string]string, current int, missing []string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now()
	for _, app := range s.selected {
		source := app.iconSource()
		if source == "" {
			continue
		}
		if known, ok := s.icons[source]; !ok || len(known.data) == 0 && now.After(known.retry) {
			missing = append(missing, app.id())
		}
	}
	if s.iconRevision == revision {
		return nil, revision, missing
	}
	icons = map[string]string{}
	for _, app := range s.selected {
		if known := s.icons[app.iconSource()]; len(known.data) > 0 {
			icons[app.id()] = base64.StdEncoding.EncodeToString(known.data)
		}
	}
	return icons, s.iconRevision, missing
}

// loadShortcutIcons looks up missing icons a few at a time and refreshes the
// page as each one arrives.
func (s *studioView) loadShortcutIcons(missing []string) {
	if s.iconsBusy || len(missing) == 0 {
		return
	}
	s.iconsBusy = true
	d := s.owner
	settings := d.mediaApps
	queue := make(chan string, len(missing))
	for _, id := range missing {
		queue <- id
	}
	close(queue)
	const workers = 4
	done := make(chan struct{}, workers)
	for range workers {
		go func() {
			for id := range queue {
				if len(settings.icon(id)) > 0 {
					d.onUI(s.refresh)
				}
			}
			done <- struct{}{}
		}()
	}
	go func() {
		for range workers {
			<-done
		}
		d.onUI(func() {
			s.iconsBusy = false
			s.refresh() // Shortcuts may have changed meanwhile.
		})
	}()
}
