package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"stathop/internal/locale"
	"stathop/internal/receiver"
	"stathop/internal/userdata"
)

type windowsFileInbox struct {
	page             *walk.TabPage
	list             *walk.TableView
	empty, status    *walk.TextLabel
	open, copy, save *walk.PushButton
	model            receivedFileModel
	statusText       locale.Text
	busy             bool
	historyError     bool
}

type receivedFileModel struct {
	walk.TableModelBase
	files   []receivedFile
	english bool
}

func (m *receivedFileModel) RowCount() int { return len(m.files) }

func (m *receivedFileModel) Value(row, column int) any {
	file := m.files[row]
	switch column {
	case 0:
		return filepath.Base(file.Path)
	case 1:
		if m.english && file.FromEN != "" {
			return file.FromEN
		}
		if file.From != "" {
			return file.From
		}
		return "—"
	case 2:
		return file.When.Local().Format("02/01 15:04")
	default:
		if file.Size > 0 {
			return desktopFileSize(file.Size)
		}
		return "—"
	}
}

func (d *desktop) receivedFilesPage() declarative.TabPage {
	inbox := &d.transfer.incoming
	return declarative.TabPage{
		AssignTo: &inbox.page, Title: "Đã nhận",
		Layout: declarative.VBox{Margins: declarative.Margins{Left: 8, Top: 8, Right: 8, Bottom: 8}, Spacing: 6},
		Children: []declarative.Widget{
			declarative.TextLabel{AssignTo: &inbox.empty, MinSize: declarative.Size{Width: 1}},
			declarative.TableView{
				AssignTo: &inbox.list, Name: "receivedFiles", Model: &inbox.model, Visible: false,
				MinSize:                  declarative.Size{Height: 62},
				Columns:                  []declarative.TableViewColumn{{Width: 164}, {Width: 110}, {Width: 112}, {Width: 85}},
				NotSortableByHeaderClick: true, LastColumnStretched: true,
				OnCurrentIndexChanged: d.updateReceivedActions, OnItemActivated: d.openReceivedFile,
			},
			declarative.Composite{
				Layout: declarative.HBox{MarginsZero: true, Spacing: 6},
				Children: []declarative.Widget{
					declarative.PushButton{AssignTo: &inbox.open, Name: "openReceivedFile", Enabled: false, OnClicked: d.openReceivedFile},
					declarative.PushButton{AssignTo: &inbox.copy, Name: "copyReceivedFile", Enabled: false, OnClicked: d.copyReceivedFile},
					declarative.PushButton{AssignTo: &inbox.save, Name: "saveReceivedFile", Enabled: false, OnClicked: d.saveReceivedFile},
					declarative.HSpacer{},
				},
			},
			declarative.TextLabel{AssignTo: &inbox.status, MinSize: declarative.Size{Width: 1}, NoPrefix: true, Visible: false},
		},
	}
}

func (d *desktop) renderReceivedFilesLanguage() {
	inbox := &d.transfer.incoming
	inbox.page.SetTitle(d.text("↑  Đã nhận", "↑  Received"))
	inbox.empty.SetText(d.text("Chưa nhận tệp từ điện thoại.", "No files received from your phone yet."))
	inbox.list.Columns().At(0).SetTitle(d.text("Tên tệp", "File name"))
	inbox.list.Columns().At(1).SetTitle(d.text("Từ", "From"))
	inbox.list.Columns().At(2).SetTitle(d.text("Thời điểm nhận", "Received at"))
	inbox.list.Columns().At(3).SetTitle(d.text("Dung lượng", "Size"))
	if inbox.model.english != d.english {
		inbox.model.english = d.english
		if inbox.model.RowCount() > 0 {
			inbox.model.PublishRowsChanged(0, inbox.model.RowCount()-1)
		}
	}
	inbox.open.SetText(d.text("Mở", "Open"))
	inbox.copy.SetText(d.text("Sao chép", "Copy"))
	inbox.save.SetText(d.text("Lưu thành…", "Save as…"))
	inbox.status.SetText(inbox.statusText.In(d.english))
}

func (d *desktop) restoreReceivedHistory(defaultFolder string) {
	dir, err := userdata.Settings()
	if err == nil {
		err = d.receivedHistory.load(filepath.Join(dir, "received-files.json"), defaultFolder)
	}
	d.showReceivedHistory(err)
}

func (d *desktop) showReceivedHistory(err error) {
	inbox := &d.transfer.incoming
	inbox.model.files = d.receivedHistory.snapshot()
	hasFiles := len(inbox.model.files) > 0
	inbox.historyError = err != nil
	inbox.model.PublishRowsReset()
	inbox.empty.SetVisible(!hasFiles)
	inbox.list.SetVisible(hasFiles)
	if hasFiles || inbox.historyError {
		d.transfer.tabs.SetCurrentIndex(1)
	}
	if hasFiles {
		inbox.list.SetCurrentIndex(0)
		d.recentFile = inbox.model.files[0].Path
		d.fileLocationAction.SetEnabled(!d.locked)
	}
	if inbox.historyError {
		d.receivedStatus("Không cập nhật được lịch sử Đã nhận trên đĩa.", "Could not update the received file history on disk.")
	} else {
		d.receivedStatus("", "")
	}
	d.updateReceivedActions()
}

func (inbox *windowsFileInbox) selectedPath() string {
	index := inbox.list.CurrentIndex()
	if index < 0 || index >= len(inbox.model.files) {
		return ""
	}
	return inbox.model.files[index].Path
}

