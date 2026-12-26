package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type number float64

// UnmarshalJSON accepts the text in which the source sends decimals.
func (n *number) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || value < 0 || value > 1e18 {
		return fmt.Errorf("invalid number %q", text)
	}
	*n = number(value)
	return nil
}

type ticker struct {
	Symbol   string `json:"symbol"`
	Open     number `json:"openPrice"`
	High     number `json:"highPrice"`
	Low      number `json:"lowPrice"`
	Last     number `json:"lastPrice"`
	Turnover number `json:"quoteVolume"`
	Closed   int64  `json:"closeTime"`
	Trades   int64  `json:"count"`
}

var errBadSymbol = errors.New("the source does not know a symbol")

type statusError struct {
	code int
	wait time.Duration
}

func (e statusError) Error() string { return "the price source answered " + strconv.Itoa(e.code) }

// pauseOf is how long to wait after the source asked for fewer requests.
func pauseOf(err error) time.Duration {
	var status statusError
	if !errors.As(err, &status) {
		return 0
	}
	switch status.code {
	case http.StatusTooManyRequests, http.StatusTeapot:
		return max(status.wait, time.Minute)
	case http.StatusForbidden, http.StatusUnavailableForLegalReasons:
		return time.Minute
	}
	return 0
}

func problemOf(err error) string {
	var status statusError
	switch {
	case err == nil:
		return ""
	case !errors.As(err, &status):
		return "offline"
	case status.code == http.StatusForbidden || status.code == http.StatusUnavailableForLegalReasons:
		return "refused"
	case status.code == http.StatusTooManyRequests || status.code == http.StatusTeapot:
		return "busy"
	}
	return "failed"
}

type source struct {
	address string
	client  *http.Client
}

func newSource(address string) source {
	return source{address: address, client: &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (s source) get(ctx context.Context, path string, query url.Values, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.address+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	const limit = 4 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		var reply struct {
			Code int `json:"code"`
		}
		if res.StatusCode == http.StatusBadRequest && json.Unmarshal(body, &reply) == nil && reply.Code == -1121 {
			return errBadSymbol
		}
		seconds, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		return statusError{res.StatusCode, time.Duration(min(max(seconds, 0), 3600)) * time.Second}
	}
	if len(body) > limit || json.Unmarshal(body, into) != nil {
		return statusError{code: http.StatusBadGateway}
	}
	return nil
}

// tickers reads the last 24 hours of the symbols, or of all symbols for none.
func (s source) tickers(ctx context.Context, symbols []string) ([]ticker, error) {
	query := url.Values{"type": {"MINI"}}
	if len(symbols) > 0 {
		list, err := json.Marshal(symbols)
		if err != nil {
			return nil, err
		}
		query.Set("symbols", string(list))
	}
	var found []ticker
	err := s.get(ctx, "/api/v3/ticker/24hr", query, &found)
	return found, err
}

// candles returns the time in seconds and the closing price of each interval.
func (s source) candles(ctx context.Context, symbol, interval string, count int) ([][2]float64, error) {
	var rows [][]json.RawMessage
	err := s.get(ctx, "/api/v3/klines", url.Values{"symbol": {symbol}, "interval": {interval}, "limit": {strconv.Itoa(count)}}, &rows)
	if err != nil {
		return nil, err
	}
	points := make([][2]float64, 0, len(rows))
	for _, row := range rows {
		var opened int64
		var price number
		if len(row) < 5 || json.Unmarshal(row[0], &opened) != nil || json.Unmarshal(row[4], &price) != nil {
			return nil, statusError{code: http.StatusBadGateway}
		}
		points = append(points, [2]float64{float64(opened / 1000), float64(price)})
	}
	return points, nil
}
