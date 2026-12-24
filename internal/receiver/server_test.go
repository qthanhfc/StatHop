package receiver

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testAddress = "192.168.1.90:32145"

var (
	phoneToken = strings.Repeat("A", base64.RawURLEncoding.EncodedLen(sessionBytes))
	otherToken = strings.Repeat("B", base64.RawURLEncoding.EncodedLen(sessionBytes))
)

func TestScanOCRAllowsWASMOnlyInRecognitionWorker(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	for _, url := range []string{"/", "/scanner-worker.js", scannerOCRPath + "worker.min.js"} {
		result := request(server, "GET", url, "", "")
		assertStatus(t, result, http.StatusOK)
		policy := result.Header().Get("Content-Security-Policy")
		wantWASM := url == scannerOCRPath+"worker.min.js"
		if strings.Contains(policy, "'wasm-unsafe-eval'") != wantWASM || strings.Contains(policy, "'unsafe-eval'") {
			t.Errorf("%s has unexpected CSP %q", url, policy)
		}
	}
}

// Safari before 16.4 ignores a whole rule when it does not know one selector in
// it, and has no color-mix and no container units. Some phones stay on iOS 15.
func TestPhoneStylesKeepWorkingOnIOS15(t *testing.T) {
	files, err := filepath.Glob("web/*.css")
	if err != nil || len(files) == 0 {
		t.Fatalf("no phone styles: %v", err)
	}
	fallback := regexp.MustCompile(`background: ?[^;{}]+; ?background: ?color-mix\(`)
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		style := string(content)
		if strings.Contains(style, ":fullscreen") {
			t.Errorf("%s uses :fullscreen, use data-trackpad-expanded", file)
		}
		if strings.Count(style, "color-mix(") != len(fallback.FindAllString(style, -1)) {
			t.Errorf("%s uses color-mix without a plain color before it", file)
		}
		if strings.Contains(style, "100cqh") && !strings.Contains(style, "@supports not (width:1cqh)") {
			t.Errorf("%s uses container units without a fallback", file)
		}
	}
}

// Safari 12 on an iPhone 6 cannot read the other scripts. This one has to work
// there, before any of them.
func TestOldBrowsersGetAnExplanation(t *testing.T) {
	first := regexp.MustCompile(`<script src="([^"]+)"`).FindSubmatch(phonePage)
	if first == nil || string(first[1]) != "/old-browser.js" {
		t.Errorf("the first script is %q", first)
	}
	code := regexp.MustCompile(`(?m)^\s*//.*$`).ReplaceAllString(string(oldBrowserScript), "")
	if found := regexp.MustCompile("=>|`|\\?\\.|\\?\\?|\\b(let|const|class|async|await)\\b|\\.\\.\\.|catch \\{").FindString(code); found != "" {
		t.Errorf("old-browser.js uses %q, which old browsers cannot read", found)
	}
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://"+testAddress+"/old-browser.js", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "iOS 15.4") {
		t.Errorf("old-browser.js: %d", response.Code)
	}
}

func TestScanOCRAllowsEvalOnlyWhereSafariNeedsItForWASM(t *testing.T) {
	const phone = "Mozilla/5.0 (iPhone; CPU iPhone OS %s like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/%s Mobile/15E148 Safari/604.1"
	for agent, want := range map[string]bool{
		fmt.Sprintf(phone, "15_7", "15.6"): true,
		fmt.Sprintf(phone, "16_1", "16.1"): false,
		fmt.Sprintf(phone, "18_7", "26.2"): false,
		"Mozilla/5.0 (iPhone; CPU iPhone OS 15_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/120.0 Mobile/15E148 Safari/604.1": true,
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/15.4 Safari/605.1.15":                  true,
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15":                  false,
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36":                        false,
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36":                  false,
	} {
		if oldSafari(agent) != want {
			t.Errorf("%s: old Safari is %v, want %v", agent, !want, want)
		}
	}
}

