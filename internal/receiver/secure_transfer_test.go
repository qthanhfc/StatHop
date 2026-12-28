package receiver

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"image"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"stathop/internal/imagestore"
)

func TestLANPairingOutOfBox(t *testing.T) {
	settings := imageTestSettings(t)
	inserted := make(chan string, 1)
	actions := make(chan string, 3)
	appID := strings.Repeat("a", 32)
	s, err := Listen(netip.MustParseAddr("127.0.0.1"), "PC", func(text string) Delivery {
		inserted <- text
		return Sent
	}, nil, SendOptions{
		OutboundFiles: true,
		Images:        ImageOptions{Folder: settings.Folder},
		Trackpad: TrackpadOptions{
			Apply:   func([]TrackpadEvent) Delivery { actions <- "mouse"; return Sent },
			Release: func() {},
		},
		Media: MediaOptions{
			Playback: func(action MediaAction) bool { actions <- string(action); return true },
			Apps:     func() []MediaApp { return []MediaApp{{ID: appID, Name: "Calculator"}} },
			Launch: func(id string) MediaLaunchResult {
				if id != appID {
					return MediaAppUnavailable
				}
				actions <- "launch"
				return MediaLaunchRequested
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pairedURL, _ := s.NewPairing()
	u, err := url.Parse(pairedURL)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || len(s.TrustCertificate()) != 0 {
		t.Fatal("default QR should open the local HTTP page without a certificate", err)
	}
	base := u.Scheme + "://" + u.Host
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	call := func(method, path, token, origin, body string, want int) []byte {
		t.Helper()
		req, err := http.NewRequest(method, base+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s returned HTTP %d (%s, %v), want %d", path, res.StatusCode, data, err, want)
		}
		return data
	}
	call("GET", "/", "", "", "", 200)
	call("GET", "/api/session", "", "", "", 401)
	mouseStart := fmt.Sprintf(`{"id":%q}`, trackpadTestID)
	call("POST", "/api/trackpad/start", "", base, mouseStart, 401)
	call("GET", "/api/media", "", "", "", 401)

	body := fmt.Sprintf(`{"code":%q,"token":%q}`, u.Fragment, phoneToken)
	call("POST", "/api/pair", "", "https://"+u.Host, body, 403)
	var paired struct {
		Input    bool
		Images   *fileCapabilities
		Inbox    bool
		Trackpad bool
		Media    bool
	}
	err = json.Unmarshal(call("POST", "/api/pair", "", base, body, 200), &paired)
	if err != nil || !paired.Input || paired.Images == nil || paired.Images.Folder == "" || !paired.Inbox {
		t.Fatal("text and two-way files should be available immediately", err)
	}
	if !paired.Trackpad || !paired.Media {
		t.Fatal("mouse and media should be available immediately")
	}
	call("POST", "/api/trackpad/start", phoneToken, base, mouseStart, 200)
	mouseClick := fmt.Sprintf(`{"id":%q,"sequence":1,"events":[{"kind":"click","button":"left"}]}`, trackpadTestID)
	call("POST", "/api/trackpad/events", phoneToken, base, mouseClick, 200)
	call("POST", "/api/trackpad/stop", phoneToken, base, mouseStart, 200)
	apps := call("GET", "/api/media", phoneToken, "", "", 200)
	if !bytes.Contains(apps, []byte(`"playback":true`)) || !bytes.Contains(apps, []byte(appID)) {
		t.Fatalf("media and selected apps should be available immediately: %s", apps)
	}
	call("POST", "/api/media/actions", phoneToken, base, `{"sequence":1,"action":"play_pause"}`, 200)
	launch := fmt.Sprintf(`{"sequence":2,"action":"launch_app","appId":%q}`, appID)
	call("POST", "/api/media/actions", phoneToken, base, launch, 200)
	for _, want := range []string{"mouse", "play_pause", "launch"} {
		select {
		case action := <-actions:
			if action != want {
				t.Fatalf("got %s, want %s", action, want)
			}
		default:
			t.Fatalf("paired phone could not use %s", want)
		}
	}
	call("POST", "/api/send", phoneToken, base, `{"sequence":1,"text":"Chào từ iPhone"}`, 200)
	select {
	case got := <-inserted:
		if got != "Chào từ iPhone" {
			t.Fatal("unexpected input", got)
		}
	default:
		t.Fatal("paired phone did not deliver its input")
	}
	var share map[string]string
	err = json.Unmarshal(call("POST", "/api/share/link", phoneToken, base, "{}", 200), &share)
	if err != nil || share["url"] != base+"/api/share" {
		t.Fatal("share URL does not use the same origin", err)
	}

	s.Disconnect(s.Devices()[0].ID)
	call("POST", "/api/trackpad/start", phoneToken, base, mouseStart, 401)
	call("POST", "/api/media/actions", phoneToken, base, launch, 401)
}

func TestDisabledSiteConfigurationKeepsCertificateSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	site := SiteTLS{Host: "old.example.test", ChainPath: filepath.Join(dir, "old.pem"), KeyPath: filepath.Join(dir, "old.key"), Disabled: true}
	if err := site.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := ReadSiteTLS()
	if err != nil || got.Enabled() || got != site {
		t.Fatal("local mode should keep the inactive settings without loading the certificate", err)
	}
}

func TestOfflineTrustedTLSAndScopedDelivery(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "LOCALAPPDATA", "XDG_CACHE_HOME"} {
		t.Setenv(key, dir)
	}
	count := 0
	s, err := Listen(netip.MustParseAddr("127.0.0.1"), "Offline PC", func(string) Delivery { count++; return Sent }, nil, SendOptions{OutboundFiles: true, PrivateTLS: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	qr, _ := s.NewPairingFor(ReceiveFiles, SessionLifetime)
	u, err := url.Parse(qr)
	if err != nil || u.Scheme != "https" {
		t.Fatalf("invalid HTTPS QR %v", err)
	}
	base := u.Scheme + "://" + u.Host
	cert, err := x509.ParseCertificate(s.TrustCertificate())
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	defer transport.CloseIdleConnections()
	// No proxy or public DNS. The only named destination in this test is the
	// local receiver, exactly as for an offline QR pairing on a private subnet.
	call := func(method, path, token, body string, want int) []byte {
		t.Helper()
		req, err := http.NewRequest(method, base+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", base)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s: got %d, want %d (%s, %v)", path, res.StatusCode, want, data, err)
		}
		if res.TLS == nil || len(res.TLS.VerifiedChains) == 0 {
			t.Fatal("unverified TLS")
		}
		return data
	}
	untrusted := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: x509.NewCertPool()}}
	defer untrusted.CloseIdleConnections()
	unknown := &http.Client{Transport: untrusted, Timeout: 3 * time.Second}
	if res, err := unknown.Get(base); err == nil {
		res.Body.Close()
		t.Fatal("unknown root accepted")
	}
	plain, err := client.Get("http://" + u.Host + "/api/session")
	if err == nil {
		plain.Body.Close()
		if plain.StatusCode != 400 {
			t.Fatalf("unexpected cleartext response %d", plain.StatusCode)
		}
	}
	call("POST", "/api/pair", "", fmt.Sprintf(`{"code":%q,"token":%q}`, u.Fragment, phoneToken), 200)
	call("POST", "/api/send", phoneToken, `{"sequence":1,"text":"sample"}`, 403)
	if count != 0 {
		t.Fatal("disallowed text reached PC")
	}
	call("POST", "/api/share/link", phoneToken, "{}", 403)
	id := s.Devices()[0].ID
	file := writeOutboundTestFile(t, dir, "sample.pdf", []byte("offline sample"))
	queued, err := s.QueueFiles([]uint64{id}, []string{file})
	if err != nil || queued.Queued != 1 {
		t.Fatal(queued, err)
	}
	readState := func(want string) {
		t.Helper()
		got := s.DeliveryStatus(queued.IDs[0])
		if len(got) != 1 || got[0].State != want {
			t.Fatal("expected", want, got)
		}
	}
	var inbox inboxResponse
	if err = json.Unmarshal(call("GET", "/api/inbox", phoneToken, "", 200), &inbox); err != nil {
		t.Fatal(err)
	}
	item := inbox.Files[0]
	readState("queued")
	ack := "/api/inbox/" + item.ID + "/receipt"
	call("POST", ack, phoneToken, `{"state":"visible"}`, 204)
	readState("visible")
	data := call("GET", item.Download, "", "", 200)
	if string(data) != "offline sample" {
		t.Fatal("file mismatch")
	}
	call("POST", ack, phoneToken, fmt.Sprintf(`{"state":"received","size":%d}`, len(data)), 204)
	call("POST", ack, phoneToken, `{"state":"visible"}`, 204)
	readState("received")
	if err = s.SetDeviceAccess(id, UseInput); err != nil {
		t.Fatal(err)
	}
	call("GET", item.Download, "", "", 404)
	call("POST", "/api/send", phoneToken, `{"sequence":1,"text":"sample"}`, 200)
	if count != 1 || len(s.OnlineRecipients()) != 0 {
		t.Fatal("rights change failed")
	}
	cert2, root, err := loadLANIdentity(netip.MustParseAddr("127.0.0.1"))
	if err != nil || cert2.Leaf == nil || !bytes.Equal(root, s.TrustCertificate()) {
		t.Fatal("identity changed on reopen", err)
	}
}

func TestSafariHostnameWithOfflineResolution(t *testing.T) {
	const host = "stathop.example.test"
	now := time.Now()
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root := &x509.Certificate{Subject: pkix.Name{CommonName: "isolated test root"}, SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, &rootKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{Subject: pkix.Name{CommonName: host}, DNSNames: []string{host}, SerialNumber: big.NewInt(2), NotBefore: root.NotBefore, NotAfter: root.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, root, &leafKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	site := SiteTLS{Host: host, ChainPath: filepath.Join(dir, "chain.pem"), KeyPath: filepath.Join(dir, "key.pem")}
	rootPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rootDER})
	if err = os.WriteFile(site.ChainPath, append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}), rootPEM...), 0600); err != nil {
		t.Fatal(err)
	}
	k, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(site.KeyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: k}), 0600); err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(rootPEM)
	if _, err = site.keyPair(x509.NewCertPool()); err == nil {
		t.Fatal("untrusted chain was accepted")
	}
	wrong := site
	wrong.Host = "wrong.example.test"
	if _, err = wrong.keyPair(roots); err == nil {
		t.Fatal("accepted a different hostname")
	}
	cert, err := site.keyPair(roots)
	if err != nil {
		t.Fatal(err)
	}
	s, err := listenReceiver(netip.MustParseAddr("127.0.0.1"), host, &cert, nil, "PC", nil, nil, SendOptions{OutboundFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	qr, _ := s.NewPairing()
	u, err := url.Parse(qr)
	if err != nil || u.Hostname() != host {
		t.Fatal(qr, err)
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != u.Host {
			return nil, fmt.Errorf("external destination blocked")
		}
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", u.Port()))
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	res, err := client.Post("https://"+u.Host+"/api/pair", "application/json", strings.NewReader(fmt.Sprintf(`{"code":%q,"token":%q}`, u.Fragment, phoneToken)))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.TLS == nil || len(res.TLS.VerifiedChains) != 1 {
		t.Fatal("offline TLS pairing failed")
	}
}

func TestInterruptedDocumentResumesWithoutSecondPublication(t *testing.T) {
	s := newServer(testAddress, "PC", nil, nil)
	defer s.Close()
	settings := imageTestSettings(t)
	received := 0
	s.options.Documents = DocumentOptions{Folder: settings.Folder, Received: func(string) { received++ }}
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), 200)
	data := []byte("%PDF-1.4\nResume this document\n%%EOF")
	digest := sha256.Sum256(data)
	begin := "/api/documents/1/parts?target=folder&folderRevision=1"
	body := fmt.Sprintf(`{"name":"offline.pdf","size":%d,"digest":"%x"}`, len(data), digest)
	type part struct {
		ID     string
		Offset int
	}
	initial := decodeJSON[part](t, request(s, "POST", begin, phoneToken, body))
	appendAt := func(offset int, b []byte, want int) {
		r := httptest.NewRequest("PATCH", fmt.Sprintf("https://%s/api/documents/1/parts/%s?offset=%d", testAddress, initial.ID, offset), bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+phoneToken)
		res := httptest.NewRecorder()
		s.ServeHTTP(res, r)
		assertStatus(t, res, 200)
		if pos := decodeJSON[part](t, res).Offset; pos != want {
			t.Fatal("wrong offset", pos, want)
		}
	}
	appendAt(0, data[:8], 8)
	resume := decodeJSON[part](t, request(s, "POST", begin, phoneToken, body))
	if resume.ID != initial.ID || resume.Offset != 8 {
		t.Fatal(resume)
	}
	appendAt(0, data[:8], 8)
	appendAt(8, data[8:], len(data))
	done := request(s, "POST", "/api/documents/1/parts/"+initial.ID+"/finish", phoneToken, "")
	assertStatus(t, done, 200)
	if decodeJSON[fileResponse](t, done).Result != ImageSaved {
		t.Fatal(done.Body.String())
	}
	again := request(s, "POST", begin, phoneToken, body)
	if decodeJSON[fileResponse](t, again).Result != ImageSaved || received != 1 {
		t.Fatal("replayed publication")
	}
	entries, err := os.ReadDir(settings.Folder().Path)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}

