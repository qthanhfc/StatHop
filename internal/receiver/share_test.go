package receiver

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"stathop/internal/translation"
)

func setupShare(t *testing.T, server *Server, browserToken string) string {
	t.Helper()
	response := request(server, "POST", "/api/share/link", browserToken, `{}`)
	assertStatus(t, response, http.StatusOK)
	settings := decodeJSON[map[string]string](t, response)
	token := strings.TrimPrefix(settings["authorization"], "Bearer ")
	if !strings.HasPrefix(token, "svs_") || len(token) != 36 ||
		settings["link"] != "http://"+testAddress+"/#"+token || settings["url"] != "http://"+testAddress+"/api/share" {
		t.Fatal("unexpected sharing settings")
	}
	return token
}

func shareWithoutOrigin(server *Server, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "http://"+testAddress+"/api/share", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, r)
	return response
}

func TestSharingCredentialsAreBoundToThePairedDevice(t *testing.T) {
	server := newServer(testAddress, "PC", func(string) Delivery { return Sent }, nil)
	assertStatus(t, request(server, "POST", "/api/share/link", "", `{}`), http.StatusUnauthorized)
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken, "iPhone"), http.StatusOK)
	assertStatus(t, pairRequest(server, qrCode(t, server), otherToken, "Android"), http.StatusOK)
	iphone := setupShare(t, server, phoneToken)
	android := setupShare(t, server, otherToken)
	if android == iphone || iphone != setupShare(t, server, phoneToken) || len(server.Devices()) != 2 {
		t.Fatal("share setup should reuse its own device credential")
	}

	assertStatus(t, request(server, "POST", "/api/share/link", iphone, `{}`), http.StatusUnauthorized)
	assertStatus(t, request(server, "GET", "/api/session", iphone, ""), http.StatusUnauthorized)
	assertStatus(t, request(server, "POST", "/api/send", iphone, `{"sequence":1,"text":"hello"}`), http.StatusUnauthorized)
	assertStatus(t, shareWithoutOrigin(server, phoneToken, `{"text":"hello"}`), http.StatusUnauthorized)
	assertStatus(t, request(server, "GET", "/api/share", iphone, ""), http.StatusOK)
	server.Disconnect(1)
	assertStatus(t, request(server, "GET", "/api/share", iphone, ""), http.StatusUnauthorized)
	assertStatus(t, shareWithoutOrigin(server, iphone, `{"text":"hello"}`), http.StatusUnauthorized)
	assertStatus(t, request(server, "GET", "/api/share", android, ""), http.StatusOK)
	server.Close()
	assertStatus(t, request(server, "GET", "/api/share", android, ""), http.StatusUnauthorized)
}

func TestUnconfirmedSharingRetriesDoNotTypeTwice(t *testing.T) {
	var inserted []string
	server := newServer(testAddress, "PC", func(text string) Delivery {
		inserted = append(inserted, text)
		return Sent
	}, nil)
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	token := setupShare(t, server, phoneToken)
	const selection = `{"text":"Tôi ở Đà Nẵng.\n今日は 🌱"}`
	var replies [5]*httptest.ResponseRecorder
	var group sync.WaitGroup
	for i := range replies {
		group.Go(func() { replies[i] = shareWithoutOrigin(server, token, selection) })
	}
	group.Wait()
	for _, reply := range replies {
		assertStatus(t, reply, http.StatusOK)
		if got := decodeJSON[shareResult](t, reply); got.Result != "sent" || got.Receipt != "1" {
			t.Fatalf("receipt = %+v", got)
		}
	}
	if !slices.Equal(inserted, []string{"Tôi ở Đà Nẵng. 今日は 🌱"}) {
		t.Fatalf("retry inserted %q", inserted)
	}
	response := shareWithoutOrigin(server, token, `{"text":"Đoạn tiếp theo"}`)
	if got := decodeJSON[shareResult](t, response); got.Result != "previous_sent" || got.Receipt != "1" {
		t.Fatalf("pending receipt = %+v", got)
	}
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, `{"sequence":1,"text":"Từ trình duyệt"}`), http.StatusOK)
	for range 2 {
		assertStatus(t, shareWithoutOrigin(server, token, `{"confirm":"1"}`), http.StatusOK)
	}
	if got := decodeJSON[shareResult](t, shareWithoutOrigin(server, token, selection)); got.Receipt != "2" {
		t.Fatalf("intentional repeat = %+v", got)
	}
	assertStatus(t, shareWithoutOrigin(server, token, `{"confirm":"1"}`), http.StatusOK)
	if got := decodeJSON[shareResult](t, shareWithoutOrigin(server, token, selection)); got.Receipt != "2" {
		t.Fatalf("after stale confirmation = %+v", got)
	}
	if want := []string{"Tôi ở Đà Nẵng. 今日は 🌱", "Từ trình duyệt", "Tôi ở Đà Nẵng. 今日は 🌱"}; !slices.Equal(inserted, want) {
		t.Fatalf("inserted %q, want %q", inserted, want)
	}
}

