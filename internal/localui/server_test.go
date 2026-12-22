package localui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"syncvoice/internal/receiver"
	"syncvoice/internal/translation"
)

func TestDesktopControlsRequireTheLocalOriginAndToken(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	controller := &controller{address: "127.0.0.1:43125", token: "desktop-token", stop: stop}
	handler := controller.routes()
	cases := []struct {
		name   string
		url    string
		origin string
		token  string
		want   int
	}{
		{"missing token", "http://127.0.0.1:43125", "", "", http.StatusUnauthorized},
		{"foreign origin", "http://127.0.0.1:43125", "http://outside.example", controller.token, http.StatusForbidden},
		{"foreign host", "http://outside.example", "", controller.token, http.StatusMisdirectedRequest},
		{"authorized", "http://127.0.0.1:43125", "http://127.0.0.1:43125", controller.token, http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.url+"/api/quit", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			req.Header.Set("Origin", tc.origin)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != tc.want {
				t.Fatalf("HTTP %d, want %d", res.Code, tc.want)
			}
			if closed := ctx.Err() != nil; closed != (tc.want == http.StatusNoContent) {
				t.Fatalf("controller shutdown = %v", closed)
			}
		})
	}
}

func TestOutputLanguageDefaultsToOriginalAndRequiresDesktopAuthorization(t *testing.T) {
	c := &controller{
		address: "127.0.0.1:43125", token: "desktop-token",
		keyboard: Keyboard{Status: func() KeyboardStatus { return KeyboardStatus{} }},
	}
	handler := c.routes()
	send := func(method, path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+c.address+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	output := func() translation.Language {
		res := send(http.MethodGet, "/api/state", c.token, "")
		var state desktopState
		if res.Code != http.StatusOK {
			t.Fatalf("state: HTTP %d", res.Code)
		}
		if err := json.NewDecoder(res.Body).Decode(&state); err != nil {
			t.Fatal(err)
		}
		if state.TranslationAddress != translation.LocalAddress {
			t.Fatalf("LibreTranslate address = %q, want %q", state.TranslationAddress, translation.LocalAddress)
		}
		return state.OutputLanguage
	}
	if got := output(); got != translation.Original {
		t.Fatalf("default output = %q", got)
	}
	for _, tc := range []struct {
		token  string
		body   string
		status int
		want   translation.Language
	}{
		{"", `{"language":"original"}`, http.StatusUnauthorized, translation.Original},
		{c.token, `{"language":"ja"}`, http.StatusBadRequest, translation.Original},
		{c.token, `{"language":"original"}`, http.StatusNoContent, translation.Original},
	} {
		res := send(http.MethodPost, "/api/output-language", tc.token, tc.body)
		if res.Code != tc.status || output() != tc.want {
			t.Fatalf("setting %s: HTTP %d and output %q", tc.body, res.Code, output())
		}
	}
}

func TestPhoneActionsRequireTheDesktopTokenAndCurrentReceiver(t *testing.T) {
	phone, err := receiver.Listen(netip.MustParseAddr("127.0.0.1"), "PC", nil, nil, receiver.SendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	pairing, _ := phone.NewPairingFor(localPhoneAccess, receiver.SessionLifetime)
	base, code, _ := strings.Cut(pairing, "#")
	body := fmt.Sprintf(`{"code":%q,"token":%q}`, code, strings.Repeat("A", 32))
	client := &http.Client{Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	res, err := client.Post(base+"api/pair", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("pair: HTTP %d", res.StatusCode)
	}

	c := &controller{address: "127.0.0.1:43125", token: "desktop-token", phone: phone, generation: 2,
		keyboard: Keyboard{Status: func() KeyboardStatus { return KeyboardStatus{} }}}
	handler := c.routes()
	req := httptest.NewRequest(http.MethodGet, "http://"+c.address+"/api/state", nil)
	req.Header.Set("Authorization", "Bearer "+c.token)
	state := httptest.NewRecorder()
	handler.ServeHTTP(state, req)
	var view desktopState
	if err := json.NewDecoder(state.Body).Decode(&view); err != nil || view.Access[1] != receiver.UseInput|receiver.SendFiles || !view.Online[1] {
		t.Fatalf("initial device access=%v online=%v err=%v", view.Access, view.Online, err)
	}
	for _, tc := range []struct {
		token      string
		generation uint64
		name       string
		status     int
	}{
		{"", 2, "Máy khác", http.StatusUnauthorized},
		{c.token, 1, "Máy cũ", http.StatusNotFound},
		{c.token, 2, "", http.StatusBadRequest},
		{c.token, 2, "Máy công việc", http.StatusNoContent},
	} {
		body := fmt.Sprintf(`{"id":1,"generation":%d,"name":%q}`, tc.generation, tc.name)
		req := httptest.NewRequest(http.MethodPost, "http://"+c.address+"/api/rename", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tc.token)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != tc.status {
			t.Fatalf("rename: HTTP %d, want %d", res.Code, tc.status)
		}
		label := "Điện thoại (1)"
		if tc.status == http.StatusNoContent {
			label = tc.name
		}
		if got := phone.Devices()[0].Label; got != label {
			t.Fatalf("device name = %q, want %q", got, label)
		}
	}

	for _, tc := range []struct {
		endpoint string
		body     string
		want     int
	}{
		{"disconnect", `{"id":1,"generation":1}`, http.StatusConflict},
		{"access", `{"id":1,"generation":2,"access":127}`, http.StatusBadRequest},
		{"access", `{"id":1,"generation":2,"access":0}`, http.StatusNoContent},
		{"disconnect", `{"id":1,"generation":2}`, http.StatusNoContent},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://"+c.address+"/api/"+tc.endpoint, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Fatalf("%s: HTTP %d, want %d", tc.endpoint, res.Code, tc.want)
		}
		if tc.endpoint == "access" && res.Code == http.StatusNoContent {
			if conn, ok := phone.DeviceConnection(1); !ok || conn.Access != 0 {
				t.Fatal("access change was not applied")
			}
		}
	}
	if phone.HasDevices() {
		t.Fatal("current device still paired")
	}
}

func TestStudioUsesLocalFontsWithStrictPolicy(t *testing.T) {
	c := &controller{address: "127.0.0.1:43125"}
	handler := c.routes()
	for _, path := range []string{"/", "/studio.css"} {
		req := httptest.NewRequest(http.MethodGet, "http://"+c.address+path, nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		policy := res.Header().Get("Content-Security-Policy")
		if res.Code != 200 || !strings.Contains(policy, "font-src data:") || strings.Contains(policy, "unsafe-inline") {
			t.Fatalf("unexpected policy at %s", path)
		}
		if path == "/studio.css" && !strings.Contains(res.Body.String(), "data:font/woff2;base64,") {
			t.Fatal("missing local fonts")
		}
	}
}
