package market

import (
	"context"
	"errors"
	"slices"
	"time"
)

type chartKey struct{ id, span string }

type chart struct {
	points [][2]float64
	at     time.Time
}

// spans are the periods of the large chart.
var spans = map[string]struct {
	interval string
	count    int
	keep     time.Duration
}{
	"day":   {"5m", 288, 30 * time.Second},
	"week":  {"1h", 168, 2 * time.Minute},
	"month": {"4h", 180, 5 * time.Minute},
	"year":  {"1d", 365, 10 * time.Minute},
}

// Chart returns the time in seconds and the price of each point of a period
// for a watched symbol.
func (s *Service) Chart(ctx context.Context, id, span string) ([][2]float64, error) {
	choice, ok := spans[span]
	if !ok {
		return nil, ErrInvalid
	}
	key := chartKey{id, span}
	s.mu.Lock()
	off, watched := s.settings.Off, slices.Contains(s.settings.Symbols, id) && !s.gone[id]
	known := s.charts[key]
	now := s.now()
	for other, c := range s.charts {
		if now.Sub(c.at) > 15*time.Minute {
			delete(s.charts, other)
		}
	}
	s.mu.Unlock()
	switch {
	case off:
		return nil, ErrOff
	case !watched:
		return nil, ErrUnknown
	case known.points != nil && now.Sub(known.at) < choice.keep:
		return known.points, nil
	}
	points, err := s.source.candles(ctx, id, choice.interval, choice.count)
	if err != nil {
		return nil, errors.Join(ErrNotRead, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.charts[key] = chart{points, s.now()}
	return points, nil
}
