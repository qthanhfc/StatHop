package receiver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"syncvoice/internal/translation"
)

const translationBody = `{"sequence":1,"text":" Tôi sẽ gửi tài liệu. "}`

func pairedTranslationServer(t *testing.T, deliver func(string) Delivery) *Server {
	t.Helper()
	server := newServer(testAddress, "PC", deliver, nil)
	server.options.SelectedOutput = func() translation.Language { return translation.English }
	server.options.CaptureFocus = func(context.Context) FocusGuard {
		return FocusGuard{Matches: func(context.Context) bool { return true }}
	}
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	return server
}

func TestOriginalOutputSkipsTranslation(t *testing.T) {
	var inserted string
	server := newServer(testAddress, "PC", func(text string) Delivery {
		inserted = text
		return Sent
	}, nil)
	server.translate = func(context.Context, translation.Language, string) (string, error) {
		t.Error("translation was called for the default output")
		return "", errors.New("unexpected translation")
	}
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	response := request(server, "POST", "/api/send", phoneToken, translationBody)
	assertStatus(t, response, http.StatusOK)
	if got := decodeJSON[sendInfo](t, response); got != (sendInfo{Sent, 2}) || inserted != " Tôi sẽ gửi tài liệu. " {
		t.Fatalf("receipt = %+v, inserted %q", got, inserted)
	}
}

func TestPhonePreviewRequiresAnInstalledPairAndSendsOnlyOnConfirmation(t *testing.T) {
	var pasted []string
	server := pairedTranslationServer(t, func(string) Delivery {
		t.Fatal("formatted preview must be pasted only on send")
		return Blocked
	})
	defer server.Close()
	server.options.TranslationStatus = func() translation.OutputStatus {
		english := translation.LanguageOption{Code: translation.English, Name: "English"}
		vietnamese := translation.LanguageOption{Code: translation.Vietnamese, Name: "Vietnamese"}
		return translation.OutputStatus{Online: true, Options: []translation.LanguageOption{english, vietnamese},
			Routes: []translation.LanguageRoute{{LanguageOption: vietnamese, Targets: []translation.Language{translation.English}}}}
	}
	server.options.PasteFormatted = func(text string) Delivery {
		pasted = append(pasted, text)
		return Sent
	}
	server.preview = func(_ context.Context, source, target translation.Language, text string) (string, error) {
		if source != translation.Vietnamese || target != translation.English || text != "Xin chào\n\tCảm ơn" {
			t.Fatalf("unexpected preview request %q -> %q: %q", source, target, text)
		}
		return "Hello\n\tThank you", nil
	}
	server.translate = func(context.Context, translation.Language, string) (string, error) {
		t.Fatal("approved text must bypass the PC's automatic translation")
		return "", nil
	}
	const body = `{"text":"Xin chào\r\n\tCảm ơn","source":"vi","target":"en"}`
	assertStatus(t, request(server, "POST", "/api/text/preview", "", body), http.StatusUnauthorized)
	assertStatus(t, request(server, "POST", "/api/text/preview", phoneToken, `{"text":"hello","source":"en","target":"vi"}`), http.StatusBadRequest)
	res := request(server, "POST", "/api/text/preview", phoneToken, body)
	assertStatus(t, res, http.StatusOK)
	got := decodeJSON[map[string]string](t, res)["text"]
	if got != "Hello\n\tThank you" || len(pasted) != 0 {
		t.Fatalf("preview = %q, paste = %q", got, pasted)
	}
	for range 2 {
		const approved = `{"sequence":1,"text":"Hello\n\tThank you","preserveWhitespace":true,"explicitText":true}`
		reply := request(server, "POST", "/api/send", phoneToken, approved)
		assertStatus(t, reply, http.StatusOK)
		if result := decodeJSON[sendInfo](t, reply); result != (sendInfo{Sent, 2}) {
			t.Fatalf("send receipt = %+v", result)
		}
	}
	if !slices.Equal(pasted, []string{got}) {
		t.Fatalf("pasted once want %q, got %q", got, pasted)
	}
}

