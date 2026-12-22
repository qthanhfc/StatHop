package translation

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

type LanguageOption struct {
	Code        Language `json:"code"`
	Name        string   `json:"name"`
	NameVI      string   `json:"nameVi,omitempty"`
	Unavailable bool     `json:"unavailable,omitempty"`
}

func (o LanguageOption) Label(english bool) string {
	if !english && o.NameVI != "" {
		return o.NameVI
	}
	return o.Name
}

type OutputStatus struct {
	Selected Language
	Options  []LanguageOption
	Online   bool
	Routes   []LanguageRoute
}

type LanguageRoute struct {
	LanguageOption
	Targets []Language `json:"targets"`
}

type Settings struct {
	mu      sync.RWMutex
	current LanguageOption
	options []LanguageOption
	online  bool
	routes  []LanguageRoute
}

func (s *Settings) Selected() Language {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.selectedCode()
}

func (s *Settings) selectedCode() Language {
	if s.current.Code == "" {
		return Original
	}
	return s.current.Code
}

func (s *Settings) Select(language Language) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if language == Original {
		s.current = LanguageOption{}
		return true
	}
	for _, option := range s.options {
		if option.Code == language {
			s.current = option
			return true
		}
	}
	return false
}

// Choice returns the selected option, or an empty option for Original.
func (s *Settings) Choice() LanguageOption {
	s.mu.RLock()
	defer s.mu.RUnlock()
	option := s.current
	option.Unavailable = false
	return option
}

// Restore brings back a saved choice before the provider has listed its models.
// Status reports it as unavailable until the provider offers it again.
func (s *Settings) Restore(option LanguageOption) {
	if !providerCode(option.Code) {
		return
	}
	if strings.TrimSpace(option.Name) == "" {
		option.Name = string(option.Code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = option
}

func (s *Settings) Status() OutputStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	status := OutputStatus{Selected: s.selectedCode(), Options: slices.Clone(s.options), Online: s.online, Routes: s.routes}
	if s.current.Code != "" && !slices.ContainsFunc(s.options, func(option LanguageOption) bool {
		return option.Code == s.current.Code
	}) {
		// Preserve the requested output when its model disappears. A send can
		// still fail and keep its draft while the model is being restored.
		missing := s.current
		missing.Unavailable = true
		status.Options = append(status.Options, missing)
	}
	return status
}

func (s *Settings) Watch(ctx context.Context, changed func()) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		updated := s.refresh(ctx, localService+"/languages")
		if updated && changed != nil && ctx.Err() == nil {
			changed()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Settings) refresh(ctx context.Context, endpoint string) bool {
	options, routes, err := readOptions(ctx, endpoint)
	s.mu.Lock()
	defer s.mu.Unlock()
	online := err == nil
	changed := s.online != online
	s.online = online
	if online {
		s.routes = routes
	}
	if online && !slices.Equal(s.options, options) {
		s.options = options
		changed = true
	}
	return changed
}

func readOptions(ctx context.Context, endpoint string) ([]LanguageOption, []LanguageRoute, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, nil, err
	}
	res, err := localClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("LibreTranslate languages returned HTTP %d", res.StatusCode)
	}
	var languages []struct {
		Code    Language   `json:"code"`
		Name    string     `json:"name"`
		Targets []Language `json:"targets"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 256<<10)).Decode(&languages); err != nil {
		return nil, nil, err
	}
	if languages == nil {
		return nil, nil, errors.New("LibreTranslate returned an invalid language list")
	}

	names := make(map[Language]string, len(languages))
	targets := make(map[Language]bool, len(languages))
	for _, language := range languages {
		if !providerCode(language.Code) {
			continue
		}
		names[language.Code] = strings.TrimSpace(language.Name)
		for _, target := range language.Targets {
			if target != language.Code {
				targets[target] = true
			}
		}
	}
	var options []LanguageOption
	for code, name := range names {
		if targets[code] {
			if name == "" {
				name = string(code)
			}
			options = append(options, LanguageOption{Code: code, Name: name, NameVI: vietnameseNames[code]})
		}
	}
	slices.SortFunc(options, func(a, b LanguageOption) int {
		if byName := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); byName != 0 {
			return byName
		}
		return cmp.Compare(a.Code, b.Code)
	})
	var routes []LanguageRoute
	for _, language := range languages {
		name, ok := names[language.Code]
		if !ok {
			continue
		}
		var available []Language
		for _, target := range language.Targets {
			if _, known := names[target]; known && target != language.Code && !slices.Contains(available, target) {
				available = append(available, target)
			}
		}
		if len(available) != 0 {
			if name == "" {
				name = string(language.Code)
			}
			option := LanguageOption{Code: language.Code, Name: name, NameVI: vietnameseNames[language.Code]}
			routes = append(routes, LanguageRoute{LanguageOption: option, Targets: available})
		}
	}
	slices.SortFunc(routes, func(a, b LanguageRoute) int { return cmp.Compare(a.Name, b.Name) })
	return options, routes, nil
}

func providerCode(code Language) bool {
	return code != "" && code != Original && code != "auto" &&
		string(code) == strings.TrimSpace(string(code))
}

// Other installed languages use the name reported by LibreTranslate.
var vietnameseNames = map[Language]string{
	"en": "Tiếng Anh",
	"vi": "Tiếng Việt",
	"ja": "Tiếng Nhật",
	"ko": "Tiếng Hàn",
	"zh": "Tiếng Trung giản thể",
	"zt": "Tiếng Trung phồn thể",
	"fr": "Tiếng Pháp",
	"de": "Tiếng Đức",
	"es": "Tiếng Tây Ban Nha",
}
