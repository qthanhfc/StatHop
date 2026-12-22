package receiver

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/png"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestOutboundFilesAreSharedOnlyWithSelectedPhones(t *testing.T) {
	server := testOutboundServer(t)
	thirdToken := strings.Repeat("C", len(phoneToken))
	for _, token := range []string{phoneToken, otherToken, thirdToken} {
		assertStatus(t, pairRequest(server, qrCode(t, server), token), http.StatusOK)
	}
	capabilities := decodeJSON[struct {
		Inbox bool
	}](t, request(server, "GET", "/api/session", phoneToken, ""))
	if !capabilities.Inbox {
		t.Fatal("paired phone was not told that it can receive files")
	}
	dir := t.TempDir()
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 640, 320))); err != nil {
		t.Fatal(err)
	}
	contents := map[string][]byte{
		"Ảnh thử.png": picture.Bytes(), "Tài liệu.pdf": []byte("%PDF-1.7 sample"), "Văn bản.docx": []byte("PK sample"),
	}
	paths := make([]string, 0, len(contents))
	for name, data := range contents {
		paths = append(paths, writeOutboundTestFile(t, dir, name, data))
	}
	devices := server.Devices()
	result, err := server.QueueFiles([]uint64{devices[0].ID, devices[2].ID}, paths)
	if err != nil || result.Queued != 3 || len(result.Failures) != 0 {
		t.Fatalf("queue: %+v, %v", result, err)
	}
	for _, path := range paths {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(server.outbound.directory)
	if err != nil || len(entries) != 3 {
		t.Fatalf("cache copies: %d, %v", len(entries), err)
	}
	assertStatus(t, request(server, "GET", "/api/inbox", "", ""), http.StatusUnauthorized)
	if files := readTestInbox(t, server, otherToken).Files; len(files) != 0 {
		t.Fatalf("unselected phone got %d files", len(files))
	}
	first, third := readTestInbox(t, server, phoneToken), readTestInbox(t, server, thirdToken)
	if len(first.Files) != 3 || len(third.Files) != 3 {
		t.Fatalf("selected phones received %d and %d files", len(first.Files), len(third.Files))
	}
	for _, item := range first.Files {
		original, exists := contents[item.Name]
		if !exists || int64(len(original)) != item.Size {
			t.Fatalf("unexpected file metadata: %+v", item)
		}
		download := request(server, "GET", item.Download, "", "")
		assertStatus(t, download, http.StatusOK)
		if sha256.Sum256(original) != sha256.Sum256(download.Body.Bytes()) {
			t.Fatalf("content changed for %s", item.Name)
		}
		kind, params, err := mime.ParseMediaType(download.Header().Get("Content-Disposition"))
		if err != nil || kind != "attachment" || params["filename"] != item.Name {
			t.Fatalf("attachment filename: %s (%v)", download.Header().Get("Content-Disposition"), err)
		}
		if download.Header().Get("Referrer-Policy") != "no-referrer" || download.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("download link must not be cached or propagated as a referrer")
		}
		r := httptest.NewRequest("GET", "http://"+testAddress+item.Download, nil)
		r.Header.Set("Range", "bytes=1-3")
		ranged := httptest.NewRecorder()
		server.ServeHTTP(ranged, r)
		assertStatus(t, ranged, http.StatusPartialContent)
		if !bytes.Equal(ranged.Body.Bytes(), original[1:4]) {
			t.Fatal("incorrect download range")
		}
		if strings.HasSuffix(item.Name, ".png") {
			preview := request(server, "GET", item.Preview, "", "")
			assertStatus(t, preview, http.StatusOK)
			thumbnail, err := png.Decode(preview.Body)
			if err != nil || thumbnail.Bounds().Size() != image.Pt(320, 160) {
				t.Fatalf("invalid preview: %v", err)
			}
		} else if item.Preview != "" {
			t.Fatal("document should not be rendered inline")
		}
	}
	_, firstGrant, _ := strings.Cut(first.Files[0].Download, "/download/")
	for _, item := range third.Files {
		if item.Download == first.Files[0].Download {
			t.Fatal("phones were given the same grant")
		}
		if item.ID != first.Files[0].ID {
			assertStatus(t, request(server, "GET", "/api/inbox/"+item.ID+"/download/"+firstGrant, "", ""), http.StatusNotFound)
		}
	}
	server.Disconnect(devices[0].ID)
	assertStatus(t, request(server, "GET", first.Files[0].Download, "", ""), http.StatusNotFound)
	assertStatus(t, request(server, "GET", third.Files[0].Download, "", ""), http.StatusOK)
	server.Disconnect(devices[2].ID)
	assertStatus(t, request(server, "GET", third.Files[0].Download, "", ""), http.StatusNotFound)
	if server.outbound.count != 0 {
		t.Fatal("cache did not release files after the last recipient disconnected")
	}
}

