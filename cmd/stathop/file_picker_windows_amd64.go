package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"stathop/internal/receiver"
)

var (
	getDialogControlID = user32.NewProc("GetDlgCtrlID")
	getLastActivePopup = user32.NewProc("GetLastActivePopup")
	sendMessageTimeout = user32.NewProc("SendMessageTimeoutW")
)

const (
	fileNameEditID  = 0x0480 // edt1 in the common dialogs.
	fileNameComboID = 0x047c // cmb13 in the common dialogs.
	maxPickerPath   = 32768
)

type filePickerWindow struct {
	dialog  win.HWND
	edit    win.HWND
	process uint32
}

func captureWindowsFilePicker(ctx context.Context) receiver.FillFilePicker {
	target := activeFilePicker()
	if target.edit == 0 || ctx.Err() != nil {
		return nil
	}
	before, ok := pickerText(target.edit, maxPickerPath)
	if !ok || target != activeFilePicker() {
		return nil
	}
	return func(ctx context.Context, path string) bool {
		if ctx.Err() != nil || !filepath.IsAbs(path) || target != activeFilePicker() {
			return false
		}
		current, ok := pickerText(target.edit, maxPickerPath)
		if !ok || current != before || ctx.Err() != nil || target != activeFilePicker() {
			return false
		}
		name, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return false
		}
		// Set the file name only. The operator uses the dialog to attach it.
		set, ok := pickerMessage(target.edit, win.WM_SETTEXT, 0, name)
		if !ok || set == 0 || target != activeFilePicker() {
			return false
		}
		written, ok := pickerText(target.edit, maxPickerPath)
		return ok && (written == path || written == `"`+path+`"`)
	}
}

func activeFilePicker() filePickerWindow {
	foreground := win.GetForegroundWindow()
	if foreground == 0 {
		return filePickerWindow{}
	}
	focus := win.HWND(foregroundFocus())
	dialog := foreground
	if !win.IsWindowEnabled(foreground) {
		// A native modal can belong to a disabled browser or Electron owner.
		dialog = ownedPickerDialog(foreground, focus)
	}
	target := identifyFilePicker(dialog, focus)
	if target.process == uint32(os.Getpid()) || win.GetForegroundWindow() != foreground {
		return filePickerWindow{}
	}
	return target
}

func ownedPickerDialog(foreground, focus win.HWND) win.HWND {
	focusedRoot := win.GetAncestor(focus, win.GA_ROOT)
	popup, _, _ := getLastActivePopup.Call(uintptr(foreground))
	for _, candidate := range [...]win.HWND{focusedRoot, win.HWND(popup)} {
		if candidate == 0 || candidate == foreground || pickerClass(candidate) != "#32770" ||
			!win.IsWindowVisible(candidate) || !win.IsWindowEnabled(candidate) {
			continue
		}
		owner := win.GetWindow(candidate, win.GW_OWNER)
		for depth := 0; owner != 0 && depth < 16; depth++ {
			if owner == foreground {
				return candidate
			}
			owner = win.GetWindow(owner, win.GW_OWNER)
		}
	}
	return 0
}

func identifyFilePicker(dialog, focus win.HWND) filePickerWindow {
	if dialog == 0 || pickerClass(dialog) != "#32770" || !win.IsWindowVisible(dialog) || !win.IsWindowEnabled(dialog) {
		return filePickerWindow{}
	}
	button := win.GetDlgItem(dialog, win.IDOK)
	if button == 0 || !win.IsWindowVisible(button) {
		return filePickerWindow{}
	}
	label, ok := pickerText(button, 128)
	if !ok || !isOpenPickerButton(label) {
		return filePickerWindow{}
	}
	edit := pickerFileNameEdit(dialog, focus)
	if edit == 0 {
		return filePickerWindow{}
	}
	var process, editProcess uint32
	win.GetWindowThreadProcessId(dialog, &process)
	win.GetWindowThreadProcessId(edit, &editProcess)
	if process == 0 || process != editProcess {
		return filePickerWindow{}
	}
	return filePickerWindow{dialog: dialog, edit: edit, process: process}
}

func pickerFileNameEdit(dialog, focus win.HWND) win.HWND {
	if isPickerFileNameEdit(dialog, focus) {
		return focus
	}
	// Follow only this dialog's descendants. Bound the walk because another
	// process can destroy or rearrange its windows during the search.
	pending := []win.HWND{win.GetWindow(dialog, win.GW_CHILD)}
	var edit win.HWND
	for visited := 0; len(pending) != 0; visited++ {
		if visited == 1024 {
			return 0
		}
		control := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if control == 0 || win.GetAncestor(control, win.GA_ROOT) != dialog {
			continue
		}
		if isPickerFileNameEdit(dialog, control) {
			if edit != 0 {
				return 0
			}
			edit = control
		}
		pending = append(pending, win.GetWindow(control, win.GW_HWNDNEXT), win.GetWindow(control, win.GW_CHILD))
	}
	return edit
}

func isPickerFileNameEdit(dialog, edit win.HWND) bool {
	return edit != 0 && pickerClass(edit) == "Edit" && win.GetAncestor(edit, win.GA_ROOT) == dialog &&
		win.IsWindowVisible(edit) && win.IsWindowEnabled(edit) && isFileNameControl(dialog, edit)
}

func isFileNameControl(dialog, edit win.HWND) bool {
	for control := edit; control != 0 && control != dialog; control = win.GetParent(control) {
		id, _, _ := getDialogControlID.Call(uintptr(control))
		if (control == edit && id == fileNameEditID) || id == fileNameComboID {
			return true
		}
	}
	return false
}

func isOpenPickerButton(label string) bool {
	switch strings.ToLower(strings.TrimSpace(strings.ReplaceAll(label, "&", ""))) {
	case "open", "open file", "open files", "upload", "upload files", "select", "select file", "select files", "choose",
		"choose file", "choose files", "attach", "attach file", "attach files", "mở", "mở tệp", "mở file", "tải lên", "chọn", "chọn tệp",
		"chọn file", "chọn tệp tin", "đính kèm", "đính kèm tệp":
		return true
	default:
		return false
	}
}

func pickerClass(window win.HWND) string {
	var name [64]uint16
	n, err := win.GetClassName(window, &name[0], len(name))
	if err != nil || n == 0 {
		return ""
	}
	return windows.UTF16ToString(name[:n])
}

func pickerText(window win.HWND, limit int) (string, bool) {
	data := make([]uint16, limit)
	n, ok := pickerMessage(window, win.WM_GETTEXT, uintptr(limit), &data[0])
	if !ok || n >= uintptr(limit-1) {
		return "", false
	}
	return windows.UTF16ToString(data[:n]), true
}

func pickerMessage(window win.HWND, message uint32, wParam uintptr, data *uint16) (uintptr, bool) {
	const abortIfHung = 2 // SMTO_ABORTIFHUNG.
	var result uintptr
	ok, _, _ := sendMessageTimeout.Call(uintptr(window), uintptr(message), wParam, uintptr(unsafe.Pointer(data)),
		abortIfHung, 250, uintptr(unsafe.Pointer(&result)))
	runtime.KeepAlive(data)
	return result, ok != 0
}
