package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	wv "github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
	"syncvoice/internal/receiver"
)

type studioReceipt struct {
	ID                 uint64
	Name, State, Label string
}
type studioFile struct {
	Key, Name, Size, Status, From string
	When                          int64
	Sent                          bool
	Receipts                      []studioReceipt
	// Never serialize a path or accept one from the embedded page.
	path     string
	delivery *outboundRow
}

func studioFileKey(sent bool, path string, when time.Time) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%t/%d/%s", sent, when.UnixNano(), path))))
}
func (d *desktop) studioFiles() []studioFile {
	v := &d.transfer
	rows := make([]studioFile, 0, len(v.incoming.model.files)+len(v.history.rows))
	for _, file := range v.incoming.model.files {
		from := file.From
		if d.english && file.FromEN != "" {
			from = file.FromEN
		}
		rows = append(rows, studioFile{Key: studioFileKey(false, file.Path, file.When), Name: filepath.Base(file.Path), When: file.When.UnixMilli(), From: from, Size: desktopFileSize(file.Size), path: file.Path})
	}
	for i := range v.history.rows {
		row := &v.history.rows[i]
		f := studioFile{Key: studioFileKey(true, row.path, row.when), Name: row.name, When: row.when.UnixMilli(), Size: desktopFileSize(row.size), Status: row.status.In(d.english), Sent: true, path: row.path, delivery: row}
		if row.receiver != nil {
			for _, rc := range row.receiver.DeliveryStatus(row.id) {
				f.Receipts = append(f.Receipts, studioReceipt{rc.Device.ID, rc.Device.Name(d.english), rc.State, deliveryLabel(rc.State).In(d.english)})
			}
		}
		rows = append(rows, f)
	}
	slices.SortStableFunc(rows, func(a, b studioFile) int {
		if a.When > b.When {
			return -1
		}
		if a.When < b.When {
			return 1
		}
		return 0
	})
	return rows
}

// Reject a stale or partially invalid selection as a whole. Never choose another
// phone implicitly when the original destination goes offline during a picker.
func studioRecipients(online []receiver.Device, ids []uint64) bool {
	if len(ids) == 0 || len(ids) > len(online) {
		return false
	}
	allowed := make(map[uint64]bool, len(online))
	for _, p := range online {
		allowed[p.ID] = true
	}
	for _, id := range ids {
		if !allowed[id] {
			return false
		}
		delete(allowed, id)
	}
	return true
}

func (s *studioView) fileAction(r studioAction) {
	d := s.owner
	s.feedback = ""
	server := d.server
	if r.Action == "pick" || r.Action == "resend" || r.Action == "drop" {
		if server == nil || d.transfer.sending || !studioRecipients(server.OnlineRecipients(), r.Recipients) {
			s.feedback = d.text("Chọn lại điện thoại trực tuyến có quyền nhận tệp.", "Choose an online phone with permission to receive files.")
			return
		}
		if r.Action == "pick" {
			d.pickAndSend(server, slices.Clone(r.Recipients))
			return
		}
		if r.Action == "drop" {
			if len(r.paths) == 0 {
				s.feedback = d.text("Không đọc được lượt thả. Dùng Chọn tệp để gửi tối đa 20 tệp.", "Could not read the drop. Use Choose files to send up to 20 files.")
				return
			}
			d.sendOutboundFiles(server, r.Recipients, r.paths)
			return
		}
	}
	for _, f := range d.studioFiles() {
		if f.Key != r.Key {
			continue
		}
		if r.Action == "revoke" {
			row := f.delivery
			if row == nil || row.receiver == nil || !row.receiver.RevokeFile(row.id, r.ID) {
				s.feedback = d.text("Tệp đã đổi trạng thái.", "File status has changed.")
			}
			d.renderSentDetail()
			return
		}
		if info, err := os.Stat(f.path); err != nil || !info.Mode().IsRegular() {
			s.feedback = d.text("Không tìm thấy tệp. Có thể tệp đã di chuyển hoặc bị xóa.", "File not found. It may have been moved or deleted.")
			return
		}
		switch r.Action {
		case "resend":
			var names []string
			for _, phone := range server.OnlineRecipients() {
				if slices.Contains(r.Recipients, phone.ID) {
					names = append(names, phone.Name(d.english))
				}
			}
			if len(names) != len(r.Recipients) {
				s.feedback = d.text("Điện thoại đã ngắt kết nối.", "Phone disconnected.")
				return
			}
			if walk.MsgBox(d.window, "StatHop", d.text("Gửi "+f.Name+" tới "+strings.Join(names, ", ")+"?", "Send "+f.Name+" to "+strings.Join(names, ", ")+"?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
				if d.server != server || !studioRecipients(server.OnlineRecipients(), r.Recipients) {
					s.feedback = d.text("Điện thoại đã ngắt kết nối.", "Phone disconnected.")
					return
				}
				d.sendOutboundFiles(server, r.Recipients, []string{f.path})
			}
		case "locate":
			if !selectFileInExplorer(f.path) {
				s.feedback = d.text("Không mở được thư mục chứa tệp.", "Could not open the containing folder.")
			}
		case "open-file":
			d.openStudioFile(f.path)
		case "copy-file":
			d.copyStudioFile(f.path)
		case "save-copy":
			d.saveStudioFile(f.path)
		}
		return
	}
	s.feedback = d.text("Tệp không còn trong danh sách.", "The file is no longer in the list.")
}

// WebView2 hands us IUnknowns only for files supplied by the drop event.
// QueryInterface for the extended event and file before using their vtables.
func studioDropFiles(args *wv.ICoreWebView2WebMessageReceivedEventArgs) []string {
	eventIID, _ := windows.GUIDFromString("{06FC7AB7-C90C-4297-9389-33CA01CF6D5E}")
	fileIID, _ := windows.GUIDFromString("{F2C19559-6BC1-4583-A757-90021BE9AFEC}")
	query := func(p unsafe.Pointer, iid *windows.GUID, out unsafe.Pointer) bool {
		hr, _, _ := studioMethod(p, 0).Call(uintptr(p), uintptr(unsafe.Pointer(iid)), uintptr(out))
		return hr == 0
	}
	release := func(p unsafe.Pointer) { studioMethod(p, 2).Call(uintptr(p)) }
	var event *wv.ICoreWebView2WebMessageReceivedEventArgs
	if !query(unsafe.Pointer(args), &eventIID, unsafe.Pointer(&event)) || event == nil {
		return nil
	}
	defer release(unsafe.Pointer(event))
	objects, err := event.GetAdditionalObjects()
	if err != nil || objects == nil {
		return nil
	}
	defer objects.Release()
	count, err := objects.GetCount()
	if err != nil || count > receiver.MaxOutboundFiles {
		return nil
	}
	var paths []string
	for i := uint32(0); i < count; i++ {
		obj, err := objects.GetValueAtIndex(i)
		if err != nil || obj == nil {
			return nil
		}
		var file *wv.ICoreWebView2File
		ok := query(unsafe.Pointer(obj), &fileIID, unsafe.Pointer(&file))
		release(unsafe.Pointer(obj))
		if !ok || file == nil {
			return nil
		}
		path, err := file.GetPath()
		file.Release()
		if err != nil || !filepath.IsAbs(path) {
			return nil
		}
		paths = append(paths, path)
	}
	return paths
}
