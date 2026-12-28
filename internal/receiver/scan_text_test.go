package receiver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"stathop/internal/translation"
)

func uploadScanTextForTest(server *Server, token, text string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "http://"+testAddress+"/api/scan-text/1", strings.NewReader(text))
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	req.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, req)
	return response
}

func TestScanTextPreservesParagraphsAndReplaysReceipt(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	var captured, pasted int
	want := strings.Repeat("Dòng chữ tiếng Việt.\nĐoạn tiếp theo.\n\n", 92)
	server.options.SelectedOutput = func() translation.Language {
		t.Error("scan text used the voice translation setting")
		return translation.Original
	}
	server.options.CaptureScanText = func(context.Context) PasteScanText {
		captured++
		return func(_ context.Context, text string) FileResult {
			pasted++
			if text != want {
				t.Errorf("paste changed the recognized text")
			}
			return ImagePasteRequested
		}
	}
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)

	state := request(server, "GET", "/api/session", phoneToken, "")
	assertStatus(t, state, http.StatusOK)
	info := decodeJSON[struct {
		sessionInfo
		ScanText *fileCapabilities `json:"scanText"`
	}](t, state)
	if info.ScanText == nil || !info.ScanText.Chat || info.ScanText.Next != 1 {
		t.Fatalf("missing scan text capability: %+v", info.ScanText)
	}
	assertStatus(t, uploadScanTextForTest(server, otherToken, want), http.StatusUnauthorized)
	assertStatus(t, request(server, "GET", "/api/scan-text/1", phoneToken, ""), http.StatusNotFound)

	wantReply := fileResponse{Result: ImagePasteRequested, Next: 2}
	for _, result := range []*httptest.ResponseRecorder{
		uploadScanTextForTest(server, phoneToken, want),
		request(server, "GET", "/api/scan-text/1", phoneToken, ""),
		uploadScanTextForTest(server, phoneToken, want),
	} {
		assertStatus(t, result, http.StatusOK)
		if got := decodeJSON[fileResponse](t, result); got != wantReply {
			t.Fatalf("receipt = %+v", got)
		}
	}
	assertStatus(t, uploadScanTextForTest(server, phoneToken, "đoạn khác"), http.StatusConflict)
	if captured != 1 || pasted != 1 {
		t.Fatalf("capture = %d, paste = %d", captured, pasted)
	}
	state = request(server, "GET", "/api/session", phoneToken, "")
	if decoded := decodeJSON[sessionInfo](t, state); decoded.Next != 1 {
		t.Fatalf("voice sequence changed to %d", decoded.Next)
	}
}

func TestScanTextRequiresPairedEditorAndValidText(t *testing.T) {
	server := newServer(testAddress, "PC", nil, nil)
	defer server.Close()
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)

	disabled := uploadScanTextForTest(server, phoneToken, "OCR tiếng Việt")
	if got := decodeJSON[fileResponse](t, disabled); got.Result != ImagePasteBlocked {
		t.Fatalf("paste without capability = %+v", got)
	}
	server.options.CaptureScanText = func(context.Context) PasteScanText { return nil }
	invalid := uploadScanTextForTest(server, phoneToken, "dữ liệu\x00")
	assertStatus(t, invalid, http.StatusOK)
	if got := decodeJSON[fileResponse](t, invalid); got.Result != scanTextInvalid {
		t.Fatalf("paste with control character = %+v", got)
	}
	req := httptest.NewRequest("POST", "http://"+testAddress+"/api/scan-text/2", strings.NewReader("văn bản hợp lệ"))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Authorization", "Bearer "+phoneToken)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, req)
	assertStatus(t, response, http.StatusOK)
	if got := decodeJSON[fileResponse](t, response); got.Result != ImageFocusChanged {
		t.Fatalf("paste without a focused editor = %+v", got)
	}
}
