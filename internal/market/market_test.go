package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// exchange answers like the public market data host.
type exchange struct {
	*httptest.Server
	mu     sync.Mutex
	prices map[string]string // by symbol; a missing one is not traded
	status int
	calls  []string
}

func newExchange(t *testing.T) *exchange {
	e := &exchange{prices: map[string]string{"BTCUSDT": "50231.61", "ETHUSDT": "1604.27", "BNBUSDT": "471.00", "SOLUSDT": "62.28",
		"SHIBUSDT": "0.00000812", "ETHBTC": "0.0319", "DOGEUSDT": "0.0911"}}
	e.Server = httptest.NewServer(e)
	t.Cleanup(e.Close)
	return e
}

func (e *exchange) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, r.URL.Path)
	if e.status != 0 {
		w.Header().Set("Retry-After", "90")
		w.WriteHeader(e.status)
		return
	}
	const closed = 1798197635004
	switch r.URL.Path {
	case "/api/v3/ticker/24hr":
		var wanted []string
		if list := r.URL.Query().Get("symbols"); list != "" {
			json.Unmarshal([]byte(list), &wanted)
		} else {
			for id := range e.prices {
				wanted = append(wanted, id)
			}
		}
		rows := []string{}
		for _, id := range wanted {
			price, ok := e.prices[id]
			if !ok {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"code":-1121,"msg":"Invalid symbol."}`)
				return
			}
			turnover := map[string]int{"BTCUSDT": 900, "ETHUSDT": 700, "DOGEUSDT": 50}[id] + 1
			rows = append(rows, fmt.Sprintf(`{"symbol":%q,"openPrice":"1.5","highPrice":"3","lowPrice":"1","lastPrice":%q,"volume":"5","quoteVolume":"%d.25","openTime":1,"closeTime":%d,"firstId":1,"lastId":2,"count":7}`,
				id, price, turnover, closed))
		}
		if r.URL.Query().Get("symbols") == "" {
			rows = append(rows, fmt.Sprintf(`{"symbol":"LUNAUSDT","openPrice":"0","highPrice":"0","lowPrice":"0","lastPrice":"9","quoteVolume":"0","closeTime":%d,"count":0}`, closed),
				`{"symbol":"OLDUSDT","openPrice":"1","highPrice":"1","lowPrice":"1","lastPrice":"9","quoteVolume":"9999","closeTime":1700000000000,"count":3}`)
		}
		fmt.Fprint(w, "["+strings.Join(rows, ",")+"]")
	case "/api/v3/klines":
		fmt.Fprint(w, `[[1798111235000,"1","2","0.5","1.25","10",1798111299999,"9",3,"1","1","0"],[1798111535000,"1","2","0.5","1.75","10",1798111599999,"9",3,"1","1","0"]]`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (e *exchange) set(change func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	change()
}

func (e *exchange) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.calls)
}

func testService(t *testing.T, address string) (*Service, *[]Settings) {
	var saved []Settings
	return New(DefaultSettings(), address, func(s Settings) error { saved = append(saved, s); return nil }), &saved
}

func TestNothingIsReadUntilSomebodyLooks(t *testing.T) {
	e := newExchange(t)
	s, _ := testService(t, e.URL)
	s.every = 10 * time.Millisecond
	var mu sync.Mutex
	clock := time.Now()
	s.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	time.Sleep(60 * time.Millisecond)
	if e.count() != 0 {
		t.Fatal("prices were read while nobody looked")
	}
	view, err := s.Look(0)
	if err != nil || view.AgeMS != nil || len(view.Items) != 4 || view.Items[0].Price != 0 {
		t.Fatalf("%+v %v", view, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		view, _ = s.Look(0)
		if view.AgeMS != nil && len(view.Items[3].Line) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no prices: %+v", view)
		}
		time.Sleep(5 * time.Millisecond)
	}
	btc := view.Items[0]
	if btc.Code != "BTC" || btc.Name != "Bitcoin" || btc.Price != 50231.61 || btc.Open != 1.5 || btc.High != 3 || btc.Volume != 901.25 || btc.Line[1] != 1.75 {
		t.Fatalf("%+v", btc)
	}
	mu.Lock()
	clock = clock.Add(lookFor + time.Second)
	mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	idle := e.count()
	time.Sleep(80 * time.Millisecond)
	if e.count() != idle {
		t.Fatal("prices are still read after everybody left")
	}
}

func TestASymbolThatIsNoLongerTradedDoesNotStopTheOthers(t *testing.T) {
	e := newExchange(t)
	s, _ := testService(t, e.URL)
	s.Look(0)
	e.set(func() { delete(e.prices, "BNBUSDT") })
	s.read(t.Context())
	s.read(t.Context())
	view, _ := s.Look(0)
	if view.Problem != "" || view.AgeMS == nil || view.Items[0].Price == 0 || !view.Items[2].Gone || view.Items[2].Price != 0 || view.Items[3].Price != 62.28 {
		t.Fatalf("%+v", view)
	}
	if err := s.Edit(t.Context(), Change{Action: "remove", ID: "BNBUSDT"}); err != nil {
		t.Fatal(err)
	}
}

func TestAFailedReadingKeepsTheLastPrices(t *testing.T) {
	e := newExchange(t)
	s, _ := testService(t, e.URL)
	s.read(t.Context())
	for status, want := range map[int]string{500: "failed", 451: "refused", 429: "busy"} {
		e.set(func() { e.status = status })
		pause := s.read(t.Context())
		view, _ := s.Look(0)
		if view.Problem != want || view.Items[0].Price != 50231.61 || view.AgeMS == nil {
			t.Fatalf("%d: %+v", status, view)
		}
		if status == 429 && pause != 90*time.Second || status == 500 && pause != 0 {
			t.Fatalf("%d pauses %v", status, pause)
		}
	}
	e.set(func() { e.status = 0 })
	s.read(t.Context())
	if view, _ := s.Look(0); view.Problem != "" {
		t.Fatal(view.Problem)
	}
	e.Close()
	s.read(t.Context())
	if view, _ := s.Look(0); view.Problem != "offline" || view.Items[0].Price == 0 {
		t.Fatalf("%+v", view)
	}
}

func TestSearchAndEdit(t *testing.T) {
	e := newExchange(t)
	s, saved := testService(t, e.URL)
	ctx := t.Context()
	ids := func(text string) string {
		found, err := s.Search(ctx, text)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, l := range found {
			out = append(out, l.Code)
		}
		return strings.Join(out, ",")
	}
	// Halted symbols and other quote currencies are left out.
	if got := ids(""); !strings.HasPrefix(got, "BTC,ETH,DOGE,") || strings.Contains(got, "LUNA") || strings.Contains(got, "OLD") || len(strings.Split(got, ",")) != 6 {
		t.Fatal(got)
	}
	if ids("eth") != "ETH" || ids("shiba") != "SHIB" || ids(" doge ") != "DOGE" || ids("zzz") != "" || e.count() != 1 {
		t.Fatal(ids("eth"), ids("shiba"), ids("doge"), e.count())
	}
	order := func() string { return strings.ReplaceAll(strings.Join(s.Settings().Symbols, ","), "USDT", "") }
	for _, step := range []struct {
		change Change
		err    error
		want   string
	}{
		{Change{Action: "add", ID: "DOGEUSDT"}, nil, "BTC,ETH,BNB,SOL,DOGE"},
		{Change{Action: "add", ID: "DOGEUSDT"}, nil, "BTC,ETH,BNB,SOL,DOGE"},
		{Change{Action: "add", ID: "OLDUSDT"}, ErrUnknown, "BTC,ETH,BNB,SOL,DOGE"},
		{Change{Action: "add", ID: "ETHBTC"}, ErrInvalid, "BTC,ETH,BNB,SOL,DOGE"},
		{Change{Action: "top", ID: "SOLUSDT"}, nil, "SOL,BTC,ETH,BNB,DOGE"},
		{Change{Action: "move", ID: "SOLUSDT", Step: 1}, nil, "BTC,SOL,ETH,BNB,DOGE"},
		{Change{Action: "move", ID: "BTCUSDT", Step: -1}, nil, "BTC,SOL,ETH,BNB,DOGE"},
		{Change{Action: "move", ID: "BTCUSDT", Step: 3}, ErrInvalid, "BTC,SOL,ETH,BNB,DOGE"},
		{Change{Action: "remove", ID: "ETHUSDT"}, nil, "BTC,SOL,BNB,DOGE"},
		{Change{Action: "remove", ID: "ETHUSDT"}, ErrUnknown, "BTC,SOL,BNB,DOGE"},
	} {
		if err := s.Edit(ctx, step.change); !errors.Is(err, step.err) || order() != step.want {
			t.Fatalf("%+v: %v, %s", step.change, err, order())
		}
	}
	if len(*saved) != 4 {
		t.Fatalf("saved %d times", len(*saved))
	}
	full := Settings{}
	for i := range MaxSymbols {
		full.Symbols = append(full.Symbols, fmt.Sprintf("C%dUSDT", i))
	}
	if err := s.Replace(full); err != nil {
		t.Fatal(err)
	}
	if err := s.Edit(ctx, Change{Action: "add", ID: "BTCUSDT"}); !errors.Is(err, ErrFull) {
		t.Fatal(err)
	}
}

func TestAnUnsavedEditChangesNothing(t *testing.T) {
	s := New(DefaultSettings(), "http://127.0.0.1:1", func(Settings) error { return errors.New("disk full") })
	if err := s.Edit(t.Context(), Change{Action: "remove", ID: "BTCUSDT"}); !errors.Is(err, ErrNotKept) || len(s.Settings().Symbols) != 4 {
		t.Fatal(err, s.Settings())
	}
}

func TestSwitchedOff(t *testing.T) {
	e := newExchange(t)
	s, _ := testService(t, e.URL)
	if err := s.Switch(false); err != nil || s.Enabled() || s.watched() {
		t.Fatal(err)
	}
	_, look := s.Look(0)
	_, search := s.Search(t.Context(), "")
	_, chart := s.Chart(t.Context(), "BTCUSDT", "day")
	for _, err := range []error{look, search, chart, s.Edit(t.Context(), Change{Action: "top", ID: "SOLUSDT"})} {
		if !errors.Is(err, ErrOff) {
			t.Fatal(err)
		}
	}
	if e.count() != 0 {
		t.Fatal("the source was asked while prices are off")
	}
	var none *Service
	if none.Enabled() {
		t.Fatal("a missing service is enabled")
	}
}

func TestChart(t *testing.T) {
	e := newExchange(t)
	s, _ := testService(t, e.URL)
	for range 2 {
		points, err := s.Chart(t.Context(), "BTCUSDT", "week")
		if err != nil || len(points) != 2 || points[1] != [2]float64{1798111535, 1.75} {
			t.Fatal(points, err)
		}
	}
	if e.count() != 1 {
		t.Fatal("the chart was not kept")
	}
	if _, err := s.Chart(t.Context(), "DOGEUSDT", "week"); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
	if _, err := s.Chart(t.Context(), "BTCUSDT", "decade"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestSettings(t *testing.T) {
	if !DefaultSettings().Valid() || !(Settings{}).Valid() {
		t.Fatal("valid settings were refused")
	}
	for _, bad := range [][]string{{"BTCUSDT", "BTCUSDT"}, {"USDT"}, {"btcUSDT"}, {"BTC&USDT"}, {"BTCEUR"}, {"AUSDT", "BUSDT", "CUSDT", "DUSDT", "EUSDT", "FUSDT"}} {
		if (Settings{Symbols: bad}).Valid() {
			t.Fatal(bad)
		}
	}
	if s := New(Settings{Symbols: []string{"x"}}, "", nil); len(s.Settings().Symbols) != 4 {
		t.Fatal("damaged settings were kept")
	}
	// A longer list of another version keeps what fits.
	other := Settings{RedUp: true, Symbols: []string{"us:SPY", "AUSDT", "vn:FPT", "BUSDT", "CUSDT", "AUSDT", "DUSDT", "EUSDT", "FUSDT"}}
	if s := New(other, "", nil).Settings(); !s.RedUp || strings.Join(s.Symbols, " ") != "AUSDT BUSDT CUSDT DUSDT EUSDT" {
		t.Fatal(s)
	}
	// A list that was emptied on purpose stays empty.
	if s := New(Settings{Symbols: []string{}}, "", nil); len(s.Settings().Symbols) != 0 {
		t.Fatal("an empty list was replaced")
	}
}