func TestScanOCRFilesAreSmallAndKeptByThePhone(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	if !strings.Contains(string(scannerWorker), `scanOCRBase = "`+scannerOCRPath+`"`) {
		t.Errorf("scanner-worker.js does not use %s", scannerOCRPath)
	}
	total := 0
	for name, content := range map[string][]byte{
		"tesseract.min.js": scannerOCRClient, "worker.min.js": scannerOCRWorker,
		"tesseract-core-simd-lstm.wasm.js": scannerOCRSIMDCore, "vie.traineddata": scannerOCRVietnamese,
	} {
		for _, encoding := range []string{"", "gzip, deflate"} {
			req := httptest.NewRequest("GET", "http://"+testAddress+scannerOCRPath+name, nil)
			req.Header.Set("Accept-Encoding", encoding)
			result := httptest.NewRecorder()
			server.ServeHTTP(result, req)
			assertStatus(t, result, http.StatusOK)
			if !strings.Contains(result.Header().Get("Cache-Control"), "immutable") ||
				result.Header().Get("Content-Length") != strconv.Itoa(result.Body.Len()) {
				t.Errorf("%s: unexpected headers %v", name, result.Header())
			}
			var body io.Reader = result.Body
			if encoding != "" {
				total += result.Body.Len()
				unpacked, err := gzip.NewReader(result.Body)
				if err != nil {
					t.Fatal(err)
				}
				body = unpacked
			}
			if got, err := io.ReadAll(body); err != nil || !bytes.Equal(got, content) {
				t.Errorf("%s with encoding %q changed on the way: %v", name, encoding, err)
			}
		}
	}
	// A phone on weak Wi-Fi has to load all of it before the first page.
	if total > 4<<20 {
		t.Errorf("text recognition loads %d bytes", total)
	}
}

func TestScreenAwakeVideoServesByteRanges(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	page := request(server, "GET", "/", "", "")
	if !strings.Contains(page.Header().Get("Content-Security-Policy"), "media-src 'self'") {
		t.Fatal("phone page does not allow the local wake video")
	}
	req := httptest.NewRequest("GET", "http://"+testAddress+"/screen-awake.mp4", nil)
	req.Header.Set("Range", "bytes=0-1")
	result := httptest.NewRecorder()
	server.ServeHTTP(result, req)
	assertStatus(t, result, http.StatusPartialContent)
	if result.Header().Get("Content-Type") != "video/mp4" ||
		!strings.HasPrefix(result.Header().Get("Content-Range"), "bytes 0-1/") || result.Body.Len() != 2 {
		t.Fatalf("unexpected video range response: %v, %d bytes", result.Header(), result.Body.Len())
	}
}

func TestPairingExpiresAndCanBeClaimedByOnePhone(t *testing.T) {
	var claimed int
	server := newServer(testAddress, "Máy tính", nil, func(*Server, time.Time) { claimed++ })
	expired := qrCode(t, server)
	server.deadline = time.Now().Add(-time.Second)
	assertStatus(t, pairRequest(server, expired, phoneToken), http.StatusGone)

	code := qrCode(t, server)
	assertStatus(t, pairRequest(server, expired, phoneToken), http.StatusGone)
	response := pairRequest(server, code, phoneToken)
	assertStatus(t, response, http.StatusOK)
	if got := decodeJSON[sessionInfo](t, response); got != (sessionInfo{
		Name: "Máy tính", Device: "Điện thoại (1)", DeviceEN: "Phone (1)", Next: 1,
	}) {
		t.Fatalf("session = %+v", got)
	}
	assertStatus(t, pairRequest(server, code, phoneToken), http.StatusOK)
	assertStatus(t, pairRequest(server, code, otherToken), http.StatusGone)
	assertStatus(t, request(server, "GET", "/api/session", otherToken, ""), http.StatusUnauthorized)
	if claimed != 1 {
		t.Fatalf("paired callback ran %d times", claimed)
	}
	server.Close()
	assertStatus(t, request(server, "GET", "/api/session", phoneToken, ""), http.StatusUnauthorized)
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, `{"sequence":1,"text":"Xin chào"}`), http.StatusUnauthorized)
}