func TestSharingRetriesThroughTheDesktopTranslationPipeline(t *testing.T) {
	var inserted []string
	server := pairedTranslationServer(t, func(text string) Delivery {
		inserted = append(inserted, text)
		return Sent
	})
	token := setupShare(t, server, phoneToken)
	server.options.CaptureFocus = nil
	calls := 0
	server.translate = func(_ context.Context, target translation.Language, text string) (string, error) {
		calls++
		if target != translation.English || text != "Tôi sẽ gửi tài liệu." {
			t.Fatalf("translate(%q, %q)", target, text)
		}
		if calls == 1 {
			return "", errors.New("LibreTranslate unavailable")
		}
		return "I'll send the document.", nil
	}
	const selection = `{"text":"Tôi sẽ gửi tài liệu."}`
	for _, want := range []string{"translation_failed", "translation_ready", "sent", "sent"} {
		reply := shareWithoutOrigin(server, token, selection)
		assertStatus(t, reply, http.StatusOK)
		got := decodeJSON[shareResult](t, reply)
		if got.Result != want || (got.Receipt == "1") != (want == "sent") {
			t.Fatalf("result %+v, want %s", got, want)
		}
		if want != "sent" && len(inserted) != 0 {
			t.Fatalf("inserted before translation and focus confirmation: %q", inserted)
		}
	}
	if calls != 2 || !slices.Equal(inserted, []string{"I'll send the document."}) {
		t.Fatalf("translation calls = %d, inserted %q", calls, inserted)
	}
}

// lastingPhone is a remembered phone on a PC that can start again.
type lastingPhone struct {
	t        *testing.T
	path     string
	key      string
	inserted []string
	server   *Server
}

func newLastingPhone(t *testing.T) *lastingPhone {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := &lastingPhone{t: t, path: filepath.Join(t.TempDir(), "phones.json"), key: base64.RawURLEncoding.EncodeToString(public)}
	p.start()
	p.pair()
	return p
}

func (p *lastingPhone) start() {
	p.t.Helper()
	store, err := openRememberedPhones(p.path)
	if err != nil {
		p.t.Fatal(err)
	}
	if p.server != nil {
		p.server.Close()
	}
	p.server = newServer(testAddress, "PC", func(text string) Delivery {
		p.inserted = append(p.inserted, text)
		return Sent
	}, nil)
	p.server.options.Remembered = store
	p.t.Cleanup(p.server.Close)
}

func (p *lastingPhone) pair() {
	p.t.Helper()
	body := fmt.Sprintf(`{"code":%q,"token":%q,"rememberKey":%q}`, qrCode(p.t, p.server), phoneToken, p.key)
	assertStatus(p.t, request(p.server, "POST", "/api/pair", "", body, "iPhone"), http.StatusOK)
}

func (p *lastingPhone) details(body string) (shareDetails, string) {
	p.t.Helper()
	response := request(p.server, "POST", "/api/share/link", phoneToken, body)
	assertStatus(p.t, response, http.StatusOK)
	details := decodeJSON[shareDetails](p.t, response)
	return details, strings.TrimPrefix(details.Authorization, "Bearer ")
}

func (p *lastingPhone) say(token, text string) (shareResult, int) {
	p.t.Helper()
	r := httptest.NewRequest("POST", "http://"+testAddress+"/api/share/dictation", strings.NewReader(fmt.Sprintf(`{"text":%q}`, text)))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	p.server.ServeHTTP(response, r)
	return decodeJSON[shareResult](p.t, response), response.Code
}

func (p *lastingPhone) refused(token, result string) {
	p.t.Helper()
	before := len(p.inserted)
	got, status := p.say(token, "Không được gõ")
	if status != http.StatusUnauthorized || got.Result != result || got.Message == "" || len(p.inserted) != before {
		p.t.Fatalf("status %d, result %+v, want %s", status, got, result)
	}
}

