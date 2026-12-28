package receiver

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRememberedPhoneReusesItsIdentityAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "remembered.json")
	store, err := openRememberedPhones(path)
	if err != nil {
		t.Fatal(err)
	}
	host, _ := store.Endpoint()
	pub, secret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key := base64.RawURLEncoding.EncodeToString(pub)
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	server.options.Remembered = store
	server.options.RememberedInterface = "Wi-Fi"
	pair := func(code string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"code":%q,"token":%q,"rememberKey":%q}`, code, phoneToken, key)
		return request(server, "POST", "/api/pair", "", body, "Mobile iPhone Safari")
	}
	start := func(s *Server, interactive bool) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"key":%q,"interactive":%t}`, key, interactive)
		return request(s, "POST", "/api/remember/challenge", "", body)
	}
	sign := func(nonce string, secret ed25519.PrivateKey) string {
		signature := ed25519.Sign(secret, []byte(rememberContext+nonce))
		return fmt.Sprintf(`{"challenge":%q,"signature":%q}`, nonce, base64.RawURLEncoding.EncodeToString(signature))
	}
	challenge := func(s *Server, interactive bool) string {
		response := start(s, interactive)
		assertStatus(t, response, http.StatusOK)
		return decodeJSON[map[string]string](t, response)["challenge"]
	}
	connect := func(s *Server, body string) *httptest.ResponseRecorder {
		return request(s, "POST", "/api/remember/connect", "", body, "Mobile iPhone Safari")
	}

	assertStatus(t, start(server, true), http.StatusUnauthorized)
	assertStatus(t, pair(strings.Repeat("X", 22)), http.StatusGone)
	if store.HasPhones() {
		t.Fatal("invalid QR enrolled a phone")
	}
	beforePairing := time.Now()
	first := pair(qrCode(t, server))
	assertStatus(t, first, http.StatusOK)
	if !decodeJSON[sessionInfo](t, first).Remembered {
		t.Fatal("QR did not create a durable phone")
	}
	rememberedAt := store.Phones()[0].RememberedAt
	if rememberedAt.Before(beforePairing) || rememberedAt.After(time.Now()) {
		t.Fatalf("remembered time %v is outside the enrollment", rememberedAt)
	}
	if err = server.RenameDevice(server.Devices()[0].ID, "iPhone nhà"); err != nil {
		t.Fatal(err)
	}
	server.Close()
	reopened, err := openRememberedPhones(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved, _ := reopened.Endpoint(); saved != host {
		t.Fatal("the bookmark changed after restart")
	}
	if reopened.Network() != "Wi-Fi" {
		t.Fatal("the paired network interface was not kept")
	}
	if !reopened.Phones()[0].RememberedAt.Equal(rememberedAt) {
		t.Fatal("the remembered time changed after renaming and reopening")
	}
	next := newServer(testAddress, "PC", nil, nil)
	defer next.Close()
	next.options.Remembered = reopened
	assertStatus(t, request(next, "GET", "/api/session", phoneToken, ""), http.StatusUnauthorized)

	_, wrongSecret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	assertStatus(t, connect(next, sign(challenge(next, true), wrongSecret)), http.StatusUnauthorized)
	expired := challenge(next, true)
	proof := next.proofs[expired]
	proof.until = time.Now().Add(-time.Second)
	next.proofs[expired] = proof
	assertStatus(t, connect(next, sign(expired, secret)), http.StatusUnauthorized)

	signed := sign(challenge(next, true), secret)
	response := connect(next, signed)
	assertStatus(t, response, http.StatusOK)
	session := decodeJSON[sessionInfo](t, response)
	if session.Token == "" || session.Token == phoneToken || session.Device != "iPhone nhà" || !session.Remembered {
		t.Fatalf("unexpected renewed session %+v", session)
	}
	assertStatus(t, connect(next, signed), http.StatusUnauthorized)
	otherTab := connect(next, sign(challenge(next, true), secret))
	assertStatus(t, otherTab, http.StatusOK)
	if decodeJSON[sessionInfo](t, otherTab).Token != session.Token || len(next.Devices()) != 1 {
		t.Fatal("a second tab created a duplicate device")
	}

	next.Disconnect(next.Devices()[0].ID)
	assertStatus(t, start(next, false), http.StatusConflict)
	assertStatus(t, request(next, "GET", "/api/session", session.Token, ""), http.StatusUnauthorized)
	resumed := connect(next, sign(challenge(next, true), secret))
	assertStatus(t, resumed, http.StatusOK)
	active := decodeJSON[sessionInfo](t, resumed)
	outstanding := sign(challenge(next, false), secret)
	if err := next.ForgetPhone(key); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, request(next, "GET", "/api/session", active.Token, ""), http.StatusUnauthorized)
	assertStatus(t, connect(next, outstanding), http.StatusUnauthorized)
	assertStatus(t, start(next, true), http.StatusUnauthorized)
	forgotten, err := openRememberedPhones(path)
	if err != nil || forgotten.HasPhones() {
		t.Fatal("forgotten phone remained on disk", err)
	}
}

