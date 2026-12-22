package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"syncvoice/internal/locale"
	"syncvoice/internal/receiver"
)

type windowsTransferView struct {
	surface, chooseRow *walk.Composite
	title, limit       *walk.TextLabel
	hint, to           *walk.TextLabel
	choose             *walk.PushButton
	phones, files      *walk.TableView
	tabs               *walk.TabWidget
	sentPage           *walk.TabPage
	sentEmpty          *walk.TextLabel
	sentDetails        *walk.Composite
	sentRecipient      *walk.ComboBox
	sentProgress       *walk.ProgressBar
	sentStatus         *walk.TextLabel
	sentAction         *walk.PushButton
	sentReceipts       []receiver.RecipientDelivery
	sentPhoneNames     []string
	sentFileID         string
	incoming           windowsFileInbox
	recipients         phoneRecipients
	history            outboundHistory
	sending            bool
}

const outboundHistoryLimit = 100

type outboundHistory struct {
	walk.TableModelBase
	rows    []outboundRow
	english bool
}

type outboundRow struct {
	id       string
	receiver *receiver.Server
	name     string
	path     string
	when     time.Time
	size     int64
	status   locale.Text
}

func (h *outboundHistory) RowCount() int { return len(h.rows) }
func (h *outboundHistory) Value(row, column int) any {
	file := h.rows[row]
	switch column {
	case 0:
		return file.name
	case 1:
		return file.when.Local().Format("02/01 15:04")
	case 2:
		if file.id != "" {
			return desktopFileSize(file.size)
		}
		return "—"
	default:
		return file.status.In(h.english)
	}
}

func desktopFileSize(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("%d B", size)
	}
}

type phoneRecipients struct {
	walk.TableModelBase
	devices []receiver.Device
	checked map[uint64]bool
	english bool
}

func (p *phoneRecipients) RowCount() int { return len(p.devices) }
func (p *phoneRecipients) Value(row, _ int) any {
	return p.devices[row].Name(p.english)
}
func (p *phoneRecipients) Checked(row int) bool { return p.checked[p.devices[row].ID] }
func (p *phoneRecipients) SetChecked(row int, checked bool) error {
	if checked {
		p.checked[p.devices[row].ID] = true
	} else {
		delete(p.checked, p.devices[row].ID)
	}
	return nil
}

func (p *phoneRecipients) update(devices []receiver.Device, english bool) {
	if p.english == english && slices.Equal(p.devices, devices) {
		return
	}
	selected := make(map[uint64]bool)
	if len(devices) > 1 {
		for _, device := range devices {
			if p.checked[device.ID] {
				selected[device.ID] = true
			}
		}
	}
	p.checked = selected
	p.devices = devices
	p.english = english
	p.PublishRowsReset()
}

func (d *desktop) transferWidgets() declarative.Widget {
	v := &d.transfer
	textColor := walk.RGB(29, 74, 128)
	return declarative.Composite{
		Layout: declarative.VBox{MarginsZero: true, Spacing: 8},
		Children: []declarative.Widget{
			desktopText(&v.to, 10, desktopInk, true),
			declarative.TableView{
				AssignTo: &v.phones, Name: "recipientPhones", CheckBoxes: true, HeaderHidden: true,
				LastColumnStretched: true, NotSortableByHeaderClick: true,
				MinSize: declarative.Size{Height: 65}, MaxSize: declarative.Size{Height: 105},
				Model: &v.recipients, Columns: []declarative.TableViewColumn{{Width: 290}},
			},
			declarative.Composite{
				AssignTo: &v.surface, Name: "fileDropArea", Border: true,
				Background: declarative.SolidColorBrush{Color: dropAreaBackground},
				MinSize:    declarative.Size{Height: 132},
				Layout:     declarative.VBox{Margins: declarative.Margins{Left: 10, Top: 6, Right: 10, Bottom: 6}, Spacing: 5},
				Children: []declarative.Widget{
					declarative.VSpacer{},
					declarative.TextLabel{
						AssignTo: &v.title, MinSize: declarative.Size{Width: 1}, NoPrefix: true,
						TextAlignment: declarative.AlignHCenterVCenter, TextColor: textColor,
						Font: declarative.Font{Family: "Segoe UI", PointSize: 12, Bold: true},
					},
					declarative.TextLabel{
						AssignTo: &v.limit, MinSize: declarative.Size{Width: 1}, NoPrefix: true,
						TextAlignment: declarative.AlignHCenterVCenter, TextColor: textColor,
					},
					declarative.Composite{
						AssignTo: &v.chooseRow,
						Layout:   declarative.HBox{MarginsZero: true, SpacingZero: true},
						Children: []declarative.Widget{
							declarative.HSpacer{},
							declarative.PushButton{
								AssignTo: &v.choose, Name: "chooseOutboundFiles", OnClicked: d.chooseOutboundFiles,
								MinSize: declarative.Size{Width: 148, Height: 36},
								Font:    declarative.Font{Family: "Segoe UI", PointSize: 10, Bold: true},
							},
							declarative.HSpacer{},
						},
					},
					declarative.VSpacer{},
				},
			},
			desktopText(&v.hint, 9, desktopMuted, false),
		},
	}
}