func TestFormattedTextDoesNotLoseFormattingInTranslation(t *testing.T) {
	server := pairedTranslationServer(t, func(string) Delivery { t.Fatal("must not insert before disabling translation"); return Blocked })
	defer server.Close()
	server.options.PasteFormatted = func(string) Delivery { t.Fatal("must not paste before disabling translation"); return Blocked }
	server.translate = func(context.Context, translation.Language, string) (string, error) {
		t.Fatal("must not translate formatted text")
		return "", nil
	}
	response := request(server, "POST", "/api/send", phoneToken, `{"sequence":1,"text":"Một\n\tHai","preserveWhitespace":true}`)
	assertStatus(t, response, http.StatusOK)
	if got := decodeJSON[sendInfo](t, response); got != (sendInfo{FormattedTranslationUnavailable, 1}) {
		t.Fatalf("receipt %+v", got)
	}
}

func TestRetryAfterTranslationFailureInsertsOnce(t *testing.T) {
	var inserted []string
	server := pairedTranslationServer(t, func(text string) Delivery {
		inserted = append(inserted, text)
		return Sent
	})
	calls := 0
	server.translate = func(_ context.Context, target translation.Language, text string) (string, error) {
		calls++
		if target != translation.English || text != " Tôi sẽ gửi tài liệu. " {
			t.Fatalf("translate(%q, %q)", target, text)
		}
		if calls == 1 {
			return "", errors.New("LibreTranslate unavailable")
		}
		return " I'll send the document. ", nil
	}

	for _, want := range []sendInfo{{TranslationFailed, 1}, {Sent, 2}, {Sent, 2}} {
		res := request(server, "POST", "/api/send", phoneToken, translationBody)
		assertStatus(t, res, http.StatusOK)
		if got := decodeJSON[sendInfo](t, res); got != want {
			t.Fatalf("receipt = %+v, want %+v", got, want)
		}
	}
	if calls != 2 || !slices.Equal(inserted, []string{" I'll send the document. "}) {
		t.Fatalf("translation calls = %d, inserted = %q", calls, inserted)
	}
}

func TestChangedFocusHoldsTranslationUntilRetry(t *testing.T) {
	for _, capture := range []bool{true, false} {
		var inserted []string
		server := pairedTranslationServer(t, func(text string) Delivery {
			inserted = append(inserted, text)
			return Sent
		})
		calls, released := 0, 0
		server.translate = func(context.Context, translation.Language, string) (string, error) {
			calls++
			return "I'll send the document.", nil
		}
		server.options.CaptureFocus = nil
		if capture {
			server.options.CaptureFocus = func(context.Context) FocusGuard {
				return FocusGuard{
					Matches: func(context.Context) bool { return false },
					Release: func() { released++ },
				}
			}
		}

		for _, want := range []sendInfo{{TranslationReady, 1}, {Sent, 2}, {Sent, 2}} {
			res := request(server, "POST", "/api/send", phoneToken, translationBody)
			assertStatus(t, res, http.StatusOK)
			if got := decodeJSON[sendInfo](t, res); got != want {
				t.Fatalf("receipt = %+v, want %+v", got, want)
			}
			if want.Result == TranslationReady && len(inserted) != 0 {
				t.Fatalf("inserted before confirmation: %q", inserted)
			}
		}
		if calls != 1 || !slices.Equal(inserted, []string{"I'll send the document."}) ||
			(released == 1) != capture {
			t.Fatalf("translation calls = %d, released = %d, inserted = %q", calls, released, inserted)
		}
	}
}

func TestInFlightTranslationSurvivesRetryAndHonorsDisconnect(t *testing.T) {
	var inserts atomic.Int32
	server := pairedTranslationServer(t, func(string) Delivery {
		inserts.Add(1)
		return Sent
	})
	started, resume := make(chan struct{}), make(chan struct{})
	server.translate = func(context.Context, translation.Language, string) (string, error) {
		close(started)
		<-resume
		return "I'll send the document.", nil
	}
	reply := make(chan *httptest.ResponseRecorder, 1)
	go func() { reply <- request(server, "POST", "/api/send", phoneToken, translationBody) }()
	defer close(resume)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("translation did not start")
	}
	retry := request(server, "POST", "/api/send", phoneToken, translationBody)
	assertStatus(t, retry, http.StatusOK)
	if got := decodeJSON[sendInfo](t, retry); got != (sendInfo{Processing, 1}) {
		t.Fatalf("in-flight retry = %+v", got)
	}
	server.Disconnect(1)
	resume <- struct{}{}
	select {
	case res := <-reply:
		assertStatus(t, res, http.StatusUnauthorized)
	case <-time.After(3 * time.Second):
		t.Fatal("disconnected send did not finish")
	}
	if got := inserts.Load(); got != 0 {
		t.Fatalf("insertions after disconnect = %d", got)
	}
}