func (d *desktop) updateReceivedActions() {
	inbox := &d.transfer.incoming
	if inbox.save == nil {
		return
	}
	selected := inbox.selectedPath() != ""
	inbox.open.SetEnabled(selected)
	inbox.copy.SetEnabled(selected && !inbox.busy)
	inbox.save.SetEnabled(selected && !inbox.busy)
}

func (d *desktop) receivedStatus(vi, en string) {
	inbox := &d.transfer.incoming
	inbox.statusText = locale.Text{Vi: vi, En: en}
	if d.studio.ready && d.studio.page == "inbox" {
		d.studio.feedback = inbox.statusText.In(d.english)
		d.studio.refresh()
	}
	inbox.status.SetText(inbox.statusText.In(d.english))
	inbox.status.SetVisible(vi != "" || en != "")
}

func (d *desktop) receivedFilePath() string {
	path := d.transfer.incoming.selectedPath()
	if path == "" {
		return ""
	}
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return path
	}
	d.receivedStatus("Không tìm thấy tệp đã nhận.", "Could not find the received file.")
	return ""
}

func (d *desktop) openReceivedFile() {
	d.openStudioFile(d.receivedFilePath())
}

func (d *desktop) openStudioFile(path string) {

	if path == "" {
		return
	}
	err := windows.ShellExecute(windows.Handle(d.window.Handle()), windows.StringToUTF16Ptr("open"),
		windows.StringToUTF16Ptr(path), nil, windows.StringToUTF16Ptr(filepath.Dir(path)), win.SW_SHOWNORMAL)
	if err != nil {
		d.receivedStatus("Không mở được tệp đã chọn.", "Could not open the selected file.")
	} else {
		d.receivedStatus("", "")
	}
}

func (d *desktop) copyReceivedFile() {
	d.copyStudioFile(d.receivedFilePath())
}

func (d *desktop) copyStudioFile(path string) {
	inbox := &d.transfer.incoming

	if path == "" || inbox.busy {
		return
	}
	inbox.busy = true
	d.updateReceivedActions()
	d.receivedStatus("", "")
	sequence := clipboardSequence()
	go func() {
		result := d.filePaste.copyFile(path, sequence)
		d.onUI(func() {
			inbox.busy = false
			d.updateReceivedActions()
			switch {
			case result == receiver.ImageClipboardReady:
				d.receivedStatus("Đã sao chép "+filepath.Base(path), "Copied "+filepath.Base(path))
			case result == receiver.ImageClipboardBusy || result == receiver.ImageClipboardChanged:
				d.receivedStatus("Clipboard đang bận. Hãy thử lại.", "The clipboard is busy. Try again.")
			default:
				d.receivedStatus("Không sao chép được tệp.", "Could not copy the file.")
			}
		})
	}()
}

func (d *desktop) saveReceivedFile() {
	d.saveStudioFile(d.receivedFilePath())
}

func (d *desktop) saveStudioFile(path string) {
	inbox := &d.transfer.incoming

	if path == "" || inbox.busy {
		return
	}
	dialog := walk.FileDialog{
		Title:    d.text("Lưu bản sao tệp đã nhận", "Save a copy of the received file"),
		Filter:   d.text("Tất cả tệp (*.*)|*.*", "All files (*.*)|*.*"),
		FilePath: filepath.Base(path), InitialDirPath: filepath.Dir(path),
		Flags: win.OFN_OVERWRITEPROMPT | win.OFN_PATHMUSTEXIST,
	}
	accepted, err := dialog.ShowSave(d.window)
	if err != nil {
		d.receivedStatus("Không mở được hộp lưu tệp.", "Could not open the save dialog.")
		return
	}
	if !accepted {
		return
	}
	inbox.busy = true
	d.updateReceivedActions()
	d.receivedStatus("Đang lưu bản sao…", "Saving a copy…")
	go func() {
		err := saveReceivedCopy(path, dialog.FilePath)
		d.onUI(func() {
			inbox.busy = false
			d.updateReceivedActions()
			if err != nil {
				d.receivedStatus("Không lưu được bản sao. Hãy chọn lại vị trí.", "Could not save the copy. Try another location.")
			} else {
				name := filepath.Base(dialog.FilePath)
				d.receivedStatus("Đã lưu "+name, "Saved "+name)
			}
		})
	}()
}

// The save dialog confirms replacement. Stage the copy alongside its final name
// so an interrupted write leaves the received file and any existing copy intact.
func saveReceivedCopy(source, destination string) error {
	if !filepath.IsAbs(source) || !filepath.IsAbs(destination) {
		return fs.ErrInvalid
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fs.ErrInvalid
	}
	var flags uint32
	if existing, err := os.Stat(destination); err == nil {
		if os.SameFile(info, existing) {
			return nil
		}
		if !existing.Mode().IsRegular() {
			return fs.ErrInvalid
		}
		flags = windows.MOVEFILE_REPLACE_EXISTING
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	output, err := os.CreateTemp(filepath.Dir(destination), ".stathop-save-*")
	if err != nil {
		return err
	}
	defer os.Remove(output.Name())
	_, copyErr := io.Copy(output, input)
	if err := errors.Join(copyErr, output.Close()); err != nil {
		return err
	}
	if err := copyAttachmentZone(source, output.Name()); err != nil {
		return err
	}
	return windows.MoveFileEx(windows.StringToUTF16Ptr(output.Name()), windows.StringToUTF16Ptr(destination), flags)
}
