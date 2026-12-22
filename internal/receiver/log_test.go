package receiver

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"syncvoice/internal/applog"
)

func TestLogRecordsResultsWithoutContent(t *testing.T) {
	dir := t.TempDir()
	log, closer, err := applog.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := fullServer(t)
	s.options.Log = log
	s.deliver = func(string) Delivery { return Blocked }
	key, token := newPhoneKey(t), testToken('p')
	pairWithKey(t, s, FullAccess, token, key)
	if err := s.RenameDevice(s.Devices()[0].ID, "Máy của Lan"); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, request(s, "POST", "/api/send", token, `{"sequence":1,"text":"mật khẩu là 123"}`), http.StatusOK)
	address, _ := s.NewPairing()
	_, code, _ := strings.Cut(address, "#")
	s.CancelPairing()
	assertStatus(t, pairRequest(s, code, testToken('q')), http.StatusGone)
	if err := s.RevokeAll(); err != nil {
		t.Fatal(err)
	}
	closer.Close()
	data, err := os.ReadFile(filepath.Join(dir, applog.FileName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"session started", "access=full", "remembered=true", `"text not confirmed" result=blocked`, "pairing refused", "session ended", "reason=disconnected"} {
		if !strings.Contains(text, want) {
			t.Errorf("the log lacks %q:\n%s", want, text)
		}
	}
	for _, private := range []string{"mật khẩu", "123\"", "Lan", key, token, code} {
		if strings.Contains(text, private) {
			t.Errorf("the log contains %q:\n%s", private, text)
		}
	}
}