func TestRevokingAnOutboundFileOnlyRemovesTheSelectedPhonesGrant(t *testing.T) {
	server := testOutboundServer(t)
	for _, token := range []string{phoneToken, otherToken} {
		assertStatus(t, pairRequest(server, qrCode(t, server), token), http.StatusOK)
	}
	devices := server.Devices()
	path := writeOutboundTestFile(t, t.TempDir(), "notes.txt", []byte("notes"))
	result, err := server.QueueFiles([]uint64{devices[0].ID, devices[1].ID}, []string{path})
	if err != nil || result.Queued != 1 || result.Sizes[0] != 5 {
		t.Fatalf("queue: %+v, %v", result, err)
	}
	first := readTestInbox(t, server, phoneToken).Files[0]
	second := readTestInbox(t, server, otherToken).Files[0]
	if !server.RevokeFile(result.IDs[0], devices[0].ID) || server.RevokeFile(result.IDs[0], devices[0].ID) {
		t.Fatal("expected exactly one revocation of the first grant")
	}
	if len(readTestInbox(t, server, phoneToken).Files) != 0 {
		t.Fatal("revoked file still appears in the first inbox")
	}
	assertStatus(t, request(server, "GET", first.Download, "", ""), http.StatusNotFound)
	assertStatus(t, request(server, "GET", second.Download, "", ""), http.StatusOK)
	receipts := server.DeliveryStatus(result.IDs[0])
	if receipts[0].State != "revoked" || receipts[1].State != "queued" {
		t.Fatalf("unexpected delivery states: %+v", receipts)
	}
}

func TestOutboundWakesInboxAndExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := testOutboundServer(t)
		assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
		pending := make(chan *httptest.ResponseRecorder, 1)
		go func() { pending <- request(server, "GET", "/api/inbox?after=0", phoneToken, "") }()
		synctest.Wait()
		select {
		case <-pending:
			t.Fatal("inbox poll responded before an update")
		default:
		}
		path := writeOutboundTestFile(t, t.TempDir(), "one.txt", []byte("sample"))
		result, err := server.QueueFiles([]uint64{server.Devices()[0].ID}, []string{path})
		if err != nil || result.Queued != 1 {
			t.Fatalf("queue: %+v, %v", result, err)
		}
		response := <-pending
		assertStatus(t, response, http.StatusOK)
		inbox := decodeJSON[inboxResponse](t, response)
		if inbox.Version == 0 || len(inbox.Files) != 1 {
			t.Fatalf("unexpected inbox update: %+v", inbox)
		}
		time.Sleep(outboundLifetime + time.Second)
		synctest.Wait()
		assertStatus(t, request(server, "GET", inbox.Files[0].Download, "", ""), http.StatusNotFound)
		if got := readTestInbox(t, server, phoneToken); len(got.Files) != 0 || got.Version == inbox.Version {
			t.Fatalf("inbox was not cleared: %+v", got)
		}
		entries, err := os.ReadDir(server.outbound.directory)
		if err != nil || len(entries) != 0 {
			t.Fatalf("expired cache: %v, %v", entries, err)
		}
	})
}

