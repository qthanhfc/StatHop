package receiver

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func confirmServer(t *testing.T) (*Server, *[]PairingCode, func(code, token, digits string) (int, string)) {
	t.Helper()
	s, _, _ := fullServer(t)
	var shown []PairingCode
	s.options.ConfirmPairing = func() bool { return true }
	s.options.PairingCode = func(_ *Server, code PairingCode) { shown = append(shown, code) }
	return s, &shown, func(code, token, digits string) (int, string) {
		response := request(s, "POST", "/api/pair", "", fmt.Sprintf(`{"code":%q,"token":%q,"confirm":%q}`, code, token, digits))
		return response.Code, response.Body.String()
	}
}

func newCode(s *Server, rights Access) string {
	address, _ := s.NewPairingFor(rights, time.Hour)
	_, code, _ := strings.Cut(address, "#")
	return code
}

func TestPairingNeedsTheNumberFromThePC(t *testing.T) {
	s, shown, pair := confirmServer(t)
	var paired time.Time
	s.paired = func(_ *Server, expires time.Time) { paired = expires }
	code, phone, other := newCode(s, FilesOnly), testToken('a'), testToken('b')
	if status, body := pair(code, phone, ""); status != http.StatusAccepted || !strings.Contains(body, `"confirm":true`) {
		t.Fatal(status, body)
	}
	if len(*shown) != 1 || len((*shown)[0].Digits) != 6 || s.HasDevices() || !paired.IsZero() {
		t.Fatalf("shown %+v", *shown)
	}
	digits := (*shown)[0].Digits
	assertStatus(t, request(s, "GET", "/api/session", phone, ""), http.StatusUnauthorized)
	// The number belongs to the phone that scanned first.
	if status, _ := pair(code, other, digits); status != http.StatusGone {
		t.Fatal("a second phone used the number", status)
	}
	wrong := "000000"
	if digits == wrong {
		wrong = "000001"
	}
	if status, body := pair(code, phone, wrong); status != http.StatusForbidden || !strings.Contains(body, `"left":2`) {
		t.Fatal(status, body)
	}
	if status, _ := pair(code, phone, ""); status != http.StatusAccepted || len(*shown) != 1 {
		t.Fatal("asking again changed the number")
	}
	if status, _ := pair(code, phone, digits[:3]+" "+digits[3:]); status != http.StatusOK {
		t.Fatal("the right number was refused", status)
	}
	if !paired.Equal((*shown)[0].Expires) || !s.HasDevices() || s.sessions[phone].access != FilesOnly || s.code != "" {
		t.Fatal("the phone did not get the access of its QR code")
	}
	if status, _ := pair(code, other, digits); status != http.StatusGone {
		t.Fatal("the QR code worked twice")
	}
}

func TestPairingNumberEndsAfterWrongTriesAndCancel(t *testing.T) {
	s, shown, pair := confirmServer(t)
	code, phone := newCode(s, DefaultAccess), testToken('a')
	pair(code, phone, "")
	digits := (*shown)[0].Digits
	for i, want := range []int{http.StatusForbidden, http.StatusForbidden, http.StatusGone} {
		if status, _ := pair(code, phone, "12"); status != want {
			t.Fatal(i, status)
		}
	}
	if last := (*shown)[len(*shown)-1]; !last.Refused || last.Digits != "" {
		t.Fatalf("the PC was not told: %+v", last)
	}
	if status, _ := pair(code, phone, digits); status != http.StatusGone || s.HasDevices() {
		t.Fatal("the number still worked", status)
	}
	for name, end := range map[string]func(){
		"cancel": s.CancelPairing, "new code": func() { newCode(s, DefaultAccess) }, "revoke": func() { _ = s.RevokeAll() },
		"expiry": func() { s.confirming.deadline = time.Now() },
	} {
		code = newCode(s, DefaultAccess)
		pair(code, phone, "")
		digits = (*shown)[len(*shown)-1].Digits
		end()
		if status, _ := pair(code, phone, digits); status != http.StatusGone || s.HasDevices() {
			t.Fatal(name, "left the number valid", status)
		}
	}
}

func TestPairingWithoutConfirmationIsUnchanged(t *testing.T) {
	s, shown, pair := confirmServer(t)
	s.options.ConfirmPairing = func() bool { return false }
	if status, _ := pair(newCode(s, DefaultAccess), testToken('a'), ""); status != http.StatusOK || len(*shown) != 0 {
		t.Fatal(status)
	}
}