func TestPhonesStayPairedAndKeepIndependentReceipts(t *testing.T) {
	var typing atomic.Int32
	var receivedMu sync.Mutex
	var received []string
	server := newServer(testAddress, "PC", func(text string) Delivery {
		if typing.Add(1) > 1 {
			t.Error("two phones delivered text concurrently")
		}
		defer typing.Add(-1)
		time.Sleep(2 * time.Millisecond)
		receivedMu.Lock()
		received = append(received, text)
		receivedMu.Unlock()
		return Sent
	}, nil)

	first := pairRequest(server, qrCode(t, server), phoneToken, "Mozilla/5.0 (iPhone)")
	assertStatus(t, first, http.StatusOK)
	savedQR := qrCode(t, server)
	server.CancelPairing()
	assertStatus(t, pairRequest(server, savedQR, otherToken), http.StatusGone)
	assertStatus(t, request(server, "GET", "/api/session", phoneToken, ""), http.StatusOK)

	second := pairRequest(server, qrCode(t, server), otherToken, "Mozilla/5.0 (Linux; Android 10)")
	assertStatus(t, second, http.StatusOK)
	if got := decodeJSON[sessionInfo](t, first); got != (sessionInfo{Name: "PC", Device: "iPhone (1)", Next: 1}) {
		t.Fatalf("iPhone session = %+v", got)
	}
	if got := decodeJSON[sessionInfo](t, second); got != (sessionInfo{Name: "PC", Device: "Android (2)", Next: 1}) {
		t.Fatalf("Android session = %+v", got)
	}
	devices := server.Devices()
	if !slices.Equal(devices, []Device{{ID: 1, Label: "iPhone (1)"}, {ID: 2, Label: "Android (2)"}}) {
		t.Fatalf("devices = %+v", devices)
	}

	const iosText = `{"sequence":1,"text":"Câu từ iPhone"}`
	const androidText = `{"sequence":1,"text":"Câu từ Android"}`
	var group sync.WaitGroup
	var iosReceipt, androidReceipt *httptest.ResponseRecorder
	group.Go(func() { iosReceipt = request(server, "POST", "/api/send", phoneToken, iosText) })
	group.Go(func() { androidReceipt = request(server, "POST", "/api/send", otherToken, androidText) })
	group.Wait()
	for _, response := range []*httptest.ResponseRecorder{iosReceipt, androidReceipt} {
		assertStatus(t, response, http.StatusOK)
		if got := decodeJSON[sendInfo](t, response); got != (sendInfo{Sent, 2}) {
			t.Fatalf("receipt = %+v", got)
		}
	}
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, iosText), http.StatusOK)
	assertStatus(t, request(server, "POST", "/api/send", otherToken, androidText), http.StatusOK)
	slices.Sort(received)
	if !slices.Equal(received, []string{"Câu từ Android", "Câu từ iPhone"}) {
		t.Fatalf("received %q", received)
	}

	server.Disconnect(devices[0].ID)
	assertStatus(t, request(server, "GET", "/api/session", phoneToken, ""), http.StatusUnauthorized)
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, iosText), http.StatusUnauthorized)
	assertStatus(t, request(server, "POST", "/api/send", otherToken, `{"sequence":2,"text":"Android vẫn gửi được"}`), http.StatusOK)
	if got := server.Devices(); !slices.Equal(got, devices[1:]) {
		t.Fatalf("remaining devices = %+v", got)
	}
	server.Close()
	assertStatus(t, request(server, "GET", "/api/session", otherToken, ""), http.StatusUnauthorized)
}

