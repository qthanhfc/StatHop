package receiver

import (
	"errors"
	"net/http"

	"syncvoice/internal/market"
)

func (s *Server) registerMarket() {
	s.mux.HandleFunc("GET /api/market", s.market)
	s.mux.HandleFunc("GET /api/market/chart", s.marketChart)
	s.mux.HandleFunc("GET /api/market/search", s.marketSearch)
	s.mux.HandleFunc("POST /api/market/changes", s.marketChange)
}

// marketPhone checks the session. The prices belong to the board.
func (s *Server) marketPhone(w http.ResponseWriter, r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(bearerToken(r))
	switch {
	case phone == nil || phone.disconnected || s.closed:
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
	case !phone.access.Has(ViewDashboard):
		writeJSON(w, http.StatusForbidden, errorInfo{"dashboard_denied"})
	case !s.options.Market.Enabled():
		writeJSON(w, http.StatusNotFound, errorInfo{"market_unavailable"})
	default:
		return true
	}
	return false
}

func marketFailed(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, market.ErrOff):
		writeJSON(w, http.StatusNotFound, errorInfo{"market_unavailable"})
	case errors.Is(err, market.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
	case errors.Is(err, market.ErrUnknown):
		writeJSON(w, http.StatusConflict, errorInfo{"market_symbol_unknown"})
	case errors.Is(err, market.ErrFull):
		writeJSON(w, http.StatusConflict, errorInfo{"market_full"})
	case errors.Is(err, market.ErrNotKept):
		writeJSON(w, http.StatusServiceUnavailable, errorInfo{"market_not_saved"})
	default:
		writeJSON(w, http.StatusServiceUnavailable, errorInfo{"market_source_failed"})
	}
}

// market answers with every symbol, or with the few that a card shows.
func (s *Server) market(w http.ResponseWriter, r *http.Request) {
	if !s.marketPhone(w, r) {
		return
	}
	top := 0
	if r.URL.Query().Get("view") == "card" {
		top = 4
	}
	view, err := s.options.Market.Look(top)
	if err != nil {
		marketFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) marketChart(w http.ResponseWriter, r *http.Request) {
	if !s.marketPhone(w, r) {
		return
	}
	points, err := s.options.Market.Chart(r.Context(), r.URL.Query().Get("id"), r.URL.Query().Get("span"))
	if err != nil {
		marketFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"points": points})
}

func (s *Server) marketSearch(w http.ResponseWriter, r *http.Request) {
	if !s.marketPhone(w, r) {
		return
	}
	found, err := s.options.Market.Search(r.Context(), r.URL.Query().Get("text"))
	if err != nil {
		marketFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": found})
}

func (s *Server) marketChange(w http.ResponseWriter, r *http.Request) {
	var change market.Change
	if !readJSON(w, r, &change) || !s.marketPhone(w, r) {
		return
	}
	if err := s.options.Market.Edit(r.Context(), change); err != nil {
		marketFailed(w, err)
		return
	}
	view, err := s.options.Market.Look(0)
	if err != nil {
		marketFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
