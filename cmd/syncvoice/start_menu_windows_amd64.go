package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const shortcutName = "StatHop.lnk"

var (
	shellLinkClass = win.CLSID{Data1: 0x00021401, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	shellLinkIID   = win.IID{Data1: 0x000214f9, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	persistFileIID = win.IID{Data1: 0x0000010b, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	shChangeNotify = windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify")
)

// Slots follow the IShellLinkW and IPersistFile interfaces in the Windows SDK.
type shellLink struct {
	vtbl *struct {
		win.IUnknownVtbl
		getPath, getIDList, setIDList            uintptr
		getDescription, setDescription           uintptr
		getWorkingDirectory, setWorkingDirectory uintptr
		getArguments, setArguments               uintptr
		getHotkey, setHotkey                     uintptr
		getShowCmd, setShowCmd                   uintptr
		getIconLocation, setIconLocation         uintptr
		setRelativePath, resolve, setPath        uintptr
	}
}

type persistFile struct {
	vtbl *struct {
		win.IUnknownVtbl
		getClassID, isDirty, load, save uintptr
	}
}

func (d *desktop) addToStartMenu() {
	executable, err := os.Executable()
	if err == nil {
		err = addStartShortcut(executable)
	}
	if err != nil {
		walk.MsgBox(d.window, "StatHop", d.text("Không thêm được StatHop vào menu Start.",
			"Could not add StatHop to the Start menu.")+"\n\n"+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	walk.MsgBox(d.window, "StatHop", d.text("Đã thêm lối tắt. Nhấn phím Windows, gõ StatHop rồi nhấn Enter.",
		"Shortcut added. Press the Windows key, type StatHop, then press Enter."), walk.MsgBoxOK|walk.MsgBoxIconInformation)
}

func addStartShortcut(executable string) error {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_Programs, windows.KF_FLAG_CREATE)
	if err != nil {
		return err
	}
	if err := saveShortcut(filepath.Join(programs, shortcutName), executable, ""); err != nil {
		return err
	}
	const (
		shcneUpdateDir = 0x00001000
		shcnfPathW     = 0x0005
	)
	shChangeNotify.Call(shcneUpdateDir, shcnfPathW, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(programs))), 0)
	return nil
}

func saveShortcut(path, executable, arguments string) error {
	// Stage the replacement beside the link so a failed save leaves the old link usable.
	temp, err := os.CreateTemp(filepath.Dir(path), ".syncvoice-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if err := temp.Close(); err != nil {
		return err
	}

	link, file, closeLink, err := newShellLink()
	if err != nil {
		return err
	}
	defer closeLink()
	for _, field := range []struct {
		operation string
		method    uintptr
		value     string
	}{
		{"IShellLinkW.SetPath", link.vtbl.setPath, executable},
		{"IShellLinkW.SetWorkingDirectory", link.vtbl.setWorkingDirectory, filepath.Dir(executable)},
		{"IShellLinkW.SetArguments", link.vtbl.setArguments, arguments},
	} {
		value, err := windows.UTF16PtrFromString(field.value)
		if err != nil {
			return err
		}
		hr, _, _ := syscall.SyscallN(field.method, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(value)))
		if err := checkShortcutHRESULT(field.operation, hr); err != nil {
			return err
		}
	}
	hr, _, _ := syscall.SyscallN(file.vtbl.save, uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(temp.Name()))), 0)
	if err := checkShortcutHRESULT("IPersistFile.Save", hr); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

func newShellLink() (*shellLink, *persistFile, func(), error) {
	runtime.LockOSThread()
	hr := win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)
	if err := checkShortcutHRESULT("CoInitializeEx", uintptr(hr)); err != nil {
		runtime.UnlockOSThread()
		return nil, nil, nil, err
	}
	var linkPointer, filePointer unsafe.Pointer
	closeLink := func() {
		if filePointer != nil {
			file := (*persistFile)(filePointer)
			syscall.SyscallN(file.vtbl.Release, uintptr(filePointer))
		}
		if linkPointer != nil {
			link := (*shellLink)(linkPointer)
			syscall.SyscallN(link.vtbl.Release, uintptr(linkPointer))
		}
		win.CoUninitialize()
		runtime.UnlockOSThread()
	}
	hr = win.CoCreateInstance(&shellLinkClass, nil, win.CLSCTX_INPROC_SERVER, &shellLinkIID, &linkPointer)
	if err := checkShortcutHRESULT("CoCreateInstance(ShellLink)", uintptr(hr)); err != nil {
		closeLink()
		return nil, nil, nil, err
	}
	link := (*shellLink)(linkPointer)
	result, _, _ := syscall.SyscallN(link.vtbl.QueryInterface, uintptr(linkPointer),
		uintptr(unsafe.Pointer(&persistFileIID)), uintptr(unsafe.Pointer(&filePointer)))
	if err := checkShortcutHRESULT("QueryInterface(IPersistFile)", result); err != nil {
		closeLink()
		return nil, nil, nil, err
	}
	return link, (*persistFile)(filePointer), closeLink, nil
}

func checkShortcutHRESULT(operation string, result uintptr) error {
	if win.FAILED(win.HRESULT(result)) {
		return fmt.Errorf("%s: HRESULT 0x%08x", operation, uint32(result))
	}
	return nil
}