func TestOutboundReportsFailedFilesWithoutBlockingGoodOnes(t *testing.T) {
	server := testOutboundServer(t)
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	devices := []uint64{server.Devices()[0].ID}
	dir := t.TempDir()
	oversized := writeOutboundTestFile(t, dir, "too large.pdf", nil)
	if err := os.Truncate(oversized, MaxOutboundFileBytes+1); err != nil {
		t.Fatal(err)
	}
	file := writeOutboundTestFile(t, dir, "valid.pdf", []byte("sample"))
	result, err := server.QueueFiles(devices, []string{oversized, dir, file})
	if err != nil || result.Queued != 1 || len(result.Failures) != 2 ||
		result.Failures[0] != (OutboundFailure{Index: 0, Err: ErrOutboundSize}) ||
		result.Failures[1] != (OutboundFailure{Index: 1, Err: ErrOutboundFile}) {
		t.Fatalf("queue: %+v, %v", result, err)
	}
	if _, err := server.QueueFiles(devices, make([]string, MaxOutboundFiles+1)); err != ErrOutboundBatch {
		t.Fatalf("oversized batch: %v", err)
	}
	server.Close()
	if _, err := server.QueueFiles(devices, []string{file}); err != ErrDeviceNotFound {
		t.Fatalf("queued after closing: %v", err)
	}
	if server.outbound.count != 0 {
		t.Fatal("closing the server left pending files")
	}
}

func TestOutboundDismissalRemovesOnlyTheRequestingPhonesCopy(t *testing.T) {
	server := testOutboundServer(t)
	unselected := strings.Repeat("C", len(phoneToken))
	for _, token := range []string{phoneToken, otherToken, unselected} {
		assertStatus(t, pairRequest(server, qrCode(t, server), token), http.StatusOK)
	}
	file := writeOutboundTestFile(t, t.TempDir(), "Tệp chung.pdf", []byte("sample"))
	devices := server.Devices()
	result, err := server.QueueFiles([]uint64{devices[0].ID, devices[1].ID}, []string{file})
	if err != nil || result.Queued != 1 {
		t.Fatalf("queue: %+v, %v", result, err)
	}
	first := readTestInbox(t, server, phoneToken)
	second := readTestInbox(t, server, otherToken)
	dismiss := "/api/inbox/" + first.Files[0].ID
	assertStatus(t, request(server, "DELETE", dismiss, "", ""), http.StatusUnauthorized)
	assertStatus(t, request(server, "DELETE", dismiss, unselected, ""), http.StatusNoContent)
	assertStatus(t, request(server, "GET", first.Files[0].Download, "", ""), http.StatusOK)

	assertStatus(t, request(server, "DELETE", dismiss, phoneToken, ""), http.StatusNoContent)
	assertStatus(t, request(server, "DELETE", dismiss, phoneToken, ""), http.StatusNoContent)
	assertStatus(t, request(server, "GET", first.Files[0].Download, "", ""), http.StatusNotFound)
	assertStatus(t, request(server, "GET", second.Files[0].Download, "", ""), http.StatusOK)
	if got := readTestInbox(t, server, phoneToken); len(got.Files) != 0 || got.Version <= first.Version {
		t.Fatalf("dismissal did not update first phone: %+v", got)
	}
	if got := readTestInbox(t, server, otherToken); len(got.Files) != 1 || got.Version != second.Version {
		t.Fatalf("dismissal affected the other phone: %+v", got)
	}

	assertStatus(t, request(server, "DELETE", dismiss, otherToken, ""), http.StatusNoContent)
	assertStatus(t, request(server, "GET", second.Files[0].Download, "", ""), http.StatusNotFound)
	entries, err := os.ReadDir(server.outbound.directory)
	if err != nil || len(entries) != 0 {
		t.Fatalf("shared cache copy remained after the last recipient removed it: %v, %v", entries, err)
	}
}

func testOutboundServer(t *testing.T) *Server {
	t.Helper()
	server := newServer(testAddress, "PC", nil, nil)
	server.options.OutboundFiles = true
	server.outbound.directory = t.TempDir()
	t.Cleanup(server.Close)
	return server
}

func readTestInbox(t *testing.T, server *Server, token string) inboxResponse {
	t.Helper()
	response := request(server, "GET", "/api/inbox", token, "")
	assertStatus(t, response, http.StatusOK)
	return decodeJSON[inboxResponse](t, response)
}

func writeOutboundTestFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