func (d *desktop) transferHistoryWidgets() declarative.Widget {
	v := &d.transfer
	return declarative.TabWidget{
		AssignTo: &v.tabs, Name: "fileTransferHistory", StretchFactor: 1,
		MinSize: declarative.Size{Height: 192},
		Pages: []declarative.TabPage{
			{
				AssignTo: &v.sentPage, Title: "Đã gửi",
				Layout: declarative.VBox{Margins: declarative.Margins{Left: 8, Top: 8, Right: 8, Bottom: 8}, Spacing: 6},
				Children: []declarative.Widget{
					declarative.TextLabel{AssignTo: &v.sentEmpty, MinSize: declarative.Size{Width: 1}},
					declarative.TableView{
						OnCurrentIndexChanged: d.renderSentDetail,
						OnItemActivated: func() {
							i := v.files.CurrentIndex()
							if i >= 0 && i < len(v.history.rows) {
								row := v.history.rows[i]
								walk.MsgBox(d.window, row.name, strings.ReplaceAll(row.status.In(d.english), " | ", "\n"), walk.MsgBoxOK)
							}
						},
						AssignTo: &v.files, Name: "outboundFiles", Visible: false, Model: &v.history,
						MinSize:                  declarative.Size{Height: 75},
						NotSortableByHeaderClick: true, LastColumnStretched: true,
						Columns: []declarative.TableViewColumn{{Width: 158}, {Width: 96}, {Width: 76}, {Width: 238}},
					},
					declarative.Composite{
						AssignTo: &v.sentDetails,
						Layout:   declarative.VBox{MarginsZero: true, Spacing: 5},
						Children: []declarative.Widget{
							declarative.ComboBox{AssignTo: &v.sentRecipient, OnCurrentIndexChanged: d.renderSentReceipt},
							declarative.ProgressBar{AssignTo: &v.sentProgress, MaxValue: 3,
								MinSize: declarative.Size{Height: 7}, MaxSize: declarative.Size{Height: 7}},
							desktopText(&v.sentStatus, 9, desktopMuted, false),
							declarative.PushButton{AssignTo: &v.sentAction, Visible: false, OnClicked: d.actOnSentReceipt},
						},
					},
				},
			},
			d.receivedFilesPage(),
		},
	}
}

func (d *desktop) renderPairingArea(devices []receiver.Device) {
	v := &d.transfer
	d.networkChoice.SetEnabled(len(devices) == 0 && len(d.networks) > 0)
	d.renderDeviceCards(devices)
	d.renderPairingDetails()
	d.renderDashboard()
	if d.server != nil {
		devices = d.server.OnlineRecipients()
	} else {
		devices = nil
	}
	v.recipients.update(devices, d.english)
	d.renderFileHistoryLanguage()
	v.title.SetText(d.text("Kéo thả tệp để gửi về điện thoại", "Drop files to send to your phone"))
	v.limit.SetText(d.text("Tối đa 20 tệp mỗi lượt · 50 MiB mỗi tệp", "Up to 20 files at a time · 50 MiB per file"))
	v.choose.SetText(d.text("Chọn tệp…", "Choose files…"))
	v.to.SetText(d.text("Máy nhận", "Recipients"))
	v.to.SetVisible(len(devices) > 1)
	v.phones.SetVisible(len(devices) > 1)
	v.choose.SetEnabled(!v.sending && len(devices) > 0)
	if len(devices) == 0 {
		v.hint.SetText(d.text("Đang chờ điện thoại trực tuyến có quyền nhận tệp.", "Waiting for an online phone with file access."))
	} else if len(devices) == 1 {
		v.hint.SetText(d.text("Gửi tới ", "Send to ") + devices[0].Name(d.english) +
			d.text(" · Chọn sẵn vì là máy nhận duy nhất.", " · Selected as the only available phone."))
	} else {
		v.hint.SetText(d.text("Tích chọn điện thoại trước khi gửi.", "Check the phones to send to."))
	}
}