func TestRenamingKeepsThePhoneSessionAndItsSendReceipt(t *testing.T) {
	deliveries := 0
	server := newServer(testAddress, "PC", func(string) Delivery {
		deliveries++
		return Sent
	}, nil)
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	assertStatus(t, pairRequest(server, qrCode(t, server), otherToken, "Android"), http.StatusOK)
	const body = `{"sequence":1,"text":"Xin chào"}`
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, body), http.StatusOK)

	for _, name := range []string{" ", "Hai\ndòng", "Hai\u2028dòng", strings.Repeat("🌱", MaxDeviceNameUnits/2+1)} {
		if err := server.RenameDevice(1, name); err != ErrInvalidDeviceName {
			t.Fatalf("rename to %q: %v", name, err)
		}
	}
	const customName = "Máy cá nhân 🌱"
	if err := server.RenameDevice(1, " "+customName+" "); err != nil {
		t.Fatal(err)
	}
	devices := server.Devices()
	if !slices.Equal(devices, []Device{{ID: 1, Label: customName}, {ID: 2, Label: "Android (2)"}}) {
		t.Fatalf("devices = %+v", devices)
	}
	current := request(server, "GET", "/api/session", phoneToken, "")
	if got := decodeJSON[sessionInfo](t, current); got != (sessionInfo{Name: "PC", Device: customName, Next: 2}) {
		t.Fatalf("renamed session = %+v", got)
	}
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, body), http.StatusOK)
	if deliveries != 1 {
		t.Fatalf("deliveries = %d", deliveries)
	}

	server.Disconnect(1)
	if err := server.RenameDevice(1, customName); err != ErrDeviceNotFound {
		t.Fatalf("rename disconnected phone: %v", err)
	}
}

func TestConcurrentRetriesInsertUnicodeOnce(t *testing.T) {
	var delivered []string
	server := newServer(testAddress, "PC", func(text string) Delivery {
		delivered = append(delivered, text)
		return Sent
	}, nil)
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	const body = `{"sequence":1,"text":" Tôi hẹn Hà\r\nlúc 8 giờ ở Đà Nẵng. 🌱 "}`

	var group sync.WaitGroup
	var responses [8]*httptest.ResponseRecorder
	for i := range responses {
		group.Go(func() {
			responses[i] = request(server, "POST", "/api/send", phoneToken, body)
		})
	}
	group.Wait()
	for _, response := range responses {
		assertStatus(t, response, http.StatusOK)
		if got := decodeJSON[sendInfo](t, response); got != (sendInfo{Sent, 2}) {
			t.Fatalf("receipt = %+v", got)
		}
	}
	const sentence = " Tôi hẹn Hà lúc 8 giờ ở Đà Nẵng. 🌱 "
	if len(delivered) != 1 || delivered[0] != sentence {
		t.Fatalf("delivered %q, want one %q", delivered, sentence)
	}

	assertStatus(t, request(server, "POST", "/api/send", phoneToken, `{"sequence":1,"text":"Khác"}`), http.StatusConflict)
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, `{"sequence":3,"text":"Đến sớm"}`), http.StatusConflict)
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, `{"sequence":2,"text":"Tiếp theo"}`), http.StatusOK)
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, body), http.StatusConflict)
	if len(delivered) != 2 || delivered[1] != "Tiếp theo" {
		t.Fatalf("delivered %q after second request", delivered)
	}
}

func TestFormattedTextPreservesWhitespaceAndDoesNotReplay(t *testing.T) {
	var inserted []string
	server := newServer(testAddress, "PC", func(string) Delivery { t.Fatal("formatted text must not be typed as keys"); return Blocked }, nil)
	defer server.Close()
	server.options.PasteFormatted = func(text string) Delivery { inserted = append(inserted, text); return Sent }
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	info := request(server, "GET", "/api/session", phoneToken, "")
	if !strings.Contains(info.Body.String(), `"formattedText":true`) {
		t.Fatalf("capability missing: %s", info.Body)
	}
	const body = `{"sequence":1,"text":"  Xin 🌱\r\n\tHai\n\nCuối  ","preserveWhitespace":true}`
	for range 2 {
		reply := request(server, "POST", "/api/send", phoneToken, body)
		assertStatus(t, reply, http.StatusOK)
		if got := decodeJSON[sendInfo](t, reply); got != (sendInfo{Sent, 2}) {
			t.Fatalf("receipt %+v", got)
		}
	}
	if want := []string{"  Xin 🌱\n\tHai\n\nCuối  "}; !slices.Equal(inserted, want) {
		t.Fatalf("inserted %q, want %q", inserted, want)
	}
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, `{"sequence":1,"text":"  Xin 🌱\r\n\tHai\n\nCuối  "}`), http.StatusConflict)
	for _, value := range []string{"\n\t", "hello\x00", "hello\x1b", "hello\u2028world", strings.Repeat("🌱", 1001)} {
		body, _ := json.Marshal(map[string]any{"sequence": 2, "text": value, "preserveWhitespace": true})
		assertStatus(t, request(server, "POST", "/api/send", phoneToken, string(body)), http.StatusBadRequest)
	}
}

