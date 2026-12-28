package receiver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"stathop/internal/translation"
)

func editingServer(t *testing.T, editor *InsertionEditor) *Server {
	t.Helper()
	s := newServer(testAddress, "PC", nil, nil)
	s.options.TrackInsertion = func(string) (Delivery, *InsertionEditor) { return Sent, editor }
	assertStatus(t, pairRequest(s, qrCode(t, s), phoneToken), http.StatusOK)
	assertStatus(t, request(s, "POST", "/api/send", phoneToken, `{"sequence":1,"text":"Chờ hai giây nếu chưa có kết quả."}`), http.StatusOK)
	t.Cleanup(s.Close)
	return s
}

func editBody(sequence, revision int, operation, action, text string) string {
	input := map[string]any{"sequence": sequence, "revision": revision, "operation": operation, "action": action}
	if action == "replace" {
		input["text"] = text
	}
	body, _ := json.Marshal(input)
	return string(body)
}

func TestRecentInsertionUsesAuthenticatedOwnerAndLatestGlobalInsertion(t *testing.T) {
	calls := 0
	s := editingServer(t, &InsertionEditor{Undo: func(context.Context) EditOutcome { calls++; return EditApplied }})
	assertStatus(t, request(s, "GET", "/api/recent", "", ""), http.StatusUnauthorized)
	assertStatus(t, pairRequest(s, qrCode(t, s), otherToken), http.StatusOK)
	if got := decodeJSON[recentInfo](t, request(s, "GET", "/api/recent", otherToken, "")); got.Available {
		t.Fatal("another phone can read the insertion")
	}
	body := editBody(1, 1, strings.Repeat("a", 24), "undo", "")
	assertStatus(t, request(s, "POST", "/api/recent/edit", "", body), http.StatusUnauthorized)
	assertStatus(t, request(s, "POST", "/api/recent/edit", otherToken, body), http.StatusConflict)
	got := decodeJSON[recentInfo](t, request(s, "GET", "/api/recent", phoneToken, ""))
	if !got.Available || !got.Editable || got.Revision != 1 || got.Text != "Chờ hai giây nếu chưa có kết quả." {
		t.Fatalf("recent = %+v", got)
	}
	assertStatus(t, request(s, "POST", "/api/send", otherToken, `{"sequence":1,"text":"Đoạn mới từ điện thoại khác"}`), http.StatusOK)
	assertStatus(t, request(s, "POST", "/api/recent/edit", phoneToken, body), http.StatusConflict)
	if calls != 0 {
		t.Fatal("stale or unauthorized edit changed the computer")
	}
}

func TestRecentReplaceAndUndoAreIdempotentAndPreserveRecoveryText(t *testing.T) {
	replacements, undos := 0, 0
	s := editingServer(t, &InsertionEditor{
		Replace: func(_ context.Context, text string) EditOutcome {
			replacements++
			if text != "Chờ năm giây nếu chưa có kết quả." {
				t.Fatalf("replacement = %q", text)
			}
			return EditApplied
		},
		Undo: func(context.Context) EditOutcome { undos++; return EditApplied },
	})
	replace := editBody(1, 1, strings.Repeat("a", 24), "replace", "Chờ năm giây nếu chưa có kết quả.")
	for range 2 {
		res := request(s, "POST", "/api/recent/edit", phoneToken, replace)
		assertStatus(t, res, http.StatusOK)
		if got := decodeJSON[editResponse](t, res); got.Result != EditApplied || got.Revision != 2 || got.Text != "Chờ năm giây nếu chưa có kết quả." {
			t.Fatalf("replace = %+v", got)
		}
	}
	undo := editBody(1, 2, strings.Repeat("b", 24), "undo", "")
	for range 2 {
		res := request(s, "POST", "/api/recent/edit", phoneToken, undo)
		assertStatus(t, res, http.StatusOK)
		if got := decodeJSON[editResponse](t, res); got.Result != EditApplied || !got.Undone || got.Editable || got.Revision != 3 || got.Text != "Chờ năm giây nếu chưa có kết quả." {
			t.Fatalf("undo = %+v", got)
		}
	}
	assertStatus(t, request(s, "POST", "/api/recent/edit", phoneToken, replace), http.StatusConflict)
	if replacements != 1 || undos != 1 {
		t.Fatalf("replacements=%d, undos=%d", replacements, undos)
	}
}

func TestRefusedEditsConsumeTheirRevisionAndCannotReplayAsFreshEdits(t *testing.T) {
	calls := 0
	s := editingServer(t, &InsertionEditor{Undo: func(context.Context) EditOutcome { calls++; return EditNoFocus }})
	first := editBody(1, 1, strings.Repeat("a", 24), "undo", "")
	res := request(s, "POST", "/api/recent/edit", phoneToken, first)
	if got := decodeJSON[editResponse](t, res); got.Result != EditNoFocus || !got.Editable || got.Revision != 2 {
		t.Fatalf("refusal = %+v", got)
	}
	assertStatus(t, request(s, "POST", "/api/recent/edit", phoneToken, first), http.StatusOK)
	assertStatus(t, request(s, "POST", "/api/recent/edit", phoneToken, editBody(1, 1, strings.Repeat("a", 24), "replace", "Other text")), http.StatusConflict)
	assertStatus(t, request(s, "POST", "/api/recent/edit", phoneToken, editBody(1, 2, strings.Repeat("b", 24), "undo", "")), http.StatusOK)
	assertStatus(t, request(s, "POST", "/api/recent/edit", phoneToken, first), http.StatusConflict)
	if calls != 2 {
		t.Fatalf("native calls = %d", calls)
	}
}