func (d *desktop) renderFileHistoryLanguage() {
	v := &d.transfer
	if v.history.english != d.english {
		v.history.english = d.english
		if len(v.history.rows) > 0 {
			v.history.PublishRowsChanged(0, len(v.history.rows)-1)
		}
	}
	v.sentPage.SetTitle(d.text("↓  Đã gửi", "↓  Sent"))
	v.sentEmpty.SetText(d.text("Chưa gửi tệp từ PC.", "No files sent from PC yet."))
	v.files.Columns().At(0).SetTitle(d.text("Tệp gửi từ PC", "Files sent from PC"))
	v.files.Columns().At(1).SetTitle(d.text("Đã gửi lúc", "Sent at"))
	v.files.Columns().At(2).SetTitle(d.text("Dung lượng", "Size"))
	v.files.Columns().At(3).SetTitle(d.text("Trạng thái", "Status"))
	d.renderSentDetail()
	d.renderReceivedFilesLanguage()
}

func (d *desktop) renderSentDetail() {
	v := &d.transfer
	if v.sentDetails == nil {
		return
	}
	index := v.files.CurrentIndex()
	if index < 0 || index >= len(v.history.rows) || v.history.rows[index].receiver == nil {
		v.sentDetails.SetVisible(false)
		v.sentReceipts = nil
		return
	}
	row := v.history.rows[index]
	receipts := row.receiver.DeliveryStatus(row.id)
	previous := v.sentRecipient.CurrentIndex()
	selected := 0
	if row.id == v.sentFileID && previous >= 0 && previous < len(v.sentReceipts) {
		id := v.sentReceipts[previous].Device.ID
		selected = max(0, slices.IndexFunc(receipts, func(item receiver.RecipientDelivery) bool { return item.Device.ID == id }))
	}
	v.sentFileID, v.sentReceipts = row.id, receipts
	v.sentDetails.SetVisible(len(receipts) > 0)
	if len(receipts) == 0 {
		return
	}
	names := make([]string, len(receipts))
	for i, receipt := range receipts {
		names[i] = receipt.Device.Name(d.english)
	}
	if !slices.Equal(names, v.sentPhoneNames) {
		v.sentPhoneNames = names
		v.sentRecipient.SetModel(names)
	}
	if v.sentRecipient.CurrentIndex() != selected {
		v.sentRecipient.SetCurrentIndex(selected)
	}
	d.renderSentReceipt()
}

func (d *desktop) renderSentReceipt() {
	v := &d.transfer
	if v.sentRecipient == nil || v.sentStatus == nil {
		return
	}
	index := v.sentRecipient.CurrentIndex()
	if index < 0 || index >= len(v.sentReceipts) {
		return
	}
	state := v.sentReceipts[index].State
	step := map[string]int{"queued": 1, "visible": 2, "received": 3}[state]
	v.sentProgress.SetVisible(step > 0)
	v.sentProgress.SetValue(step)
	status := deliveryLabel(state).In(d.english)
	if step > 0 {
		status = fmt.Sprintf("%d/3 · %s", step, status)
	}
	v.sentStatus.SetText(status)
	v.sentAction.SetVisible(state == "queued" || state == "visible" || state == "expired")
	if state == "expired" {
		v.sentAction.SetText(d.text("Gửi lại…", "Send again…"))
		row := v.files.CurrentIndex()
		v.sentAction.SetEnabled(!v.sending && d.server != nil && row >= 0 &&
			row < len(v.history.rows) && v.history.rows[row].receiver == d.server)
	} else {
		v.sentAction.SetText(d.text("Thu hồi tệp", "Revoke file"))
		v.sentAction.SetEnabled(true)
	}
}

