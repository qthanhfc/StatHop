package receiver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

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
