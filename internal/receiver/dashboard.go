package receiver

import (
	"bytes"
	"embed"
	"net/http"
	"strings"
	"time"

	ui "stathop/internal/receiver/web"
)

//go:embed web/studio.css web/composer.css web/workspace.css web/dashboard.css web/dashboard.js web/calendar.css web/calendar.js web/market.css web/market.js web/pomodoro-bell.wav web/dashboard-fonts/*
//go:embed web/dashboard-logos/*.png
//go:embed web/layout-preview.js
//go:embed web/stathop.webmanifest web/stathop-icon-*.png web/phone-presentation.js
var dashboardAssets embed.FS

// DashboardProviderIcon supplies the same embedded logo to the phone and desktop.
func DashboardProviderIcon(provider string) []byte {
	content, _ := dashboardAssets.ReadFile("web/dashboard-logos/" + provider + ".png")
	return content
}

func (s *Server) registerDashboard() {
	register := func(path, contentType string) {
		content, _ := dashboardAssets.ReadFile("web/" + path)
		s.mux.HandleFunc("GET /"+path, asset(contentType, content))
	}
	register("studio.css", "text/css; charset=utf-8")
	register("workspace.css", "text/css; charset=utf-8")
	register("composer.css", "text/css; charset=utf-8")
	register("dashboard.css", "text/css; charset=utf-8")
	register("dashboard.js", "text/javascript; charset=utf-8")
	register("calendar.css", "text/css; charset=utf-8")
	register("calendar.js", "text/javascript; charset=utf-8")
	register("market.css", "text/css; charset=utf-8")
	register("market.js", "text/javascript; charset=utf-8")
	register("phone-presentation.js", "text/javascript; charset=utf-8")
	register("stathop.webmanifest", "application/manifest+json")
	// Phones that installed the page before the app had its name ask for these.
	manifest, _ := dashboardAssets.ReadFile("web/stathop.webmanifest")
	s.mux.HandleFunc("GET /syncvoice.webmanifest", asset("application/manifest+json", manifest))
	s.mux.HandleFunc("GET /stathop-icon-64.png", asset("image/png", ui.AppIconPNG()))
	for _, size := range []string{"192", "512"} {
		content, _ := dashboardAssets.ReadFile("web/stathop-icon-" + size + ".png")
		icon := asset("image/png", content)
		s.mux.HandleFunc("GET /stathop-icon-"+size+".png", icon)
		s.mux.HandleFunc("GET /syncvoice-icon-"+size+".png", icon)
	}
	for _, provider := range []string{"claude", "codex", "antigravity"} {
		s.mux.HandleFunc("GET /dashboard-logos/"+provider+".png", asset("image/png", DashboardProviderIcon(provider)))
	}
	bell, _ := dashboardAssets.ReadFile("web/pomodoro-bell.wav")
	s.mux.HandleFunc("GET /pomodoro-bell.wav", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeContent(w, r, "pomodoro-bell.wav", time.Time{}, bytes.NewReader(bell))
	})
	s.mux.HandleFunc("GET /appearance.css", func(w http.ResponseWriter, r *http.Request) {
		asset("text/css; charset=utf-8", []byte(s.appearance().Sheet()))(w, r)
	})
	fonts, _ := dashboardAssets.ReadDir("web/dashboard-fonts")
	for _, font := range fonts {
		if strings.HasSuffix(font.Name(), ".woff2") {
			register("dashboard-fonts/"+font.Name(), "font/woff2")
		}
	}
	register("dashboard-fonts/LICENSE.txt", "text/plain; charset=utf-8")
	s.mux.HandleFunc("GET /api/dashboard", s.dashboard)
	s.registerCalendar()
	s.registerMarket()
	s.mux.HandleFunc("POST /api/dashboard/layout-receipt", s.dashboardLayoutReceipt)
}

// The page asks for its colors before pairing, so they carry nothing personal.
func (s *Server) appearance() ui.Appearance {
	if s.options.Appearance == nil {
		return ui.DefaultAppearance()
	}
	return s.options.Appearance()
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(bearerToken(r))
	switch {
	case phone == nil:
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
	case !phone.access.Has(ViewDashboard):
		writeJSON(w, http.StatusForbidden, errorInfo{"dashboard_denied"})
	case s.options.Dashboard == nil:
		writeJSON(w, http.StatusNotFound, errorInfo{"dashboard_unavailable"})
	default:
		snapshot := s.options.Dashboard()
		snapshot.Layout = phone.layout
		snapshot.Style = s.appearance().Version()
		snapshot.Market = s.options.Market.Enabled()
		if snapshot.Agenda != "" {
			snapshot.Agenda = agendaRevision(snapshot.Agenda, s.canOpenMeetings(phone))
		}
		if !snapshot.Host.Updated.IsZero() {
			age := time.Since(snapshot.Host.Updated).Milliseconds()
			snapshot.HostSampleAgeMS = &age
		}
		writeJSON(w, http.StatusOK, snapshot)
	}
}