func (d *desktop) actOnSentReceipt() {
	v := &d.transfer
	rowIndex, phoneIndex := v.files.CurrentIndex(), v.sentRecipient.CurrentIndex()
	if rowIndex < 0 || rowIndex >= len(v.history.rows) || phoneIndex < 0 || phoneIndex >= len(v.sentReceipts) {
		return
	}
	row, receipt := v.history.rows[rowIndex], v.sentReceipts[phoneIndex]
	if row.id != v.sentFileID || row.receiver == nil {
		return
	}
	if receipt.State != "expired" {
		if !row.receiver.RevokeFile(row.id, receipt.Device.ID) {
			d.setStatus("Tệp đã đổi trạng thái.", "The file’s status changed.")
		}
		d.renderSentDetail()
		return
	}
	if v.sending || row.receiver != d.server || !slices.ContainsFunc(d.server.OnlineRecipients(), func(device receiver.Device) bool {
		return device.ID == receipt.Device.ID
	}) {
		d.setStatus("Điện thoại cần trực tuyến và có quyền nhận tệp.", "The phone must be online with permission to receive files.")
		return
	}
	picker := walk.FileDialog{
		Title:    d.text("Chọn lại tệp gửi về điện thoại", "Reselect the file to send"),
		FilePath: row.path, Filter: d.text("Tất cả tệp (*.*)|*.*", "All files (*.*)|*.*"),
	}
	accepted, err := picker.ShowOpen(d.window)
	if err != nil {
		d.setStatus("Không mở được bộ chọn tệp.", "Could not open the file picker.")
	} else if accepted {
		d.sendOutboundFiles(row.receiver, []uint64{receipt.Device.ID}, []string{picker.FilePath})
	}
}

func (d *desktop) outboundDestination() (*receiver.Server, []uint64) {
	server := d.server
	if d.qr != nil || server == nil {
		return nil, nil
	}
	devices := server.OnlineRecipients()
	if len(devices) == 0 {
		d.setStatus("Chưa có điện thoại trực tuyến được quyền nhận tệp.", "No online phone with permission to receive files.")
		return nil, nil
	}
	var selected []uint64
	for _, device := range devices {
		if len(devices) == 1 || d.transfer.recipients.checked[device.ID] {
			selected = append(selected, device.ID)
		}
	}
	if len(selected) == 0 {
		d.setStatus("Tích chọn ít nhất một điện thoại để gửi tệp.", "Check at least one phone to send files.")
		return nil, nil
	}
	return server, selected
}

func (d *desktop) chooseOutboundFiles() {
	server, selected := d.outboundDestination()
	if server != nil {
		d.pickAndSend(server, selected)
	}
}

func (d *desktop) pickAndSend(server *receiver.Server, selected []uint64) {
	if server == nil {
		return
	}
	dialog := walk.FileDialog{
		Title:  d.text("Chọn tệp gửi về điện thoại", "Choose files to send to your phone"),
		Filter: d.text("Tất cả tệp (*.*)|*.*", "All files (*.*)|*.*"),
	}
	accepted, err := dialog.ShowOpenMultiple(d.window)
	if err != nil {
		d.setStatus("Không mở được bộ chọn tệp.", "Could not open the file picker.")
	} else if accepted {
		if d.server != server || !studioRecipients(server.OnlineRecipients(), selected) {
			d.setStatus("Người nhận đã thay đổi. Hãy chọn lại điện thoại.", "Recipients changed. Select the phones again.")
			return
		}
		d.sendOutboundFiles(server, selected, dialog.FilePaths)
	}
}

func (d *desktop) sendDroppedFiles(paths []string) {
	server, selected := d.outboundDestination()
	if server != nil {
		d.sendOutboundFiles(server, selected, paths)
	}
}

