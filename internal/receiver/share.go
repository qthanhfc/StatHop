package receiver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

type shareSession struct {
	token string
	sendState
	confirmed uint64
	sent      time.Time
}

type shareResult struct {
	Result    string `json:"result"`
	Message   string `json:"message"`
	MessageEN string `json:"messageEn"`
	Receipt   string `json:"receipt"`
}

var shareCode = regexp.MustCompile(`^svs_[A-Za-z0-9_-]{32}$`)

func newShareCode() string {
	var random [sessionBytes]byte
	rand.Read(random[:])
	return "svs_" + base64.RawURLEncoding.EncodeToString(random[:])
}

type shareDetails struct {
	URL           string `json:"url"`
	Dictation     string `json:"dictation"`
	Authorization string `json:"authorization"`
	Link          string `json:"link"`
	// Lasting is set while the code outlives the session. CanLast is set for a
	// phone that can have such a code.
	Lasting bool `json:"lasting,omitempty"`
	CanLast bool `json:"canLast,omitempty"`
}

func (s *Server) makeShareLink(w http.ResponseWriter, r *http.Request) {
	var input struct {
		// Lasting asks for a code that outlives the session, or ends it. Without
		// it, the phone only reads the code that it has.
		Lasting *bool `json:"lasting"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(bearerToken(r))
	if phone == nil {
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return
	}
	if !phone.access.Has(UseInput) {
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return
	}
	var remembered RememberedPhone
	canLast := false
	if store := s.options.Remembered; store != nil && phone.rememberedKey != "" {
		remembered, canLast = store.phone(phone.rememberedKey)
	}
	token := remembered.shareToken
	if canLast && input.Lasting != nil && *input.Lasting != (token != "") {
		token = ""
		if *input.Lasting {
			token = newShareCode()
		}
		if err := s.options.Remembered.setShare(remembered.Key, token); err != nil {
			writeJSON(w, http.StatusInternalServerError, errorInfo{"share_unavailable"})
			return
		}
		s.endLastingShareLocked(remembered.Key)
		s.log().Info("lasting share code", "device", phone.device.ID, "on", *input.Lasting)
	}
	lasting := token != ""
	if !lasting {
		if phone.share == nil {
			phone.share = &shareSession{token: newShareCode()}
			s.shares[phone.share.token] = phone
		}
		token = phone.share.token
	}
	base := s.origin
	if s.numeric != "" && r.Host == s.numeric {
		base = "http://" + s.numeric
	}
	android := base
	if s.numeric != "" {
		android = "http://" + s.numeric
	}
	writeJSON(w, http.StatusOK, shareDetails{
		URL:           base + "/api/share",
		Dictation:     base + "/api/share/dictation",
		Authorization: "Bearer " + token,
		Link:          android + "/#" + token,
		Lasting:       lasting,
		CanLast:       canLast,
	})
}

// shareSenderLocked finds the phone that this code belongs to. The code of a
// session ends with it. A lasting one needs no session, but the owner can still
// disconnect the phone or take away its right to type. Without a phone, it
// returns the reason.
func (s *Server) shareSenderLocked(r *http.Request) (*phoneSession, string) {
	token := bearerToken(r)
	if phone := s.shares[token]; phone != nil {
		if !phone.access.Has(UseInput) || !time.Now().Before(phone.expires) {
			return nil, "pair_required"
		}
		return phone, ""
	}
	store := s.options.Remembered
	if s.closed || store == nil {
		return nil, "pair_required"
	}
	remembered, ok := store.sharedBy(token)
	if !ok {
		return nil, "pair_required"
	}
	access := remembered.Access
	if _, live := s.activeRememberedSession(remembered.Key); live != nil {
		access = live.access
	}
	if s.pausedPhones[remembered.Key] || !access.Has(UseInput) {
		return nil, "phone_paused"
	}
	phone := s.lasting[remembered.Key]
	if phone == nil {
		phone = &phoneSession{access: UseInput, rememberedKey: remembered.Key, share: &shareSession{token: token}}
		s.lasting[remembered.Key] = phone
	}
	phone.expires = time.Now().Add(SessionLifetime) // For a translation that is on its way.
	return phone, ""
}

func (s *Server) endLastingShareLocked(key string) {
	if phone := s.lasting[key]; phone != nil {
		phone.disconnected = true
		delete(s.lasting, key)
	}
}

func (s *Server) shareInfo(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if phone, problem := s.shareSenderLocked(r); phone == nil {
		writeShareResult(w, http.StatusUnauthorized, problem, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": s.name})
}

func (s *Server) shareText(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Text    *string `json:"text"`
		Confirm *string `json:"confirm"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	phone, problem := s.shareSenderLocked(r)
	if phone == nil {
		writeShareResult(w, http.StatusUnauthorized, problem, "")
		return
	}
	share := phone.share
	if input.Text == nil && input.Confirm != nil {
		// A delayed confirmation must never confirm a newer send.
		if receipt := share.unconfirmed(); receipt != "" && receipt == *input.Confirm {
			share.confirmed = share.last.sequence
		}
		writeShareResult(w, http.StatusOK, "confirmed", "")
		return
	}
	if input.Text == nil || input.Confirm != nil {
		writeShareResult(w, http.StatusBadRequest, "invalid_text", "")
		return
	}
	text, valid := singleLine(*input.Text)
	if !valid {
		writeShareResult(w, http.StatusBadRequest, "invalid_text", "")
		return
	}
	s.sendShareLocked(w, r, phone, text)
}

// repeatedDictation is how long the same words count as one request that the
// phone sent again. Nobody starts the shortcut and speaks faster than this.
const repeatedDictation = 3 * time.Second

// shareDictation types what a shortcut on the phone has just heard. Each one is
// new, so the shortcut has no receipts to confirm and stays short.
func (s *Server) shareDictation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Text string `json:"text"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	phone, problem := s.shareSenderLocked(r)
	if phone == nil {
		writeShareResult(w, http.StatusUnauthorized, problem, "")
		return
	}
	text, valid := singleLine(input.Text)
	if !valid {
		writeShareResult(w, http.StatusBadRequest, "no_words", "")
		return
	}
	if share := phone.share; share.last.digest != sha256.Sum256([]byte(text)) || time.Since(share.sent) >= repeatedDictation {
		share.confirmed = share.last.sequence
	}
	s.sendShareLocked(w, r, phone, text)
}

func (s *Server) sendShareLocked(w http.ResponseWriter, r *http.Request, phone *phoneSession, text string) {
	share := phone.share
	digest := sha256.Sum256([]byte(text))
	if receipt := share.unconfirmed(); receipt != "" {
		result := string(share.last.result)
		if share.last.digest != digest {
			result = "previous_" + result
		}
		writeShareResult(w, http.StatusOK, result, receipt)
		return
	}
	if pending := share.pending; pending != nil && pending.digest != digest {
		if pending.text == "" {
			writeShareResult(w, http.StatusOK, string(Processing), "")
			return
		}
		// A different selection replaces a held translation that has not been inserted.
		share.pending = nil
	}
	result, status := s.submitLocked(r.Context(), phone, &share.sendState, share.last.sequence+1, digest, text, false, textCursor, false)
	share.sent = time.Now()
	switch status {
	case http.StatusUnauthorized:
		writeShareResult(w, status, "pair_required", "")
	case http.StatusRequestTimeout:
		writeShareResult(w, status, "interrupted", "")
	default:
		writeShareResult(w, status, string(result.Result), share.unconfirmed())
	}
}

func (s *shareSession) unconfirmed() string {
	if s.last.sequence > s.confirmed && (s.last.result == Sent || s.last.result == Uncertain) {
		return strconv.FormatUint(s.last.sequence, 10)
	}
	return ""
}

var shareMessages = map[string][2]string{
	string(Sent): {"Đã gửi tới máy tính.", "Sent to your computer."},
	string(NoFocus): {
		"Đặt con trỏ vào ô cần nhập trên máy tính rồi gửi lại.",
		"Place the cursor in the destination field on your computer, then retry.",
	},
	string(Blocked): {
		"Hãy kiểm tra quyền hoặc trạng thái nhập liệu trên máy tính rồi gửi lại.",
		"Check StatHop’s typing permission or status on your computer, then retry.",
	},
	string(Uncertain): {
		"Máy tính có thể đã chèn một phần. Kiểm tra ô nhập trước khi gửi tiếp.",
		"Your computer may have inserted part of the text. Check the destination before sending more.",
	},
	string(TranslationFailed): {
		"Dịch chưa thành công. Kiểm tra LibreTranslate trên máy tính rồi gửi lại cùng đoạn chữ.",
		"Translation failed. Check LibreTranslate on your computer, then retry the same selection.",
	},
	string(TranslationReady): {
		"Đã dịch xong. Đặt con trỏ vào ô đích rồi gửi lại cùng đoạn chữ để chèn bản dịch.",
		"Translation is ready. Place the cursor in the destination field, then retry the same selection.",
	},
	string(Processing): {
		"Máy tính đang xử lý. Chờ một chút rồi thử lại.",
		"Your computer is processing a send. Wait a moment, then retry.",
	},
	"previous_sent": {
		"Đã tìm thấy xác nhận của đoạn trước. Hãy gửi lại đoạn mới.",
		"The previous send was confirmed. Retry to send the new selection.",
	},
	"previous_uncertain": {
		"Đoạn trước có thể đã được chèn một phần. Kiểm tra ô nhập rồi gửi lại đoạn mới.",
		"The previous send may have inserted part of the text. Check the destination, then retry the new selection.",
	},
	"pair_required": {
		"Kết nối đã hết. Quét mã QR mới và cập nhật thông tin gửi từ ứng dụng khác.",
		"The connection has ended. Scan a new QR code and update the share setup.",
	},
	"phone_paused": {
		"Máy tính đang chặn điện thoại này. Mở StatHop trên điện thoại rồi kết nối lại, hoặc cho phép nhập chữ trên máy tính.",
		"Your computer blocks this phone. Open StatHop on the phone and reconnect, or allow typing on the computer.",
	},
	"no_words": {
		"Chưa nghe được lời nào, hoặc đoạn dài hơn 2.000 ký tự. Hãy nói lại.",
		"No words were heard, or the text is longer than 2,000 characters. Try again.",
	},
	"invalid_text": {
		"Chọn một đoạn văn bản tối đa 2.000 ký tự.",
		"Select up to 2,000 characters of text.",
	},
	"interrupted": {
		"Chưa xác nhận được lần gửi. Kiểm tra ô nhập rồi gửi lại cùng đoạn chữ.",
		"The send is unconfirmed. Check the destination, then retry the same selection.",
	},
}

func writeShareResult(w http.ResponseWriter, status int, result, receipt string) {
	message := shareMessages[result]
	writeJSON(w, status, shareResult{Result: result, Message: message[0], MessageEN: message[1], Receipt: receipt})
}