func TestUncertainOrChangedInsertionDisablesFurtherNativeEdits(t *testing.T) {
	for _, result := range []EditOutcome{EditChanged, EditUnsupported, EditUncertain} {
		t.Run(string(result), func(t *testing.T) {
			calls := 0
			s := editingServer(t, &InsertionEditor{Undo: func(context.Context) EditOutcome { calls++; return result }})
			first := editBody(1, 1, strings.Repeat("a", 24), "undo", "")
			res := request(s, "POST", "/api/recent/edit", phoneToken, first)
			got := decodeJSON[editResponse](t, res)
			if got.Result != result || got.Editable || got.Text == "" {
				t.Fatalf("refusal = %+v", got)
			}
			request(s, "POST", "/api/recent/edit", phoneToken, first)
			request(s, "POST", "/api/recent/edit", phoneToken, editBody(1, 2, strings.Repeat("b", 24), "undo", ""))
			if calls != 1 {
				t.Fatalf("native calls = %d", calls)
			}
		})
	}
}

func TestRecentEditRejectsInvalidTextAndRequestsBeforeNativeCall(t *testing.T) {
	s := editingServer(t, &InsertionEditor{Undo: func(context.Context) EditOutcome { t.Fatal("invalid edit ran"); return EditUncertain }})
	for _, body := range []string{
		editBody(0, 1, strings.Repeat("a", 24), "undo", ""),
		editBody(1, 0, strings.Repeat("a", 24), "undo", ""),
		editBody(1, 1, "short", "undo", ""),
		editBody(1, 1, strings.Repeat("a", 24), "delete_all", ""),
		editBody(1, 1, strings.Repeat("a", 24), "replace", ""),
		editBody(1, 1, strings.Repeat("a", 24), "replace", "hello\x1b"),
		editBody(1, 1, strings.Repeat("a", 24), "replace", strings.Repeat("🌱", 1001)),
		`{"sequence":1,"revision":1,"operation":"aaaaaaaaaaaaaaaaaaaaaaaa","action":"undo","text":"unexpected"}`,
	} {
		assertStatus(t, request(s, "POST", "/api/recent/edit", phoneToken, body), http.StatusBadRequest)
	}
}

func TestConcurrentDuplicateEditsRunOnceAndSerializeWithTyping(t *testing.T) {
	var active, calls atomic.Int32
	s := editingServer(t, &InsertionEditor{Undo: func(context.Context) EditOutcome {
		if active.Add(1) != 1 {
			t.Error("parallel native actions")
		}
		defer active.Add(-1)
		calls.Add(1)
		return EditApplied
	}})
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			assertStatus(t, request(s, "POST", "/api/recent/edit", phoneToken,
				editBody(1, 1, strings.Repeat("a", 24), "undo", "")), http.StatusOK)
		})
	}
	group.Wait()
	if calls.Load() != 1 {
		t.Fatalf("native calls = %d", calls.Load())
	}
}

func TestRecentTracksTranslatedTextAndEditsDoNotTranslateAgain(t *testing.T) {
	s := pairedTranslationServer(t, func(string) Delivery { return Sent })
	t.Cleanup(s.Close)
	s.translate = func(context.Context, translation.Language, string) (string, error) { return "Wait two seconds.", nil }
	s.options.TrackInsertion = func(text string) (Delivery, *InsertionEditor) {
		if text != "Wait two seconds." {
			t.Fatalf("inserted %q", text)
		}
		return Sent, &InsertionEditor{Replace: func(_ context.Context, text string) EditOutcome {
			if text != "Wait five seconds." {
				t.Fatalf("edited %q", text)
			}
			return EditApplied
		}}
	}
	assertStatus(t, request(s, "POST", "/api/send", phoneToken, translationBody), http.StatusOK)
	if got := decodeJSON[recentInfo](t, request(s, "GET", "/api/recent", phoneToken, "")); got.Text != "Wait two seconds." {
		t.Fatalf("recent = %+v", got)
	}
	s.translate = func(context.Context, translation.Language, string) (string, error) {
		t.Fatal("edit translated again")
		return "", fmt.Errorf("unexpected translation")
	}
	res := request(s, "POST", "/api/recent/edit", phoneToken, editBody(1, 1, strings.Repeat("a", 24), "replace", "Wait five seconds."))
	if got := decodeJSON[editResponse](t, res); got.Result != EditApplied {
		t.Fatalf("edit = %+v", got)
	}
}

func TestFailedSendRetainsRecentTextButInvalidatesItsNativeEditor(t *testing.T) {
	s := editingServer(t, &InsertionEditor{Undo: func(context.Context) EditOutcome { t.Fatal("old insertion edited"); return EditUncertain }})
	s.options.TrackInsertion = func(string) (Delivery, *InsertionEditor) { return Uncertain, nil }
	assertStatus(t, request(s, "POST", "/api/send", phoneToken, `{"sequence":2,"text":"New attempt"}`), http.StatusOK)
	if got := decodeJSON[recentInfo](t, request(s, "GET", "/api/recent", phoneToken, "")); !got.Available || got.Editable || got.Sequence != 1 {
		t.Fatalf("recent after failed send = %+v", got)
	}
	s.Disconnect(1)
	assertStatus(t, request(s, "POST", "/api/recent/edit", phoneToken, editBody(1, 1, strings.Repeat("a", 24), "undo", "")), http.StatusUnauthorized)
	if s.recent != nil {
		t.Fatal("disconnected session retained insertion data")
	}
}
