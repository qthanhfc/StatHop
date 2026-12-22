package main

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/receiver"
)

var (
	getPackageFamilyName     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPackageFamilyName")
	openFolderAndSelectItems = windows.NewLazySystemDLL("shell32.dll").NewProc("SHOpenFolderAndSelectItems")
)

func (p *windowsFilePaste) captureDocument(ctx context.Context) receiver.PasteDocument {
	target, ok := p.captureTarget(ctx, false)
	if !ok || !codexClipboardWindow(target.window.window) {
		return nil
	}
	return func(ctx context.Context, path string) receiver.FileResult {
		drop := fileDropList(path)
		if len(drop) == 0 {
			return receiver.ImagePasteBlocked
		}
		return p.commit(ctx, target, []clipboardFormat{{id: win.CF_HDROP, data: drop}})
	}
}

func codexClipboardWindow(window win.HWND) bool {
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(window), &pid); err != nil || pid == 0 {
		return false
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(process)
	var name [128]uint16
	size := uint32(len(name))
	code, _, _ := getPackageFamilyName.Call(uintptr(process), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&name[0])))
	return code == 0 && strings.EqualFold(windows.UTF16ToString(name[:]), "OpenAI.Codex_2p2nqsd0c76g0")
}

func fileDropList(path string) []byte {
	const headerSize = 20 // Win32 DROPFILES.
	if !filepath.IsAbs(path) {
		return nil
	}
	name, err := windows.UTF16FromString(path)
	if err != nil {
		return nil
	}
	data := make([]byte, headerSize+2*(len(name)+1))
	binary.LittleEndian.PutUint32(data, headerSize) // pFiles
	binary.LittleEndian.PutUint32(data[16:], 1)     // fWide
	for i, unit := range name {
		binary.LittleEndian.PutUint16(data[headerSize+2*i:], unit)
	}
	return data
}

func (p *windowsFilePaste) copyFile(path string, expected uintptr) receiver.FileResult {
	drop := fileDropList(path)
	format, _, _ := registerClipboardFormat.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Preferred DropEffect"))))
	if len(drop) == 0 || format == 0 {
		return receiver.ImagePasteBlocked
	}
	const dropEffectCopy = 1
	result := p.commit(context.Background(), filePasteTarget{sequence: expected, manual: true}, []clipboardFormat{
		{id: win.CF_HDROP, data: drop},
		{id: uint32(format), data: binary.LittleEndian.AppendUint32(nil, dropEffectCopy)},
	})
	if result == receiver.ImageClipboardReady &&
		(!win.IsClipboardFormatAvailable(win.CF_HDROP) || !win.IsClipboardFormatAvailable(uint32(format))) {
		return receiver.ImagePasteBlocked
	}
	return result
}

func (d *desktop) fileReceived(path string, device receiver.Device, size int64) {
	file := receivedFile{Path: path, When: time.Now(), From: device.Label, FromEN: device.LabelEN, Size: size}
	err := d.receivedHistory.record(file)
	if err != nil {
		d.logger().Error("received file not added to history", "error", err)
	}
	d.onUI(func() {
		d.showReceivedHistory(err)
		if err == nil {
			// Only a fresh, successfully recorded transfer can raise an in-app card.
			if d.studio.ready && d.window.Visible() {
				d.studio.received = &studioFile{Key: studioFileKey(false, file.Path, file.When), When: file.When.UnixMilli(), Size: desktopFileSize(file.Size), From: device.Name(d.english)}
				d.studio.refresh()
			}
			d.receivedStatus("Đã nhận "+filepath.Base(path)+" từ "+device.Name(false)+".",
				"Received "+filepath.Base(path)+" from "+device.Name(true)+".")
		}
	})
}

func (d *desktop) openRecentFileLocation() {
	path := d.recentFile
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err == nil && info.Mode().IsRegular() && selectFileInExplorer(path) {
		return
	}
	walk.MsgBox(d.window, "StatHop",
		d.text("Không tìm được vị trí của tệp vừa nhận.", "Could not locate the most recent file."),
		walk.MsgBoxOK|walk.MsgBoxIconError)
}

func selectFileInExplorer(path string) bool {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil || !filepath.IsAbs(path) {
		return false
	}
	var item uintptr
	if win.SHParseDisplayName(name, 0, &item, 0, nil) != win.S_OK || item == 0 {
		return false
	}
	defer win.CoTaskMemFree(item)
	// With zero child items, the absolute PIDL identifies the file to select.
	result, _, _ := openFolderAndSelectItems.Call(item, 0, 0, 0)
	return int32(result) >= 0
}