func TestDeliveryFailuresAreRemembered(t *testing.T) {
	for _, delivery := range []Delivery{NoFocus, Blocked, Uncertain} {
		t.Run(string(delivery), func(t *testing.T) {
			calls := 0
			server := newServer(testAddress, "PC", func(string) Delivery {
				calls++
				return delivery
			}, nil)
			assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
			for range 2 {
				response := request(server, "POST", "/api/send", phoneToken, `{"sequence":1,"text":"Thử"}`)
				assertStatus(t, response, http.StatusOK)
				if got := decodeJSON[sendInfo](t, response); got != (sendInfo{delivery, 2}) {
					t.Fatalf("receipt = %+v", got)
				}
			}
			if calls != 1 {
				t.Fatalf("delivery attempted %d times", calls)
			}
		})
	}
}

func TestSendRequiresSessionAndPlainTextFromSameOrigin(t *testing.T) {
	server := newServer(testAddress, "PC", func(string) Delivery {
		t.Error("rejected request attempted delivery")
		return Uncertain
	}, nil)
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	const body = `{"sequence":1,"text":"Xin chào"}`
	assertStatus(t, request(server, "POST", "/api/send", "", body), http.StatusUnauthorized)

	for _, text := range []string{"\r\n\t", "hello\u0000", "hello\u001b", strings.Repeat("🌱", 1001)} {
		payload, err := json.Marshal(map[string]any{"sequence": 1, "text": text})
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, request(server, "POST", "/api/send", phoneToken, string(payload)), http.StatusBadRequest)
	}

	crossOrigin := httptest.NewRequest("POST", "http://"+testAddress+"/api/send", strings.NewReader(body))
	crossOrigin.Header.Set("Origin", "https://another.example")
	crossOrigin.Header.Set("Content-Type", "application/json")
	crossOrigin.Header.Set("Authorization", "Bearer "+phoneToken)
	r := httptest.NewRecorder()
	server.ServeHTTP(r, crossOrigin)
	assertStatus(t, r, http.StatusForbidden)

	misdirected := httptest.NewRequest("GET", "http://another.example/", nil)
	r = httptest.NewRecorder()
	server.ServeHTTP(r, misdirected)
	assertStatus(t, r, http.StatusMisdirectedRequest)
}

func qrCode(t *testing.T, server *Server) string {
	t.Helper()
	address, expires := server.NewPairingFor(FullAccess, SessionLifetime)
	link, err := url.Parse(address)
	if err != nil || link.Host != testAddress || len(link.Fragment) != 22 || !expires.After(time.Now()) {
		t.Fatal("invalid pairing URL or expiry")
	}
	return link.Fragment
}

func pairRequest(server *Server, code, token string, userAgent ...string) *httptest.ResponseRecorder {
	return request(server, "POST", "/api/pair", "", `{"code":"`+code+`","token":"`+token+`"}`, userAgent...)
}

func request(server *Server, method, path, token, body string, userAgent ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+testAddress+path, strings.NewReader(body))
	if len(userAgent) > 0 {
		r.Header.Set("User-Agent", userAgent[0])
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		r.Header.Set("Origin", "http://"+testAddress)
		r.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	server.ServeHTTP(response, r)
	return response
}

func assertStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("HTTP %d, want %d (%s)", response.Code, want, response.Body)
	}
}

func decodeJSON[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}
