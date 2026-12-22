package receiver

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestPhoneLatencyUsesOnlyTheSelectedSession(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	assertStatus(t, pairRequest(server, qrCode(t, server), otherToken), http.StatusOK)
	const session, reply = "/api/session", "/api/session/latency"
	probe := func(token string) uint64 {
		t.Helper()
		return decodeJSON[sessionInfo](t, request(server, "GET", session, token, "")).LatencyProbe
	}
	if probe(phoneToken) != 0 || server.WatchPhoneLatency(1) != nil || probe(otherToken) != 0 {
		t.Fatal("received an unsolicited probe or sample")
	}
	first := probe(phoneToken)
	if first == 0 || probe(phoneToken) != 0 {
		t.Fatal("expected a single probe for the selected phone")
	}
	body := fmt.Sprintf(`{"probe":%d}`, first)
	assertStatus(t, request(server, "POST", reply, "", body), http.StatusUnauthorized)
	assertStatus(t, request(server, "POST", reply, otherToken, body), http.StatusConflict)
	if server.WatchPhoneLatency(1) != nil {
		t.Fatal("a different session reported a sample")
	}
	assertStatus(t, request(server, "POST", reply, phoneToken, body), http.StatusOK)
	if sample := server.WatchPhoneLatency(1); sample == nil || *sample < 0 {
		t.Fatalf("expected a successful sample, got %v", sample)
	}
	assertStatus(t, request(server, "POST", reply, phoneToken, body), http.StatusConflict)
	if server.WatchPhoneLatency(2) != nil || probe(phoneToken) != 0 {
		t.Fatal("the old phone's measurement followed the selection")
	}
	second := probe(otherToken)
	if second == 0 || second == first {
		t.Fatal("expected a new probe after changing phones")
	}
	assertStatus(t, request(server, "POST", reply, otherToken, body), http.StatusConflict)
	server.mu.Lock()
	server.phoneLatency.sent = time.Now().Add(-phoneLatencyTimeout)
	server.mu.Unlock()
	assertStatus(t, request(server, "POST", reply, otherToken, fmt.Sprintf(`{"probe":%d}`, second)), http.StatusConflict)
	if server.WatchPhoneLatency(2) != nil || probe(otherToken) == 0 {
		t.Fatal("the expired probe blocked a fresh measurement")
	}
}
