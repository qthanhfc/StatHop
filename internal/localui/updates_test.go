package localui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"syncvoice/internal/updates"
)

func TestUpdateStatusUsesTheAuthorizedDesktopState(t *testing.T) {
	c := &controller{
		address: "127.0.0.1:43125", token: "desktop-token",
		keyboard: Keyboard{Status: func() KeyboardStatus { return KeyboardStatus{Ready: true} }},
		update: updates.Status{
			State: updates.Available, CurrentVersion: "v0.8.1", LatestVersion: "v0.8.2",
			ReleaseURL:  "https://github.com/qthanhfc/StatHop/releases/tag/v0.8.2",
			DownloadURL: "https://github.com/qthanhfc/StatHop/releases/download/v0.8.2/StatHop-v0.8.2-linux-x64.zip",
		},
	}
	handler := c.routes()
	for _, token := range []string{"", c.token, c.token} {
		req := httptest.NewRequest(http.MethodGet, "http://"+c.address+"/api/state", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if token == "" {
			if res.Code != http.StatusUnauthorized {
				t.Fatalf("unauthorized state: HTTP %d", res.Code)
			}
			continue
		}
		var got desktopState
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &got) != nil || got.Update != c.update || !got.Keyboard.Ready {
			t.Fatalf("desktop update state: HTTP %d, %s", res.Code, res.Body.String())
		}
	}
}
