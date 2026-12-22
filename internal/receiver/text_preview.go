package receiver

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"syncvoice/internal/translation"
)

type translationCatalog struct {
	Online  bool                         `json:"online"`
	Sources []translation.LanguageRoute  `json:"sources,omitempty"`
	Targets []translation.LanguageOption `json:"targets,omitempty"`
}

func (s *Server) textCatalog(phone *phoneSession) *translationCatalog {
	if s.options.TranslationStatus == nil || (!s.canSendText(phone, textCursor) && !s.canSendText(phone, textInbox)) {
		return nil
	}
	status := s.options.TranslationStatus()
	return &translationCatalog{Online: status.Online, Sources: status.Routes, Targets: status.Options}
}

type previewTextRequest struct {
	Text        string               `json:"text"`
	Source      translation.Language `json:"source"`
	Target      translation.Language `json:"target"`
	Destination textDestination      `json:"destination,omitempty"`
}

func (s *Server) previewText(w http.ResponseWriter, r *http.Request) {
	var input previewTextRequest
	if !readJSON(w, r, &input) {
		return
	}
	text, valid := formattedText(input.Text)
	if !valid {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_text"})
		return
	}
	token := bearerToken(r)
	phone, code, status := s.startTextPreview(token, input)
	if status != http.StatusOK {
		writeJSON(w, status, errorInfo{code})
		return
	}
	defer func() {
		s.mu.Lock()
		phone.previewing = false
		s.textPreviews--
		s.mu.Unlock()
	}()

	result, err := s.preview(r.Context(), input.Source, input.Target, text)
	result, valid = formattedText(result)
	s.mu.Lock()
	current := s.sessionLocked(token)
	allowed := current != nil && s.canSendText(current, input.Destination)
	s.mu.Unlock()
	switch {
	case current == nil:
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
	case !allowed:
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
	case errors.Is(err, translation.ErrTooManySegments):
		writeJSON(w, http.StatusBadRequest, errorInfo{"too_many_segments"})
	case err != nil:
		writeJSON(w, http.StatusBadGateway, errorInfo{"translation_failed"})
	case !valid:
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_translation"})
	case input.Destination == textCursor && strings.ContainsAny(result, "\n\t") && s.options.PasteFormatted == nil:
		writeJSON(w, http.StatusBadRequest, errorInfo{"unsupported_format"})
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, struct {
			Text string `json:"text"`
		}{result})
	}
}

func (s *Server) startTextPreview(token string, input previewTextRequest) (*phoneSession, string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(token)
	if phone == nil {
		return nil, "pair_required", http.StatusUnauthorized
	}
	if !s.canSendText(phone, input.Destination) {
		return nil, "permission_denied", http.StatusForbidden
	}
	catalog := s.textCatalog(phone)
	if catalog == nil || !catalog.Online {
		return nil, "translation_offline", http.StatusServiceUnavailable
	}
	target := slices.ContainsFunc(catalog.Targets, func(option translation.LanguageOption) bool {
		return option.Code == input.Target && !option.Unavailable
	})
	source := input.Source == "auto" || slices.ContainsFunc(catalog.Sources, func(route translation.LanguageRoute) bool {
		return route.Code == input.Source && slices.Contains(route.Targets, input.Target)
	})
	if !target || !source {
		return nil, "language_unavailable", http.StatusBadRequest
	}
	if phone.previewing || s.textPreviews >= 2 {
		return nil, "translation_busy", http.StatusTooManyRequests
	}
	phone.previewing = true
	s.textPreviews++
	return phone, "", http.StatusOK
}