// Pause the first write so the test can revoke one phone halfway through a
// download while a different phone still holds a grant for the same file.
type pausedDownload struct {
	http.ResponseWriter
	body   bytes.Buffer
	first  chan struct{}
	resume chan struct{}
}

func (w *pausedDownload) Write(data []byte) (int, error) {
	if w.body.Len() == 0 {
		close(w.first)
		<-w.resume
	}
	return w.body.Write(data)
}

func TestRevocationDuringDownloadIsPerPhone(t *testing.T) {
	s := testOutboundServer(t)
	for _, token := range []string{phoneToken, otherToken} {
		assertStatus(t, pairRequest(s, qrCode(t, s), token), 200)
	}
	phones := s.Devices()
	data := bytes.Repeat([]byte("sample"), 128<<10)
	path := writeOutboundTestFile(t, t.TempDir(), "shared.txt", data)
	batch, err := s.QueueFiles([]uint64{phones[0].ID, phones[1].ID}, []string{path})
	if err != nil || batch.Queued != 1 {
		t.Fatal(batch, err)
	}
	first := readTestInbox(t, s, phoneToken).Files[0]
	second := readTestInbox(t, s, otherToken).Files[0]
	read := &pausedDownload{ResponseWriter: httptest.NewRecorder(), first: make(chan struct{}), resume: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.ServeHTTP(read, httptest.NewRequest("GET", "http://"+testAddress+first.Download, nil))
	}()
	<-read.first
	s.Disconnect(phones[0].ID)
	close(read.resume)
	<-done
	if n := read.body.Len(); n == 0 || n >= len(data) {
		t.Fatalf("revoked stream delivered %d of %d bytes", n, len(data))
	}
	got := request(s, "GET", second.Download, "", "")
	assertStatus(t, got, 200)
	if !bytes.Equal(got.Body.Bytes(), data) {
		t.Fatal("the second phone lost bytes")
	}
	assertStatus(t, request(s, "POST", "/api/inbox/"+second.ID+"/receipt", otherToken, fmt.Sprintf(`{"state":"received","size":%d}`, len(data))), 204)
	status := s.DeliveryStatus(batch.IDs[0])
	if len(status) != 2 || status[0].State != "revoked" || status[1].State != "received" {
		t.Fatal(status)
	}
}

func TestPhonePresenceAndSessionExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := testOutboundServer(t)
		qr, _ := s.NewPairingFor(ReceiveFiles|UseInput, time.Minute)
		u, err := url.Parse(qr)
		if err != nil {
			t.Fatal(err)
		}
		assertStatus(t, pairRequest(s, u.Fragment, phoneToken), 200)
		if len(s.OnlineRecipients()) != 1 {
			t.Fatal("paired phone absent")
		}
		time.Sleep(presenceLifetime + time.Second)
		if len(s.OnlineRecipients()) != 0 {
			t.Fatal("stale phone still listed as online")
		}
		assertStatus(t, request(s, "GET", "/api/session", phoneToken, ""), 200)
		if len(s.OnlineRecipients()) != 1 {
			t.Fatal("presence did not recover")
		}
		time.Sleep(time.Minute)
		assertStatus(t, request(s, "GET", "/api/session", phoneToken, ""), 401)
		if len(s.Devices()) != 0 {
			t.Fatal("expired phone still registered")
		}
	})
}

func TestChatImageRetentionAndSessionLimit(t *testing.T) {
	settings := imageTestSettings(t)
	s := newServer(testAddress, "PC", nil, nil)
	defer s.Close()
	policy := imagestore.DefaultPolicy()
	s.options.ReceivePolicy = func() imagestore.Policy { return policy }
	s.options.Images.Folder = settings.Folder
	var retained []string
	s.options.Images.Received = func(path string) { retained = append(retained, path) }
	pastes := 0
	s.options.Images.CapturePaste = func(context.Context, bool) (PrepareImagePaste, ImageResult) {
		return func(image.Image) (func(context.Context) ImageResult, ImageResult) {
			return func(context.Context) ImageResult { pastes++; return ImagePasteRequested }, ""
		}, ""
	}
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), 200)
	data := testPNG(t, 48)
	requireImageResult(t, upload(t, s, "/api/images/1?target=chat", phoneToken, "test.png", data), 200, ImagePasteRequested)
	if len(retained) != 0 {
		t.Fatal("unexpected saved image")
	}
	policy.KeepChatImages = true
	requireImageResult(t, upload(t, s, "/api/images/2?target=chat", phoneToken, "test.png", data), 200, ImagePasteRequested)
	if pastes != 2 || len(retained) != 1 {
		t.Fatal(pastes, retained)
	}
	content, err := os.ReadFile(retained[0])
	if err != nil || !bytes.Equal(content, data) {
		t.Fatal("saved image does not match", err)
	}
	policy.SessionMiB = 1
	s.sessions[phoneToken].receivedBytes = 1 << 20
	requireImageResult(t, upload(t, s, "/api/images/3?target=folder&folderRevision=1", phoneToken, "next.png", data), 200, "session_quota")
	if len(retained) != 1 {
		t.Fatal("published an over-quota file")
	}
}