func (d *desktop) sendOutboundFiles(server *receiver.Server, selected []uint64, paths []string) {
	if len(paths) == 0 || server == nil || server != d.server {
		return
	}
	if d.transfer.sending {
		d.setStatus("Đang chuẩn bị lượt trước. Hãy gửi lại khi hoàn tất.", "Preparing the previous batch. Try again when it finishes.")
		return
	}
	if len(paths) > receiver.MaxOutboundFiles {
		d.setStatus("Mỗi lượt gửi tối đa 20 tệp.", "Send up to 20 files at a time.")
		return
	}
	v := &d.transfer
	pending := make([]outboundRow, len(paths))
	for i, path := range paths {
		pending[i] = outboundRow{name: filepath.Base(path), path: path, when: time.Now(), status: locale.Text{Vi: "Đang chuẩn bị…", En: "Preparing…"}}
	}
	history := slices.Concat(pending, v.history.rows)
	v.history.rows = history[:min(len(history), outboundHistoryLimit)]
	batch := v.history.rows[:len(paths)]
	v.history.PublishRowsReset()
	v.sentEmpty.SetVisible(false)
	v.files.SetVisible(true)
	v.files.SetCurrentIndex(0)
	v.tabs.SetCurrentIndex(0)
	v.sending = true
	v.choose.SetEnabled(false)
	d.setStatus("", "")
	go func() {
		result, err := server.QueueFiles(selected, paths)
		d.onUI(func() {
			for i := range batch {
				batch[i].status = outboundStatus(err)
				if i < len(result.IDs) && result.IDs[i] != "" {
					batch[i].id = result.IDs[i]
					batch[i].size = result.Sizes[i]
					batch[i].receiver = server
				}
			}
			for _, failure := range result.Failures {
				batch[failure.Index].status = outboundStatus(failure.Err)
			}
			v.history.PublishRowsChanged(0, len(batch)-1)
			d.renderSentDetail()
			v.sending = false
			v.choose.SetEnabled(true)
			if d.server == server && d.qr == nil {
				d.showOutboundResult(result, err, len(batch), len(selected))
			}
		})
	}()
}

func (d *desktop) showOutboundResult(result receiver.OutboundResult, err error, total, phones int) {
	if err != nil {
		status := outboundStatus(err)
		d.setStatus(status.Vi, status.En)
		return
	}
	if result.Queued < total {
		d.setStatus(fmt.Sprintf("Đã xếp hàng %d/%d tệp.", result.Queued, total),
			fmt.Sprintf("Queued %d of %d files.", result.Queued, total))
		return
	}
	d.setStatus(fmt.Sprintf("%d tệp sẵn sàng trong tab Tệp cho %d điện thoại.", result.Queued, phones),
		fmt.Sprintf("%d files available in Files on %d phones.", result.Queued, phones))
}

func (d *desktop) watchDeliveries(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			d.onUI(func() {
				if !d.window.Visible() {
					return
				}
				var devices []receiver.Device
				if d.server != nil {
					devices = d.server.Devices()
				}
				d.renderPairingArea(devices)
				for i := range d.transfer.history.rows {
					row := &d.transfer.history.rows[i]
					if row.receiver == nil {
						continue
					}
					var vi, en []string
					for _, receipt := range row.receiver.DeliveryStatus(row.id) {
						s := deliveryLabel(receipt.State)
						vi = append(vi, s.Vi+" · "+receipt.Device.Name(false))
						en = append(en, s.En+" · "+receipt.Device.Name(true))
					}
					if len(vi) == 0 {
						continue
					}
					status := locale.Text{Vi: strings.Join(vi, " | "), En: strings.Join(en, " | ")}
					if row.status != status {
						row.status = status
						d.transfer.history.PublishRowChanged(i)
					}
				}
			})
		}
	}
}

func deliveryLabel(state string) locale.Text {
	switch state {
	case "visible":
		return locale.Text{Vi: "Đã hiện trên điện thoại", En: "Shown on phone"}
	case "received":
		return locale.Text{Vi: "Đã truyền đủ dữ liệu", En: "All bytes received"}
	case "expired":
		return locale.Text{Vi: "Đã hết hạn", En: "Expired"}
	case "revoked":
		return locale.Text{Vi: "Đã thu hồi", En: "Revoked"}
	case "removed":
		return locale.Text{Vi: "Đã xóa khỏi danh sách", En: "Removed from inbox"}
	default:
		return locale.Text{Vi: "Đang chờ điện thoại", En: "Waiting for phone"}
	}
}

func outboundStatus(err error) locale.Text {
	switch {
	case err == nil:
		return locale.Text{Vi: "Đang chờ điện thoại", En: "Waiting for phone"}
	case errors.Is(err, receiver.ErrDeviceNotFound):
		return locale.Text{Vi: "Máy nhận đã ngắt", En: "Phone disconnected"}
	case errors.Is(err, receiver.ErrOutboundSize):
		return locale.Text{Vi: "Quá giới hạn 50 MiB", En: "Exceeds 50 MiB"}
	case errors.Is(err, receiver.ErrOutboundCache):
		return locale.Text{Vi: "Kho tệp chờ đã đầy", En: "Transfer cache full"}
	default:
		return locale.Text{Vi: "Không đọc được tệp", En: "Could not read file"}
	}
}
