package receiver

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"syncvoice/internal/imagestore"
)

func TestTextDestinationsPreserveTextAndRequireTheirOwnPermissions(t *testing.T) {
	var copied []string
	var received []string
	s := newServer(testAddress, "PC", func(string) Delivery {
		t.Fatal("clipboard and inbox must never type into the active window")
		return Blocked
	}, nil)
	t.Cleanup(s.Close)
	folder := t.TempDir()
	s.options.Documents.Folder = func() imagestore.Folder { return imagestore.Folder{Path: folder} }
	s.options.ReceivedFile = func(path string, phone Device, size int64) {
		if phone.ID == 0 || size != int64(len("Một\n\tHai 🌱")) {
			t.Fatalf("received metadata: phone=%+v, size=%d", phone, size)
		}
		received = append(received, path)
	}
	s.options.CopyText = func(text string) FileResult {
		copied = append(copied, text)
		return ImageClipboardReady
	}
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	changeRights := func(rights Access) {
		t.Helper()
		if err := s.SetDeviceAccess(s.Devices()[0].ID, rights); err != nil {
			t.Fatal(err)
		}
	}
	clipboard1 := `{"sequence":1,"destination":"clipboard","text":"Một\r\n\tHai 🌱"}`
	inbox1 := `{"sequence":1,"destination":"inbox","text":"Một\n\tHai 🌱"}`
	clipboard2 := `{"sequence":2,"destination":"clipboard","text":"Một\n\tHai 🌱"}`
	post := func(body string, status int, expected sendInfo) {
		t.Helper()
		reply := request(s, http.MethodPost, "/api/send", phoneToken, body)
		assertStatus(t, reply, status)
		if status == http.StatusOK {
			if got := decodeJSON[sendInfo](t, reply); got != expected {
				t.Fatalf("receipt = %+v, want %+v", got, expected)
			}
		}
	}
	changeRights(SendFiles)
	next := decodeJSON[map[string]any](t, request(s, http.MethodGet, "/api/session", phoneToken, ""))
	if next["textInbox"] != true || next["textClipboard"] != nil {
		t.Fatalf("unexpected advertised destinations: %+v", next)
	}
	post(clipboard1, http.StatusForbidden, sendInfo{})
	post(inbox1, http.StatusOK, sendInfo{textSaved, 2})
	post(inbox1, http.StatusOK, sendInfo{textSaved, 2})
	if len(received) != 1 || filepath.Ext(received[0]) != ".txt" {
		t.Fatalf("received files = %v", received)
	}
	if data, err := os.ReadFile(received[0]); err != nil || string(data) != "Một\n\tHai 🌱" {
		t.Fatalf("received text = %q, error = %v", data, err)
	}
	changeRights(UseInput)
	post(inbox1, http.StatusForbidden, sendInfo{})
	post(clipboard1, http.StatusConflict, sendInfo{})
	post(clipboard2, http.StatusOK, sendInfo{textCopied, 3})
	post(clipboard2, http.StatusOK, sendInfo{textCopied, 3})
	if len(copied) != 1 || copied[0] != "Một\n\tHai 🌱" {
		t.Fatalf("copied = %q", copied)
	}
}