// Android 11 and older cannot look up a .local name.
func TestQRCodeOpensTheIPAddressAndOffersTheName(t *testing.T) {
	const name, direct = "http://stathop-example.local:47745", "http://192.168.1.12:47745"
	s := newServer("stathop-example.local:47745", "PC", nil, nil)
	defer s.Close()
	if address, _ := s.NewPairing(); !strings.HasPrefix(address, name+"/#") {
		t.Fatalf("QR code without a separate IP address = %q", address)
	}
	s.numeric = "192.168.1.12:47745"
	if address, _ := s.NewPairing(); !strings.HasPrefix(address, direct+"/#") {
		t.Fatalf("QR code = %q", address)
	}
	get := func(base, route, origin string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", base+route, nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		out := httptest.NewRecorder()
		s.ServeHTTP(out, req)
		return out
	}
	for _, base := range []string{name, direct} {
		res := get(base, "/api/address", "")
		assertStatus(t, res, http.StatusOK)
		if got := decodeJSON[map[string]string](t, res); got["name"] != name || got["direct"] != direct {
			t.Fatalf("addresses at %s = %v", base, got)
		}
	}
	if policy := get(direct, "/", "").Header().Get("Content-Security-Policy"); !strings.Contains(policy, "connect-src 'self' "+name+";") {
		t.Fatalf("the page cannot try the name: %s", policy)
	}
	if policy := get(name, "/", "").Header().Get("Content-Security-Policy"); !strings.Contains(policy, "connect-src 'self';") {
		t.Fatalf("the page at the name has more access than it needs: %s", policy)
	}
	res := get(name, "/api/address", direct)
	assertStatus(t, res, http.StatusOK)
	if got := res.Header().Get("Access-Control-Allow-Origin"); got != direct {
		t.Fatalf("allowed origin = %q", got)
	}
	// Only the page at this PC's own IP address may read, and only the addresses.
	assertStatus(t, get(name, "/api/address", "http://192.168.1.66:47745"), http.StatusForbidden)
	assertStatus(t, get(name, "/api/session", direct), http.StatusForbidden)
	assertStatus(t, get(direct, "/api/address", name), http.StatusForbidden)
}

func TestLANHostnameKeepsTheNumericAndroidShareLink(t *testing.T) {
	s := newServer("stathop-example.local:47745", "PC", nil, nil)
	s.numeric = "192.168.1.12:47745"
	defer s.Close()
	address, _ := s.NewPairing()
	_, code, _ := strings.Cut(address, "#")
	send := func(host, origin, route, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("POST", "http://"+host+route, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://"+origin)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		out := httptest.NewRecorder()
		s.ServeHTTP(out, req)
		return out
	}
	assertStatus(t, send(s.address, s.numeric, "/api/pair", "", "{}"), http.StatusForbidden)
	assertStatus(t, send("other.example", "other.example", "/api/pair", "", "{}"), http.StatusMisdirectedRequest)
	body := fmt.Sprintf(`{"code":%q,"token":%q}`, code, phoneToken)
	assertStatus(t, send(s.address, s.address, "/api/pair", "", body), http.StatusOK)
	res := send(s.address, s.address, "/api/share/link", phoneToken, "{}")
	assertStatus(t, res, http.StatusOK)
	shared := decodeJSON[map[string]string](t, res)
	if shared["url"] != s.origin+"/api/share" || !strings.HasPrefix(shared["link"], "http://"+s.numeric+"/#svs_") {
		t.Fatal("the Android link should use an address the existing Android app accepts")
	}
}

func TestRememberedAddressOutlivesTheOldName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "remembered.json")
	const old = "syncvoice-0123456789abcdef.local"
	pub, secret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key := base64.RawURLEncoding.EncodeToString(pub)
	open := func(phones string) *RememberedPhones {
		t.Helper()
		if err := os.WriteFile(path, fmt.Appendf(nil, `{"host":%q,"phones":[%s]}`, old, phones), 0o600); err != nil {
			t.Fatal(err)
		}
		store, err := openRememberedPhones(path)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	if host, _ := open("").Endpoint(); !localHost.MatchString(host) || strings.HasPrefix(host, "syncvoice") {
		t.Fatal("without phones the address can change:", host)
	}
	store := open(fmt.Sprintf(`{"key":%q,"label":"iPhone","access":%d,"lifetime":%d}`, key, FullAccess, time.Hour))
	if host, _ := store.Endpoint(); host != old {
		t.Fatal("the home screen of the phone has the old address:", host)
	}
	// The page that was open during the update signs with the old words.
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	server.options.Remembered = store
	for _, words := range []string{rememberContext, "SyncVoice reconnect v1\n", "Other reconnect v1\n"} {
		response := request(server, "POST", "/api/remember/challenge", "", fmt.Sprintf(`{"key":%q,"interactive":true}`, key))
		assertStatus(t, response, http.StatusOK)
		nonce := decodeJSON[map[string]string](t, response)["challenge"]
		signature := base64.RawURLEncoding.EncodeToString(ed25519.Sign(secret, []byte(words+nonce)))
		want := http.StatusOK
		if strings.HasPrefix(words, "Other") {
			want = http.StatusUnauthorized
		}
		assertStatus(t, request(server, "POST", "/api/remember/connect", "", fmt.Sprintf(`{"challenge":%q,"signature":%q}`, nonce, signature), "Mobile iPhone Safari"), want)
	}
}