func TestALastingCodeTypesWithoutASession(t *testing.T) {
	p := newLastingPhone(t)
	first, session := p.details(`{}`)
	if first.Lasting || !first.CanLast || first.Dictation != "http://"+testAddress+"/api/share/dictation" {
		t.Fatalf("details = %+v", first)
	}
	on, lasting := p.details(`{"lasting":true}`)
	if !on.Lasting || lasting == session || !shareCode.MatchString(lasting) || on.Link != "http://"+testAddress+"/#"+lasting {
		t.Fatalf("details = %+v", on)
	}
	for _, body := range []string{`{}`, `{"lasting":true}`} {
		if _, again := p.details(body); again != lasting {
			t.Fatal("looking at the code changed it")
		}
	}

	p.start() // No session is left.
	if len(p.server.Devices()) != 0 {
		t.Fatal("the phone has a session")
	}
	if got, status := p.say(lasting, "Xin chào "); status != http.StatusOK || got.Result != "sent" {
		t.Fatalf("status %d, %+v", status, got)
	}
	if got := decodeJSON[shareResult](t, shareWithoutOrigin(p.server, lasting, `{"text":"Chữ được chọn"}`)); got.Result != "previous_sent" {
		t.Fatalf("the share sheet lost its receipts: %+v", got)
	}
	p.refused(session, "pair_required")
	// The code only sends text.
	assertStatus(t, request(p.server, "GET", "/api/session", lasting, ""), http.StatusUnauthorized)
	assertStatus(t, request(p.server, "POST", "/api/share/link", lasting, `{}`), http.StatusUnauthorized)
	assertStatus(t, request(p.server, "POST", "/api/send", lasting, `{"sequence":1,"text":"hello"}`), http.StatusUnauthorized)
	if !slices.Equal(p.inserted, []string{"Xin chào "}) {
		t.Fatalf("inserted %q", p.inserted)
	}

	p.pair()
	if off, token := p.details(`{"lasting":false}`); off.Lasting || token == lasting {
		t.Fatalf("details = %+v", off)
	}
	p.refused(lasting, "pair_required")
	_, next := p.details(`{"lasting":true}`)
	if next == lasting {
		t.Fatal("switching it on again brought the old code back")
	}
	p.start()
	p.refused(lasting, "pair_required")
	if _, status := p.say(next, "Mã mới"); status != http.StatusOK {
		t.Fatal("the new code does not work after a restart")
	}
}

func TestTheOwnerCanStopALastingCode(t *testing.T) {
	p := newLastingPhone(t)
	_, lasting := p.details(`{"lasting":true}`)
	device := p.server.Devices()[0].ID
	if err := p.server.SetDeviceAccess(device, FullAccess&^UseInput); err != nil {
		t.Fatal(err)
	}
	p.refused(lasting, "phone_paused")
	if err := p.server.SetDeviceAccess(device, FullAccess); err != nil {
		t.Fatal(err)
	}
	if _, status := p.say(lasting, "Được phép lại"); status != http.StatusOK {
		t.Fatal("the code did not come back with the permission")
	}
	p.server.Disconnect(device)
	p.refused(lasting, "phone_paused")
	p.pair()
	if _, status := p.say(lasting, "Kết nối lại"); status != http.StatusOK {
		t.Fatal("the code did not come back with the phone")
	}
	if err := p.server.ForgetPhone(p.key); err != nil {
		t.Fatal(err)
	}
	p.refused(lasting, "pair_required")
	p.start()
	p.refused(lasting, "pair_required")

	p.pair()
	_, lasting = p.details(`{"lasting":true}`)
	if err := p.server.RevokeAll(); err != nil {
		t.Fatal(err)
	}
	p.refused(lasting, "pair_required")
}

func TestOnlyARememberedPhoneHasALastingCode(t *testing.T) {
	server := newServer(testAddress, "PC", func(string) Delivery { return Sent }, nil)
	defer server.Close()
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken, "iPhone"), http.StatusOK)
	response := request(server, "POST", "/api/share/link", phoneToken, `{"lasting":true}`)
	assertStatus(t, response, http.StatusOK)
	if got := decodeJSON[shareDetails](t, response); got.Lasting || got.CanLast {
		t.Fatalf("details = %+v", got)
	}
}

func TestAnUnreadableLastingCodeKeepsThePhone(t *testing.T) {
	p := newLastingPhone(t)
	p.details(`{"lasting":true}`)
	data, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	state["phones"].([]any)[0].(map[string]any)["share"] = base64.StdEncoding.EncodeToString([]byte("another account"))
	data, _ = json.Marshal(state)
	if err := os.WriteFile(p.path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	p.start()
	p.pair()
	if details, _ := p.details(`{}`); details.Lasting || !details.CanLast {
		t.Fatalf("details = %+v", details)
	}
}

func TestDictationNeedsNoReceipts(t *testing.T) {
	p := newLastingPhone(t)
	_, lasting := p.details(`{"lasting":true}`)
	for _, text := range []string{"Câu một. ", "Câu hai. ", "Câu hai. ", "Dòng một\nDòng hai"} { // The third is a request that the phone sent again.
		if got, status := p.say(lasting, text); status != http.StatusOK || got.Result != "sent" {
			t.Fatalf("%q: status %d, %+v", text, status, got)
		}
	}
	p.server.lasting[p.key].share.sent = time.Now().Add(-repeatedDictation)
	p.say(lasting, "Dòng một\nDòng hai")
	if want := []string{"Câu một. ", "Câu hai. ", "Dòng một Dòng hai", "Dòng một Dòng hai"}; !slices.Equal(p.inserted, want) {
		t.Fatalf("inserted %q, want %q", p.inserted, want)
	}
	for _, text := range []string{"", " ", strings.Repeat("a", maxTextUnits+1)} {
		if got, status := p.say(lasting, text); status != http.StatusBadRequest || got.Result != "no_words" || got.Message == "" {
			t.Fatalf("status %d, %+v", status, got)
		}
	}
}
