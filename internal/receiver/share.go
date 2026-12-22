package receiver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"time"
)

type shareSession struct {
	token string
	sendState
	confirmed uint64
}

type shareResult struct {
	Result    string `json:"result"`
	Message   string `json:"message"`
	MessageEN string `json:"messageEn"`
	Receipt   string `json:"receipt"`
}

func (s *Server) makeShareLink(w http.ResponseWriter, r *http.Request) {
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
	if phone.share == nil {
		var random [sessionBytes]byte
		rand.Read(random[:])
		token := "svs_" + base64.RawURLEncoding.EncodeToString(random[:])
		phone.share = &shareSession{token: token}
		s.shares[token] = phone
	}
	base := s.origin
	if s.numeric != "" && r.Host == s.numeric {
		base = "http://" + s.numeric
	}
	android := base
	if s.numeric != "" {
		android = "http://" + s.numeric
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"url":           base + "/api/share",
		"authorization": "Bearer " + phone.share.token,
		"link":          android + "/#" + phone.share.token,
	})
}

func (s *Server) activeShareLocked(token string) *phoneSession {
	phone := s.shares[token]
	if phone == nil || !phone.access.Has(UseInput) || !time.Now().Before(phone.expires) {
		return nil
	}
	return phone
}

func (s *Server) shareInfo(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.activeShareLocked(bearerToken(r))
	if phone == nil {
		writeShareResult(w, http.StatusUnauthorized, "pair_required", "")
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
	phone := s.activeShareLocked(bearerToken(r))
	if phone == nil {
		writeShareResult(w, http.StatusUnauthorized, "pair_required", "")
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
