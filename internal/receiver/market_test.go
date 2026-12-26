package receiver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"syncvoice/internal/market"
	"syncvoice/internal/overview"
)

func TestMarketFollowsTheRightsOfThePhone(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v3/klines" {
			w.Write([]byte(`[[1798111235000,"1","2","0.5","1.25","10"],[1798111535000,"1","2","0.5","1.75","10"]]`))
			return
		}
		w.Write([]byte(`[{"symbol":"XRPUSDT","openPrice":"1","highPrice":"3","lowPrice":"1","lastPrice":"2","quoteVolume":"5","closeTime":9,"count":3}]`))
	}))
	defer source.Close()
	prices := market.New(market.DefaultSettings(), source.URL, func(market.Settings) error { return nil })
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	const viewer, files = "viewer-phone", "files-phone"
	server.mu.Lock()
	server.openSessionLocked(viewer, "Android", ViewDashboard, SessionLifetime, RememberedPhone{})
	server.openSessionLocked(files, "Android", ReceiveFiles|SendFiles, SessionLifetime, RememberedPhone{})
	server.mu.Unlock()
	server.options.Dashboard = func() overview.PhoneDashboard { return overview.PhoneDashboard{} }
	offered := func() bool {
		return decodeJSON[overview.PhoneDashboard](t, request(server, http.MethodGet, "/api/dashboard", viewer, "")).Market
	}
	paths := []string{"/api/market", "/api/market?view=card", "/api/market/chart?id=BTCUSDT&span=day", "/api/market/search?text=x"}
	for _, path := range paths {
		assertStatus(t, request(server, http.MethodGet, path, viewer, ""), http.StatusNotFound)
	}
	if offered() {
		t.Fatal("a PC without prices offered them")
	}
	server.options.Market = prices
	if !offered() {
		t.Fatal("the prices were not offered")
	}
	for _, path := range paths {
		for token, want := range map[string]int{viewer: http.StatusOK, files: http.StatusForbidden, "stranger": http.StatusUnauthorized, "": http.StatusUnauthorized} {
			assertStatus(t, request(server, http.MethodGet, path, token, ""), want)
		}
	}
	post := func(token, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		reply := request(server, http.MethodPost, "/api/market/changes", token, body)
		assertStatus(t, reply, want)
		return reply
	}
	if page := decodeJSON[market.View](t, post(viewer, `{"action":"add","id":"XRPUSDT"}`, http.StatusOK)); page.Count != 5 || page.Items[4].Code != "XRP" {
		t.Fatalf("%+v", page)
	}
	if card := decodeJSON[market.View](t, request(server, http.MethodGet, "/api/market?view=card", viewer, "")); len(card.Items) != 4 || card.Count != 5 {
		t.Fatalf("%+v", card)
	}
	post(files, `{"action":"remove","id":"XRPUSDT"}`, http.StatusForbidden)
	post(viewer, `{"action":"add","id":"NOPEUSDT"}`, http.StatusConflict)
	post(viewer, `{"action":"add","id":"https://evil.example"}`, http.StatusBadRequest)
	post(viewer, `{"action":"remove","id":"XRPUSDT","off":true}`, http.StatusBadRequest)
	assertStatus(t, request(server, http.MethodGet, "/api/market/chart?id=BTCUSDT&span=decade", viewer, ""), http.StatusBadRequest)
	assertStatus(t, request(server, http.MethodGet, "/api/market/search?text="+strings.Repeat("x", 80), viewer, ""), http.StatusBadRequest)
	if err := prices.Switch(false); err != nil || offered() {
		t.Fatal("switched off prices are still offered", err)
	}
	assertStatus(t, request(server, http.MethodGet, "/api/market", viewer, ""), http.StatusNotFound)
}
